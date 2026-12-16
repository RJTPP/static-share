package admin

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"html/template"
	"io/fs"
	"log/slog"
	"maps"
	"net/http"
	"path"
	"strings"
	"time"

	"static-share/internal/store"
)

//go:embed pages static
var assets embed.FS

// view holds the values that a page shows.
type view map[string]any

func (v view) with(name string, value any) view {
	c := maps.Clone(v)
	if c == nil {
		c = view{}
	}
	c[name] = value
	return c
}

var pages = func() map[string]*template.Template {
	funcs := template.FuncMap{
		"date":  func(t time.Time) string { return t.Format("2 January 2006") },
		"asset": func(name string) string { return "/static/" + name + "?v=" + assetVersion },
	}
	layout := template.Must(template.New("layout.html").Funcs(funcs).ParseFS(assets, "pages/layout.html"))
	all := map[string]*template.Template{}
	files, _ := fs.Glob(assets, "pages/*.html")
	for _, f := range files {
		name := strings.TrimSuffix(path.Base(f), ".html")
		if name != "layout" {
			all[name] = template.Must(template.Must(layout.Clone()).ParseFS(assets, f))
		}
	}
	return all
}()

// assetVersion changes with the files, so browsers can keep them until then.
var assetVersion = func() string {
	h := sha256.New()
	files, _ := fs.Glob(assets, "static/*")
	for _, f := range files {
		b, _ := assets.ReadFile(f)
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}()

func static(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("v") == assetVersion {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeFileFS(w, r, assets, strings.TrimPrefix(path.Clean(r.URL.Path), "/"))
}

func (h *Handler) render(w http.ResponseWriter, status int, page string, v view) {
	var b bytes.Buffer
	if err := pages[page].ExecuteTemplate(&b, "layout.html", v); err != nil {
		slog.Error("could not write a page", "page", page, "error", err)
		http.Error(w, "Something went wrong.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(b.Bytes())
}

var notices = map[string]string{
	"password": "Your password was changed. Other devices have been logged out.",
	"saved":    "Saved.",
	"replaced": "The new files are live. The link is the same.",
	"gate":     "Saved. This applies to everyone from now on, including people who opened the card before.",
	"on":       "The card is on. Its link works again.",
	"off":      "The card is off. Its link shows “This page isn’t available”.",
	"new-link": "The card has a new link. The old one no longer works.",
	"deleted":  "The card was deleted.",
	"checked":  "No problems found.",
	"canceled": "Cancelled. Nothing was changed.",
	"no-alias": "The card is live, but its readable link could not be used. Choose another one below.",
}

// notice picks the message for the result of the last action.
func (h *Handler) notice(r *http.Request) view {
	return view{"Notice": notices[r.URL.Query().Get("done")], "Created": r.URL.Query().Get("done") == "created"}
}

// cardView is a card with its addresses.
type cardView struct {
	*store.Card
	Link      string // the one to share
	Permanent string
}

func (h *Handler) view(c *store.Card) cardView {
	base := h.cfg.ShareURL.String() + "/s/"
	v := cardView{Card: c, Permanent: base + c.Token + "/"}
	v.Link = v.Permanent
	if c.Alias != "" {
		v.Link = base + c.Alias
	}
	return v
}
