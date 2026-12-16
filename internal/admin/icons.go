package admin

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"

	"static-share/internal/icon"
	"static-share/internal/store"
	"static-share/internal/web"
)

const iconsDir = "admin/icons"

// iconState says which icon a site has. It is kept apart from the site, because visitors never
// need it:
//
//	admin/icons/<site id>/icon.json
//	admin/icons/<site id>/<sum>      an image that icon.json names
type iconState struct {
	Choice  string    `json:"choice,omitempty"`  // "own", "letter", or empty for the site's own icon
	Found   *iconFile `json:"found,omitempty"`   // from the site's files
	Version string    `json:"version,omitempty"` // the files that Found was looked for in
	Own     *iconFile `json:"own,omitempty"`     // uploaded by the owner
}

type iconFile struct {
	Sum  string `json:"sum"`
	Type string `json:"type"`
	Fill bool   `json:"fill,omitempty"`
	Name string `json:"name,omitempty"` // the file in the site
}

// shown returns the icon to show, or nil for the letter.
func (s *iconState) shown() *iconFile {
	switch s.Choice {
	case "letter":
		return nil
	case "own":
		return s.Own
	}
	return s.Found
}

type icons struct {
	root  *os.Root // the whole data folder
	sites *store.Store
	mu    sync.Mutex
}

func (i *icons) path(id string, name ...string) string {
	return path.Join(append([]string{iconsDir, id}, name...)...)
}

// get returns the site's icons for showing. A site without any has an empty state.
func (i *icons) get(id string) *iconState {
	s, err := i.read(id)
	if err != nil {
		slog.Error("could not read a site's icon", "site", id, "error", web.Cause(err))
		return &iconState{}
	}
	return s
}

func (i *icons) read(id string) (*iconState, error) {
	s := &iconState{}
	b, err := i.root.ReadFile(i.path(id, "icon.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	return s, json.Unmarshal(b, s)
}

// change edits the state of a site that exists. An edit can add an image with the save function
// it gets. The lock covers the whole edit, so the site cannot be deleted or get another icon
// in between.
func (i *icons) change(id string, edit func(site *store.Site, s *iconState, save func(*icon.Icon) (*iconFile, error)) error) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	site, err := i.sites.Get(id)
	if err != nil {
		return err
	}
	s, err := i.read(id) // stop on an error, or the owner's image would be lost
	if err != nil {
		return err
	}
	if err := i.root.MkdirAll(i.path(id), 0o700); err != nil {
		return err
	}
	err = edit(site, s, func(p *icon.Icon) (*iconFile, error) {
		sum := sha256.Sum256(p.Data)
		f := &iconFile{Sum: hex.EncodeToString(sum[:16]), Type: p.Type, Fill: p.Fill}
		return f, store.WriteFile(i.root, i.path(id, f.Sum), p.Data)
	})
	if err != nil {
		return err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := store.WriteFile(i.root, i.path(id, "icon.json"), b); err != nil {
		return err
	}
	return i.tidy(id, s)
}

// tidy removes images that the state does not name.
func (i *icons) tidy(id string, s *iconState) error {
	keep := map[string]bool{"icon.json": true}
	for _, f := range []*iconFile{s.Found, s.Own} {
		if f != nil {
			keep[f.Sum] = true
		}
	}
	entries, err := fs.ReadDir(i.root.FS(), i.path(id))
	for _, e := range entries {
		if !keep[e.Name()] {
			err = errors.Join(err, i.root.Remove(i.path(id, e.Name())))
		}
	}
	return err
}

// find looks for the icon in the site's current files. Without one the letter is shown, so a
// failure is only logged, and the next start tries again.
func (i *icons) find(id string) {
	err := i.change(id, func(site *store.Site, s *iconState, save func(*icon.Icon) (*iconFile, error)) error {
		files, err := i.sites.Files(site)
		if err != nil {
			return err
		}
		defer files.Close()
		s.Found, s.Version = nil, site.Version
		found, name := icon.Find(files)
		if found == nil {
			return nil
		}
		if s.Found, err = save(found); err == nil {
			s.Found.Name = name
		}
		return err
	})
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		slog.Error("could not look for a site's icon", "site", id, "error", web.Cause(err))
	}
}

func (i *icons) remove(id string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if err := i.root.RemoveAll(i.path(id)); err != nil {
		slog.Error("could not remove a site's icon", "site", id, "error", web.Cause(err))
	}
}

// sync finds icons for sites whose files were not looked at yet, and clears up after deleted sites
// and interrupted changes.
func (i *icons) sync() error {
	if err := i.root.MkdirAll(iconsDir, 0o700); err != nil {
		return err
	}
	all, err := i.sites.List()
	if err != nil {
		return err
	}
	exists := map[string]bool{}
	for _, site := range all {
		exists[site.ID] = true
		s, err := i.read(site.ID)
		switch {
		case err != nil:
			slog.Error("could not read a site's icon", "site", site.ID, "error", web.Cause(err))
		case s.Version != site.Version:
			i.find(site.ID)
		default:
			if err := i.tidy(site.ID, s); err != nil {
				slog.Error("could not clear up a site's icons", "site", site.ID, "error", web.Cause(err))
			}
		}
	}
	entries, err := fs.ReadDir(i.root.FS(), iconsDir)
	for _, e := range entries {
		if !exists[e.Name()] {
			i.remove(e.Name())
		}
	}
	return err
}

var iconSum = regexp.MustCompile(`^[0-9a-f]{32}$`)

// iconImage serves one of a site's icons. The address names its content, so it never changes.
func (h *Handler) iconImage(w http.ResponseWriter, r *http.Request) {
	site, err := h.sites.Get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	sum := r.PathValue("sum")
	state := h.icons.get(site.ID)
	for _, f := range []*iconFile{state.Found, state.Own} {
		if f == nil || f.Sum != sum || !iconSum.MatchString(sum) {
			continue
		}
		data, err := h.icons.root.ReadFile(h.icons.path(site.ID, sum))
		if err != nil {
			h.failed(w, r, err)
			return
		}
		// The image is from an upload. If it is opened by itself, it must not act as an admin page.
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; sandbox")
		w.Header().Set("Content-Type", f.Type)
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		w.Write(data)
		return
	}
	h.failed(w, r, store.ErrNotFound)
}

// iconJSON is a site's icon for the browser.
type iconJSON struct {
	Choice string     `json:"choice"` // "site", "own" or "letter"
	Found  *imageJSON `json:"found"`
	Own    *imageJSON `json:"own"`
}

type imageJSON struct {
	URL  string `json:"url"`
	Fill bool   `json:"fill"` // a full picture, not a logo that needs a tile behind it
	// Go cannot look into a WebP, so the browser decides about one with see-through parts.
	Unsure bool `json:"unsure,omitempty"`
}

func (h *Handler) iconJSON(id string) iconJSON {
	image := func(f *iconFile) *imageJSON {
		if f == nil {
			return nil
		}
		return &imageJSON{URL: "/api/sites/" + id + "/icons/" + f.Sum, Fill: f.Fill, Unsure: f.Type == "image/webp" && !f.Fill}
	}
	s := h.icons.get(id)
	return iconJSON{Choice: cmp.Or(s.Choice, "site"), Found: image(s.Found), Own: image(s.Own)}
}

var errIconSize = problem("icon.large")

// changeIcon saves the choice of icon. A new image is chosen by uploading it.
func (h *Handler) changeIcon(w http.ResponseWriter, r *http.Request) {
	site, err := h.sites.Get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	choice, picture, err := readIconForm(w, r)
	if err == nil {
		err = h.icons.change(site.ID, func(_ *store.Site, s *iconState, save func(*icon.Icon) (*iconFile, error)) (err error) {
			switch {
			case picture != nil && choice != "own":
				err = problem("error.unclear")
			case picture != nil:
				s.Choice = "own"
				s.Own, err = save(picture)
			case choice == "own" && s.Own == nil:
				err = problem("icon.none")
			case choice == "own", choice == "letter":
				s.Choice = choice
			case choice == "site":
				s.Choice = ""
			default:
				err = problem("error.unclear")
			}
			return err
		})
	}
	h.replySite(w, r, site.ID, err)
}

// readIconForm returns the choice, and the uploaded image if there is one.
func readIconForm(w http.ResponseWriter, r *http.Request) (string, *icon.Icon, error) {
	const limit = icon.MaxBytes + maxJSON
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	// The whole form fits in memory, so nothing is written to a temporary file.
	if err := r.ParseMultipartForm(limit); err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) || strings.Contains(err.Error(), "too large") {
			return "", nil, errIconSize
		}
		return "", nil, problem("error.unclear")
	}
	choice := r.PostFormValue("choice")
	files := r.MultipartForm.File["image"]
	if len(files) == 0 || files[0].Size == 0 {
		return choice, nil, nil
	}
	f, err := files[0].Open()
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	data := make([]byte, files[0].Size)
	if _, err := f.ReadAt(data, 0); err != nil {
		return "", nil, err
	}
	picture, err := icon.ReadUpload(data)
	switch {
	case errors.Is(err, icon.ErrSmall):
		err = problem("icon.small")
	case errors.Is(err, icon.ErrLarge):
		err = errIconSize
	case errors.Is(err, icon.ErrFormat):
		err = problem("icon.wrongType")
	}
	return choice, picture, err
}
