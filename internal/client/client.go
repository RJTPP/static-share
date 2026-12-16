// Package client serves sites to visitors. It only reads the sites, and counts how often they are opened.
package client

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"static-share/internal/auth"
	"static-share/internal/config"
	"static-share/internal/opens"
	"static-share/internal/store"
	"static-share/internal/web"
)

// Handler answers requests from visitors.
type Handler struct {
	cfg        *config.Config
	sites      *store.Reader
	opens      *opens.Recorder // nil when nothing is counted
	perVisitor *auth.Limiter   // wrong answers by one visitor on one site
	perSite    *auth.Limiter   // wrong answers on one site
}

// New makes the visitor side of the app.
func New(cfg *config.Config, sites *store.Reader, counts *opens.Recorder) *Handler {
	return &Handler{
		cfg: cfg, sites: sites, opens: counts,
		perVisitor: auth.NewLimiter(10, 15*time.Minute), perSite: auth.NewLimiter(100, time.Hour),
	}
}

// ServeHTTP does its own routing, because http.ServeMux redirects unusual paths and those belong
// to the sites.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/healthz":
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Access-Control-Allow-Origin", "*") // the owner's browser tests the share address with it
		w.Write([]byte("static-share\n"))
	case r.URL.Path == web.FontPath:
		web.ServeFont(w)
	case strings.HasPrefix(r.URL.Path, "/s/"):
		h.site(w, r)
	case strings.HasPrefix(r.URL.Path, "/p/"):
		h.preview(w, r)
	case strings.HasPrefix(r.URL.Path, "/unlock/"):
		h.unlock(w, r)
	default:
		h.rootLink(w, r)
	}
}

// site handles /s/<token>/..., and /s/<alias> which forwards there.
func (h *Handler) site(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed.", http.StatusMethodNotAllowed)
		return
	}
	name, file, slash := strings.Cut(strings.TrimPrefix(r.URL.Path, "/s/"), "/")

	site, err := h.sites.ByToken(name)
	// Without the slash, relative links in the site would miss its folder. Other spellings of the
	// address, such as /s%2F, are sent to the usual one, so rules in a proxy see only that.
	forward := !slash || !strings.HasPrefix(r.URL.EscapedPath(), "/s/"+name+"/")
	if errors.Is(err, store.ErrNotFound) {
		site, err = h.sites.ByAlias(strings.ToLower(name))
		forward = true
	}
	if err != nil || !site.Enabled {
		h.unavailable(w, err)
		return
	}
	if forward {
		redirect(w, r, "/s/"+site.Token+"/", (&url.URL{Path: file}).EscapedPath())
		return
	}
	if !h.unlocked(r, site) {
		h.gate(w, site, http.StatusForbidden, "")
		return
	}
	// A site must not keep running from a visitor's browser after it is replaced or turned off.
	if r.Header.Get("Service-Worker") == "script" {
		h.missing(w)
		return
	}
	files, err := h.sites.Files(site)
	if err != nil {
		slog.Error("could not open a site's files", "site", site.ID, "error", web.Cause(err))
		h.unavailable(w, nil)
		return
	}
	defer files.Close()
	h.serveFile(w, r, served{files: files, base: "/s/" + site.Token + "/", id: site.ID, version: site.Version, counted: true}, file)
}

// preview handles /p/<what>/..., which shows the owner a site or a draft without its gate. It is the
// same code that serves visitors, so what works here works for them.
func (h *Handler) preview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed.", http.StatusMethodNotAllowed)
		return
	}
	name, file, slash := strings.Cut(strings.TrimPrefix(r.URL.Path, "/p/"), "/")
	settings, err := h.sites.Settings()
	if err != nil {
		h.unavailable(w, err)
		return
	}
	id, draft, err := settings.Preview(name, time.Now())
	if err != nil || !slash || r.Header.Get("Service-Worker") == "script" {
		h.unavailable(w, err)
		return
	}
	from := served{base: "/p/" + name + "/", id: id}
	if draft {
		from.files, err = h.sites.Draft(id)
	} else {
		var site *store.Site
		if site, err = h.sites.Get(id); err == nil {
			from.version = site.Version
			from.files, err = h.sites.Files(site)
		}
	}
	if err != nil {
		h.unavailable(w, err)
		return
	}
	defer from.files.Close()
	h.serveFile(w, r, from, file)
}

// rootLink handles links such as /style.css, which miss the site's folder. The page that asked
// is in the Referer header, and its path names the site.
func (h *Handler) rootLink(w http.ResponseWriter, r *http.Request) {
	from, err := url.Parse(r.Referer())
	share := h.share()
	if err == nil && share != nil && (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
		from.Scheme == share.Scheme && strings.EqualFold(from.Host, share.Host) {
		path := strings.SplitN(from.Path, "/", 4) // "", "s", the token, the rest
		if len(path) == 4 && (path[1] == "s" && store.ValidToken(path[2]) || path[1] == "p" && previewName.MatchString(path[2])) {
			redirect(w, r, "/"+path[1]+"/"+path[2]+"/", strings.TrimPrefix(r.URL.EscapedPath(), "/"))
			return
		}
	}
	h.unavailable(w, nil)
}

// share is the address that visitors use. It can change while the app runs.
func (h *Handler) share() *url.URL {
	s, err := h.sites.Settings()
	if err != nil {
		slog.Error("could not read the settings", "error", web.Cause(err))
		return nil
	}
	return s.Share()
}

var previewName = regexp.MustCompile(`^[a-z]+-[0-9a-f]{16}\.[0-9]+\.[A-Za-z0-9_-]+$`)

// redirect sends the visitor to a path inside a site, whose own address is base. It must not be
// stored: an alias can move, and two sites can both ask for /style.css.
func redirect(w http.ResponseWriter, r *http.Request, base, escapedPath string) {
	to := base + escapedPath
	if r.URL.RawQuery != "" {
		to += "?" + r.URL.RawQuery
	}
	web.PrivateHeaders(w.Header())
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", to)
	w.WriteHeader(http.StatusFound)
}

var unavailablePage = web.NewVisitorPage(`
{{define "title"}}{{t "visit.gone"}}{{end}}
{{define "body"}}{{blind}}
<div class="words"><h1>{{t "visit.gone"}}</h1><p class="dim">{{t "visit.goneText"}}</p></div>{{end}}`)

// unavailable gives the same answer for an unknown link, an old one and a site that is off.
func (h *Handler) unavailable(w http.ResponseWriter, err error) {
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		slog.Error("could not read a site", "error", web.Cause(err))
	}
	unavailablePage.Write(w, http.StatusNotFound, nil)
}

// missing answers for a file that is not in the site.
func (h *Handler) missing(w http.ResponseWriter) {
	web.PrivateHeaders(w.Header())
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, "Not found.", http.StatusNotFound)
}
