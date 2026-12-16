package admin

import (
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"

	"golang.org/x/text/unicode/norm"

	"static-share/internal/store"
	"static-share/internal/web"
)

// made remembers how a site was made from a template: the answers, and a copy of the template as it
// was. It belongs to one version of the site's files, so going back to older files also brings back
// their answers, and other files make it an ordinary site.
//
//	admin/made/<site id>/<version>.json
//	admin/uploads/<id>.made              for a draft that is not live yet
type made struct{ root *os.Root }

const (
	madeDir = "admin/made"
	maxMade = 16 << 20 // the text of a template, the answers, and what JSON adds
)

func (m made) file(site, version string) string { return path.Join(madeDir, site, version+".json") }
func draftMade(id string) string                { return path.Join(uploadsDir, id+".made") }

func (m made) has(c *store.Site) bool {
	_, err := m.root.Stat(m.file(c.ID, c.Version))
	return err == nil
}

// take copies what is known about a draft to the version of the site that it is about to become. It
// comes before that version is live, so a site from a template never goes without its answers.
func (m made) take(draft string) func(*store.Site) error {
	return func(c *store.Site) error {
		b, err := m.root.ReadFile(draftMade(draft))
		if errors.Is(err, fs.ErrNotExist) {
			return nil // not from a template
		}
		if err == nil {
			err = m.root.MkdirAll(path.Join(madeDir, c.ID), 0o700)
		}
		if err == nil {
			err = store.WriteFile(m.root, m.file(c.ID, c.Version), b)
		}
		return err
	}
}

// forget removes the answers of older versions once a new one is live.
func (m made) forget(c *store.Site) {
	if err := m.keep(c); err != nil {
		slog.Error("could not remove old answers", "site", c.ID, "error", web.Cause(err))
	}
}

// keep removes the answers of versions that the site does not have any more.
func (m made) keep(c *store.Site) error {
	dir := path.Join(madeDir, c.ID)
	entries, err := fs.ReadDir(m.root.FS(), dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, e := range entries {
		version := strings.TrimSuffix(e.Name(), ".json")
		if version != c.Version && version != c.Previous {
			err = errors.Join(err, m.root.Remove(path.Join(dir, e.Name())))
		}
	}
	_ = m.root.Remove(dir) // only when it is empty
	return err
}

func (m made) remove(site string) {
	if err := m.root.RemoveAll(path.Join(madeDir, site)); err != nil {
		slog.Error("could not remove a site's answers", "site", site, "error", web.Cause(err))
	}
}

// tidy clears up after deleted sites and interrupted changes.
func (m made) tidy(sites *store.Store) {
	entries, err := fs.ReadDir(m.root.FS(), madeDir)
	if err != nil {
		return // nothing was made yet
	}
	for _, e := range entries {
		c, err := sites.Get(e.Name())
		if errors.Is(err, store.ErrNotFound) {
			m.remove(e.Name())
		} else if err == nil {
			err = m.keep(c)
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			slog.Error("could not tidy up a site's answers", "site", e.Name(), "error", web.Cause(err))
		}
	}
}

// showMade sends how a site was made.
func (h *Handler) showMade(w http.ResponseWriter, r *http.Request) {
	site, err := h.sites.Get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	b, err := h.made.root.ReadFile(h.made.file(site.ID, site.Version))
	if errors.Is(err, fs.ErrNotExist) {
		err = store.ErrNotFound
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}

// writeMade keeps how a draft was made. Only the browser needs to understand it.
func (h *Handler) writeMade(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMade))
	if err != nil {
		h.failed(w, r, problem("fill.tooLong"))
		return
	}
	if len(b) == 0 || b[0] != '{' {
		h.failed(w, r, problem("error.unclear"))
		return
	}
	h.draftAction(w, r, func(up *upload) (any, error) {
		return nil, store.WriteFile(h.made.root, draftMade(up.ID), b)
	})
}

// readSiteFile sends one file of a site as it is, such as a photo that the owner wants to keep in a
// new version. If it is opened by itself it must not act as an admin page.
func (h *Handler) readSiteFile(w http.ResponseWriter, r *http.Request) {
	site, err := h.sites.Get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	files, err := h.sites.Files(site)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	defer files.Close()
	if err := sendFile(w, files, norm.NFC.String(r.PathValue("path"))); err != nil {
		h.failed(w, r, err)
	}
}

// sendFile returns store.ErrNotFound when there is no such file.
func sendFile(w http.ResponseWriter, files *os.Root, name string) error {
	if !fs.ValidPath(name) {
		return store.ErrNotFound
	}
	f, err := files.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return store.ErrNotFound
	}
	if err != nil {
		return err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || info.IsDir() {
		return errors.Join(err, store.ErrNotFound)
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Content-Type", "application/octet-stream")
	if _, err := io.Copy(w, f); err != nil {
		slog.Warn("could not send a file", "error", web.Cause(err)) // it has begun, so no other answer fits
	}
	return nil
}
