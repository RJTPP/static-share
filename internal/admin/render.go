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
	"unicode"

	"static-share/internal/store"
	"static-share/internal/web"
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
		"date": func(t time.Time) string {
			if t.Year() == time.Now().UTC().Year() {
				return t.Format("2 January")
			}
			return t.Format("2 January 2006")
		},
		"icon": web.Icon,
		// These gather values for a small template that is used in several places.
		"tile": func(of any, size string) view {
			if s, ok := of.(siteView); ok {
				return view{"Letter": s.Letter, "Tone": s.Tone, "Size": size, "Off": !s.Enabled, "Icon": s.Icon}
			}
			v := of.(view)
			return view{"Letter": v["Letter"], "Tone": v["Tone"], "Size": size, "Off": false, "Icon": v["Icon"]}
		},
		"option": func(value, text, hint, chosen string) view {
			return view{"Value": value, "Text": text, "Hint": hint, "On": value == chosen}
		},
		"row": func(icon, text, hint, href string) view {
			return view{"Icon": icon, "Text": text, "Hint": hint, "Href": href, "Danger": false}
		},
		"segment": func(text, href string, on bool) view { return view{"Text": text, "Href": href, "On": on} },
		"danger":  func(row view) view { return row.with("Danger", true) },
		"scene":   web.Scene,
		"asset":   func(name string) string { return "/static/" + name + "?v=" + assetVersion },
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
	if path.Ext(r.URL.Path) == ".webmanifest" { // Go does not know this type
		w.Header().Set("Content-Type", "application/manifest+json")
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
	"gate":     "Saved. This applies to everyone from now on, including people who opened the site before.",
	"on":       "The site is on. Its link works again.",
	"off":      "The site is off. Its link shows “This page isn’t available”.",
	"new-link": "The site has a new link. The old one no longer works.",
	"deleted":  "The site was deleted.",
	"checked":  "No problems found.",
	"canceled": "Cancelled. Nothing was changed.",
	"no-alias": "The site is live, but its readable link could not be used. Choose another one below.",
}

// notice picks the message for the result of the last action.
func (h *Handler) notice(r *http.Request) view {
	return view{"Notice": notices[r.URL.Query().Get("done")], "Created": r.URL.Query().Get("done") == "created"}
}

// siteView is a site with its addresses.
type siteView struct {
	*store.Site
	Link      string // the one to share
	Permanent string
	Short     string    // Link without https://
	Letter    string    // for the tile
	Tone      int       // the tile's colour
	Icon      *iconView // shown instead of the letter, if there is one
	IconFrom  string    // where it comes from, in words
}

// tones is how many tile colours there are in the stylesheet.
const tones = 6

func (h *Handler) view(c *store.Site) siteView {
	base := h.cfg.ShareURL.String() + "/s/"
	v := siteView{Site: c, Permanent: base + c.Token + "/"}
	v.Link = v.Permanent
	if c.Alias != "" {
		v.Link = base + c.Alias
	}
	v.Short = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(v.Link, "https://"), "http://"), "/")
	v.Letter, v.Tone = tile(c.Name, c.ID)
	state := h.icons.get(c.ID)
	v.Icon, v.IconFrom = h.iconView(c.ID, state.shown()), "Letter"
	if v.Icon != nil {
		v.IconFrom = "From the site"
		if state.Choice == "own" {
			v.IconFrom = "Your own image"
		}
	}
	return v
}

// tile picks a letter from the name and a colour from the id, which never changes.
func tile(name, id string) (string, int) {
	letter := "•"
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			letter = string(unicode.ToUpper(r))
			break
		}
	}
	sum := 0
	for _, b := range []byte(id) {
		sum += int(b)
	}
	return letter, sum % tones
}
