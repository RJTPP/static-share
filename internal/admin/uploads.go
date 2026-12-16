package admin

import (
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"static-share/internal/check"
	"static-share/internal/store"
)

const (
	uploadsDir = "admin/uploads"
	draftsDir  = "shares/drafts" // where the client can show a preview of them
	uploadLife = 24 * time.Hour
)

// upload is a set of files that waits for the owner's decision:
//
//	admin/uploads/<id>.json
//	shares/drafts/<id>/files/    or fixed/, after a fix
type upload struct {
	ID        string         `json:"-"`                // also the id of the new site, if it becomes one
	SiteID    string         `json:"siteId,omitempty"` // empty for a new site
	Recheck   bool           `json:"recheck,omitempty"`
	Draft     bool           `json:"draft,omitempty"`   // made in the editor
	Version   string         `json:"version,omitempty"` // what a recheck copied
	Name      string         `json:"name"`
	FileName  string         `json:"fileName,omitempty"` // the name to suggest
	Alias     string         `json:"alias,omitempty"`
	Gate      *store.Gate    `json:"gate,omitempty"`
	Report    *check.Report  `json:"report"`
	Fixed     bool           `json:"fixed,omitempty"`   // says which folder holds the files
	Changes   []check.Change `json:"changes,omitempty"` // the first ones
	Changed   int            `json:"changed,omitempty"` // how many there were
	CreatedAt time.Time      `json:"createdAt"`
}

func (u *upload) files() string {
	if u.Fixed {
		return path.Join(draftsDir, u.ID, "fixed")
	}
	return path.Join(draftsDir, u.ID, "files")
}

// owner is the id that the upload's tile takes its colour from.
func (u *upload) owner() string { return cmp.Or(u.SiteID, u.ID) }

func infoFile(id string) string { return path.Join(uploadsDir, id+".json") }

// uploads manages the waiting uploads.
type uploads struct {
	root *os.Root // the whole data folder
	mu   sync.Mutex
}

var uploadID = regexp.MustCompile(`^[0-9a-f]{16}$`)

func openUploads(root *os.Root) (*uploads, error) {
	if err := errors.Join(root.MkdirAll(uploadsDir, 0o700), root.MkdirAll(draftsDir, 0o755)); err != nil {
		return nil, err
	}
	_ = root.RemoveAll("admin/staging") // where older versions kept them
	u := &uploads{root: root}
	u.clear(true)
	return u, u.forget()
}

// begin makes a folder for a new upload.
func (u *uploads) begin() (*upload, error) {
	up := &upload{ID: store.NewID(), CreatedAt: time.Now().UTC().Truncate(time.Second)}
	return up, u.root.Mkdir(path.Join(draftsDir, up.ID), 0o755)
}

// receive stores the file the owner sent and unpacks it.
func (u *uploads) receive(up *upload, r io.Reader, fileName string) error {
	temp := path.Join(draftsDir, up.ID, "received")
	f, err := u.root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := unpack(u.root, temp, fileName, up.files()); err != nil {
		return err
	}
	return u.root.Remove(temp)
}

// copyFiles copies a site's files to dir, a new folder. Files are never changed in place, only
// replaced, so the copy can share them with the site and takes no time or room.
func (u *uploads) copyFiles(files *os.Root, dir string) error {
	if err := u.root.Mkdir(dir, 0o755); err != nil {
		return err
	}
	into, err := u.root.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer into.Close()
	return fs.WalkDir(files.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if err := into.MkdirAll(path.Dir(name), 0o755); err != nil {
			return err
		}
		if err := u.link(files, name, into); err == nil {
			return nil
		}
		f, err := files.Open(name) // a disk without such links
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = save(into, name, f, maxUnpacked)
		return err
	})
}

// link gives a file a second name in another folder. Both folders are inside the data folder.
func (u *uploads) link(from *os.Root, name string, to *os.Root) error {
	inside := func(root *os.Root) (string, error) { return filepath.Rel(u.root.Name(), root.Name()) }
	old, err := inside(from)
	if err != nil {
		return err
	}
	target, err := inside(to)
	if err != nil {
		return err
	}
	return u.root.Link(path.Join(filepath.ToSlash(old), name), path.Join(filepath.ToSlash(target), name))
}

// check looks for problems and keeps the result.
func (u *uploads) check(up *upload) error {
	files, err := u.root.OpenRoot(up.files())
	if err != nil {
		return err
	}
	defer files.Close()
	if up.Report, err = check.Run(files); err != nil {
		return err
	}
	return u.write(up)
}

// fix changes the links that can be fixed, then checks again. It works on a copy, which counts
// only once upload.json says so. A fix that stops halfway leaves the upload as it was.
func (u *uploads) fix(up *upload) error {
	if up.Fixed {
		return nil // a double click
	}
	old, err := u.root.OpenRoot(up.files())
	if err != nil {
		return err
	}
	defer old.Close()
	fixed := *up
	fixed.Fixed = true
	if err := u.root.RemoveAll(fixed.files()); err != nil {
		return err
	}
	if err := u.copyFiles(old, fixed.files()); err != nil {
		return err
	}
	files, err := u.root.OpenRoot(fixed.files())
	if err != nil {
		return err
	}
	defer files.Close()
	changes, err := check.Fix(files, func(name string, data []byte) error {
		return store.WriteFile(files, name, data)
	})
	if err != nil {
		return err
	}
	fixed.Changes, fixed.Changed = changes[:min(len(changes), 300)], len(changes)
	if err := u.check(&fixed); err != nil {
		return err
	}
	if err := u.root.RemoveAll(up.files()); err != nil {
		slog.Error("could not remove the files from before a fix", "error", err)
	}
	*up = fixed
	return nil
}

func (u *uploads) write(up *upload) error {
	b, err := json.Marshal(up)
	if err != nil {
		return err
	}
	return store.WriteFile(u.root, infoFile(up.ID), b)
}

func (u *uploads) get(id string) (*upload, error) {
	if !uploadID.MatchString(id) {
		return nil, store.ErrNotFound
	}
	b, err := u.root.ReadFile(infoFile(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	up := &upload{ID: id}
	if err := json.Unmarshal(b, up); err != nil {
		return nil, err
	}
	if _, err := u.root.Stat(up.files()); errors.Is(err, fs.ErrNotExist) {
		return nil, store.ErrNotFound // published, but stopped before the upload was removed
	}
	return up, nil
}

// waiting returns the uploads that need a decision, the newest first. An upload without a name is
// still on the page where it is filled in.
func (u *uploads) waiting() []*upload {
	var all []*upload
	for _, e := range u.entries() {
		if up, err := u.get(e.Name()); err == nil && up.Name != "" {
			all = append(all, up)
		}
	}
	slices.SortFunc(all, func(a, b *upload) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return all
}

func (u *uploads) remove(id string) {
	err := u.root.RemoveAll(path.Join(draftsDir, id))
	if info := u.root.Remove(infoFile(id)); !errors.Is(info, fs.ErrNotExist) {
		err = errors.Join(err, info)
	}
	if err != nil {
		slog.Error("could not remove an upload", "error", err)
	}
}

// clear removes uploads that waited too long. On startup it also removes unfinished ones.
func (u *uploads) clear(starting bool) {
	for _, e := range u.entries() {
		up, err := u.get(e.Name())
		if err != nil {
			unfinished := errors.Is(err, store.ErrNotFound)
			if !unfinished {
				slog.Error("could not read an upload", "error", err)
			}
			info, statErr := e.Info()
			if starting && unfinished || statErr == nil && time.Since(info.ModTime()) > uploadLife {
				u.remove(e.Name())
			}
			continue
		}
		if time.Since(up.CreatedAt) > uploadLife {
			u.mu.Lock()
			u.remove(up.ID)
			u.mu.Unlock()
		} else if starting { // a fix that stopped halfway leaves the folder that does not count
			other := *up
			other.Fixed = !up.Fixed
			if err := u.root.RemoveAll(other.files()); err != nil {
				slog.Error("could not remove files left by a fix", "error", err)
			}
		}
	}
}

// forget removes what is known about uploads whose files are gone.
func (u *uploads) forget() error {
	known, err := fs.ReadDir(u.root.FS(), uploadsDir)
	for _, e := range known {
		id := strings.TrimSuffix(e.Name(), ".json")
		if _, statErr := u.root.Stat(path.Join(draftsDir, id)); errors.Is(statErr, fs.ErrNotExist) {
			err = errors.Join(err, u.root.Remove(path.Join(uploadsDir, e.Name())))
		}
	}
	return err
}

func (u *uploads) entries() []fs.DirEntry {
	entries, err := fs.ReadDir(u.root.FS(), draftsDir)
	if err != nil {
		slog.Error("could not list uploads", "error", err)
	}
	return entries
}

// room reports whether the disk can take the largest allowed upload.
func (u *uploads) room(maxUpload int64) bool {
	var s syscall.Statfs_t
	if err := syscall.Statfs(u.root.Name(), &s); err != nil {
		slog.Warn("could not read the free disk space", "error", err)
		return true
	}
	return uint64(s.Bavail)*uint64(s.Bsize) > uint64(maxUpload+maxUnpacked)
}
