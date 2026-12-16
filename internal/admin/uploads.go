package admin

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"regexp"
	"slices"
	"sync"
	"syscall"
	"time"

	"static-share/internal/check"
	"static-share/internal/store"
)

const (
	stagingDir = "admin/staging"
	uploadLife = 24 * time.Hour
)

// upload is a set of files that waits for the owner's decision. It lives in its own folder:
//
//	admin/staging/<id>/upload.json
//	admin/staging/<id>/files/
type upload struct {
	ID        string         `json:"-"`
	CardID    string         `json:"cardId,omitempty"` // empty for a new card
	Recheck   bool           `json:"recheck,omitempty"`
	Version   string         `json:"version,omitempty"` // what a recheck copied
	Name      string         `json:"name"`
	Alias     string         `json:"alias,omitempty"`
	Gate      *store.Gate    `json:"gate,omitempty"`
	Report    *check.Report  `json:"report"`
	Fixed     bool           `json:"fixed,omitempty"`
	Changes   []check.Change `json:"changes,omitempty"`
	CreatedAt time.Time      `json:"createdAt"`
}

func (u *upload) files() string { return path.Join(stagingDir, u.ID, "files") }

// uploads manages the waiting uploads.
type uploads struct {
	root *os.Root // the whole data folder
	mu   sync.Mutex
}

var uploadID = regexp.MustCompile(`^[0-9a-f]{16}$`)

func openUploads(root *os.Root) (*uploads, error) {
	if err := root.MkdirAll(stagingDir, 0o700); err != nil {
		return nil, err
	}
	u := &uploads{root: root}
	u.clear(true)
	return u, nil
}

// begin makes a folder for a new upload.
func (u *uploads) begin() (*upload, error) {
	id := make([]byte, 8)
	rand.Read(id)
	up := &upload{ID: hex.EncodeToString(id), CreatedAt: time.Now().UTC().Truncate(time.Second)}
	return up, u.root.Mkdir(path.Join(stagingDir, up.ID), 0o700)
}

// receive stores the file the owner sent and unpacks it.
func (u *uploads) receive(up *upload, r io.Reader, fileName string) error {
	temp := path.Join(stagingDir, up.ID, "received")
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

// copyCard fills the upload with a card's current files, to check or fix them.
func (u *uploads) copyCard(up *upload, files *os.Root) error {
	if err := u.root.Mkdir(up.files(), 0o755); err != nil {
		return err
	}
	into, err := u.root.OpenRoot(up.files())
	if err != nil {
		return err
	}
	defer into.Close()
	return fs.WalkDir(files.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		f, err := files.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = save(into, name, f, maxUnpacked)
		return err
	})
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

// fix changes the links that can be fixed, then checks again.
func (u *uploads) fix(up *upload) error {
	files, err := u.root.OpenRoot(up.files())
	if err != nil {
		return err
	}
	changes, err := check.Fix(files, func(name string, data []byte) error {
		return store.WriteFile(files, name, data)
	})
	files.Close()
	if err != nil {
		return err
	}
	up.Fixed, up.Changes = true, append(up.Changes, changes...)
	return u.check(up)
}

func (u *uploads) write(up *upload) error {
	b, err := json.Marshal(up)
	if err != nil {
		return err
	}
	return store.WriteFile(u.root, path.Join(stagingDir, up.ID, "upload.json"), b)
}

func (u *uploads) get(id string) (*upload, error) {
	if !uploadID.MatchString(id) {
		return nil, store.ErrNotFound
	}
	b, err := u.root.ReadFile(path.Join(stagingDir, id, "upload.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	up := &upload{ID: id}
	return up, json.Unmarshal(b, up)
}

// waiting returns the uploads that need a decision, the newest first.
func (u *uploads) waiting() []*upload {
	var all []*upload
	for _, e := range u.entries() {
		if up, err := u.get(e.Name()); err == nil {
			all = append(all, up)
		}
	}
	slices.SortFunc(all, func(a, b *upload) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return all
}

func (u *uploads) remove(id string) {
	if err := u.root.RemoveAll(path.Join(stagingDir, id)); err != nil {
		slog.Error("could not remove an upload", "error", err)
	}
}

// clear removes uploads that waited too long. On startup it also removes unfinished ones.
func (u *uploads) clear(starting bool) {
	for _, e := range u.entries() {
		up, err := u.get(e.Name())
		if err != nil {
			info, statErr := e.Info()
			if starting || statErr != nil || time.Since(info.ModTime()) > uploadLife {
				u.remove(e.Name())
			}
			continue
		}
		if time.Since(up.CreatedAt) > uploadLife {
			u.mu.Lock()
			u.remove(up.ID)
			u.mu.Unlock()
		}
	}
}

func (u *uploads) entries() []fs.DirEntry {
	entries, err := fs.ReadDir(u.root.FS(), stagingDir)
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
