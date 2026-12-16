package admin

import (
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
	"syscall"
	"time"

	"golang.org/x/text/unicode/norm"

	"static-share/internal/check"
	"static-share/internal/store"
)

// A draft is an upload that the owner changes file by file in the editor. Its files are in the same
// place, so it is checked, previewed, published and cleared up like any other upload.

type draftFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func listOf(files fs.FS) ([]draftFile, error) {
	list := []draftFile{}
	err := eachFile(files, func(name string, size int64) { list = append(list, draftFile{name, size}) })
	return list, err
}

// startDraft makes a draft: a copy of a site's files, or an empty one for a new site.
func (h *Handler) startDraft(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Site    string
		Empty   bool   // without the site's files, because all of them are made again
		Version string // the files that the owner started from; the current ones if it is left out
	}
	if err := readJSON(w, r, &in); err != nil {
		h.failed(w, r, err)
		return
	}
	if !h.uploads.room(0) {
		h.failed(w, r, problem("error.diskFull"))
		return
	}
	up, err := h.uploads.begin()
	if err != nil {
		h.failed(w, r, err)
		return
	}
	up.Draft = true
	if in.Site == "" {
		err = h.uploads.root.Mkdir(up.files(), 0o755)
	} else {
		err = h.draftOf(up, in.Site, in.Empty)
		up.Version = cmp.Or(in.Version, up.Version)
	}
	if err == nil {
		err = h.uploads.write(up)
	}
	list := []draftFile{}
	if err == nil {
		list, err = h.uploads.list(up)
	}
	if err != nil {
		h.uploads.remove(up.ID)
		h.failed(w, r, err)
		return
	}
	reply(w, map[string]any{"id": up.ID, "files": list, "preview": h.previewURL(up.ID, true)})
}

func (h *Handler) draftOf(up *upload, id string, empty bool) error {
	site, err := h.sites.Get(id)
	if err != nil {
		return err
	}
	up.SiteID, up.Version = site.ID, site.Version
	if empty {
		return h.uploads.root.Mkdir(up.files(), 0o755)
	}
	return store.CopyTree(h.uploads.root, h.sites.FilesPath(site), up.files())
}

func (u *uploads) list(up *upload) ([]draftFile, error) {
	files, err := u.root.OpenRoot(up.files())
	if err != nil {
		return nil, err
	}
	defer files.Close()
	return listOf(files.FS())
}

// inDraft opens the draft of a request and checks the name of the file it is about.
func (h *Handler) inDraft(r *http.Request, do func(up *upload, files *os.Root, name string) error) error {
	h.uploads.mu.Lock()
	defer h.uploads.mu.Unlock()
	up, err := h.uploads.get(r.PathValue("id"))
	if err != nil {
		return err
	}
	if !up.Draft {
		return store.ErrNotFound
	}
	name := norm.NFC.String(r.PathValue("path"))
	if len(name) > maxPath || strings.Count(name, "/") >= maxDepth || !fs.ValidPath(name) || name == "." ||
		strings.ContainsAny(name, "\\\x00") || clutter(name) {
		return problem("edit.badName")
	}
	files, err := h.uploads.root.OpenRoot(up.files())
	if err != nil {
		return err
	}
	defer files.Close()
	return do(up, files, name)
}

// readDraftFile sends a file as it is. If it is opened by itself it must not act as an admin page.
func (h *Handler) readDraftFile(w http.ResponseWriter, r *http.Request) {
	err := h.inDraft(r, func(_ *upload, files *os.Root, name string) error {
		return sendFile(w, files, name)
	})
	if err != nil {
		h.failed(w, r, err)
	}
}

// writeDraftFile adds a file or replaces one. The limits are those of an upload.
func (h *Handler) writeDraftFile(w http.ResponseWriter, r *http.Request) {
	// It is received first, so that a slow connection does not hold up other changes.
	temp := path.Join(uploadsDir, "part-"+store.NewID())
	defer h.uploads.root.Remove(temp)
	var size int64
	f, err := h.uploads.root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err == nil {
		size, err = io.Copy(f, http.MaxBytesReader(w, r.Body, h.cfg.MaxUpload))
		err = errors.Join(err, f.Close())
	}
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		err = problem("upload.tooLarge", "mb", h.cfg.MaxUpload>>20)
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	err = h.inDraft(r, func(up *upload, files *os.Root, name string) error {
		count, total := 1, size
		folders := map[string]bool{}
		within := func(file string) {
			for dir := path.Dir(file); dir != "." && !folders[dir]; dir = path.Dir(dir) {
				folders[dir] = true
			}
		}
		within(name)
		if err := eachFile(files.FS(), func(other string, n int64) {
			if other != name {
				count, total = count+1, total+n
				within(other)
			}
		}); err != nil {
			return err
		}
		if count > maxFiles {
			return problem("edit.files", "n", maxFiles)
		}
		if len(folders) > maxFiles {
			return problem("edit.folders", "n", maxFiles)
		}
		if total > maxUnpacked {
			return problem("zip.large", "mb", maxUnpacked>>20)
		}
		if info, err := files.Stat(name); err == nil && info.IsDir() {
			return problem("zip.clash", "file", name)
		}
		err := files.MkdirAll(path.Dir(name), 0o755)
		if err == nil {
			// A rename leaves other names of the same file alone, such as the one in the live site.
			err = h.uploads.root.Rename(temp, path.Join(up.files(), name))
		}
		if errors.Is(err, syscall.ENOTDIR) || errors.Is(err, fs.ErrExist) || errors.Is(err, syscall.ENAMETOOLONG) {
			return problem("zip.clash", "file", name)
		}
		if err == nil && time.Since(up.CreatedAt) > 10*time.Minute { // it is still being worked on
			up.CreatedAt = time.Now().UTC().Truncate(time.Second)
			err = h.uploads.write(up)
		}
		return err
	})
	if err != nil {
		h.failed(w, r, err)
		return
	}
	reply(w, nil)
}

func (h *Handler) deleteDraftFile(w http.ResponseWriter, r *http.Request) {
	err := h.inDraft(r, func(_ *upload, files *os.Root, name string) error {
		if name == "index.html" {
			return problem("edit.index")
		}
		err := files.Remove(name)
		if errors.Is(err, fs.ErrNotExist) {
			return store.ErrNotFound
		}
		for dir := path.Dir(name); err == nil && dir != "."; dir = path.Dir(dir) {
			if files.Remove(dir) != nil { // it has other files
				break
			}
		}
		return err
	})
	if err != nil {
		h.failed(w, r, err)
		return
	}
	reply(w, nil)
}

// problemIn returns the first problem in a draft, or nil. A draft without a first page is an error.
func (h *Handler) problemIn(up *upload) (*check.Problem, error) {
	files, err := h.uploads.root.OpenRoot(up.files())
	if err != nil {
		return nil, err
	}
	defer files.Close()
	if info, err := files.Stat("index.html"); err != nil || info.Size() == 0 {
		return nil, problem("edit.empty")
	}
	report, err := check.Run(files)
	if err != nil || len(report.Problems) == 0 {
		return nil, err
	}
	for _, p := range report.Problems { // a missing file matters most
		if p.Kind == check.Missing {
			return &p, nil
		}
	}
	return &report.Problems[0], nil
}

// draftAction runs something on a draft, one at a time.
func (h *Handler) draftAction(w http.ResponseWriter, r *http.Request, action func(*upload) (any, error)) {
	h.uploadAction(w, r, func(up *upload) (any, error) {
		if !up.Draft {
			return nil, store.ErrNotFound
		}
		return action(up)
	})
}

// checkDraft tells the owner about the first problem, if there is one.
func (h *Handler) checkDraft(w http.ResponseWriter, r *http.Request) {
	h.draftAction(w, r, func(up *upload) (any, error) {
		found, err := h.problemIn(up)
		return map[string]any{"problem": found}, err
	})
}

// publishDraft puts a draft live. If it has a problem, the owner is told and can go on anyway.
func (h *Handler) publishDraft(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name, Alias string
		Gate        json.RawMessage
		Anyway      bool // the problem that was found does not matter
		Replace     bool // newer files on the site do not matter
	}
	if err := readJSON(w, r, &in); err != nil {
		h.failed(w, r, err)
		return
	}
	h.draftAction(w, r, func(up *upload) (any, error) {
		found, err := h.problemIn(up)
		if err != nil {
			return nil, err
		}
		if found != nil && !in.Anyway {
			return map[string]any{"problem": found}, nil
		}
		if up.SiteID == "" {
			up.Name, up.Alias = cleanName(in.Name), cleanAlias(in.Alias)
			if up.Name == "" {
				return nil, problem("name.needed")
			}
			if err := h.aliasFree(up.Alias); err != nil {
				return nil, err
			}
			if up.Gate, err = readGate(in.Gate, nil); err != nil {
				return nil, err
			}
		}
		if in.Replace { // the newer files are kept for a day, so this can be undone
			up.Version = ""
		}
		site, err := h.publish(up)
		if errors.Is(err, store.ErrChanged) {
			return map[string]any{"problem": check.Problem{Kind: newer}}, nil
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"site": h.siteJSON(site)}, nil
	})
}

// newer says that a site got other files while the owner was editing it.
const newer check.Kind = "newer"
