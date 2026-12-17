// Package admin is the owner's side of the app: login, uploads and site settings.
package admin

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"static-share/internal/auth"
	"static-share/internal/config"
	"static-share/internal/store"
	"static-share/internal/web"
	"static-share/internal/words"
)

const (
	loginLife = 30 * 24 * time.Hour
	cookieUse = "owner"
	maxJSON   = 64 << 10
)

// Handler answers requests from the owner.
type Handler struct {
	cfg     *config.Config
	sites   *store.Store
	uploads *uploads
	owner   *ownerStore
	icons   *icons
	groups  *groups
	made    made

	templates *ownTemplates
	opens     *os.Root      // written by the client
	logins    *auth.Limiter // wrong passwords from one address
	networks  *auth.Limiter // and from one large IPv6 network, where each address costs nothing
	sizes     sizes
	mux       *http.ServeMux

	mu       sync.Mutex
	settings store.Settings // as they were last saved
}

// New makes the owner's side of the app.
func New(cfg *config.Config, sites *store.Store) (*Handler, error) {
	up, err := openUploads(sites.Root())
	if err != nil {
		return nil, err
	}
	pictures := &icons{root: sites.Root(), sites: sites}
	if err := pictures.sync(); err != nil {
		return nil, err
	}
	h := &Handler{
		cfg: cfg, sites: sites, uploads: up, owner: &ownerStore{root: sites.Root()}, icons: pictures, groups: &groups{root: sites.Root()}, made: made{root: sites.Root()},
		templates: &ownTemplates{root: sites.Root()},
		logins:    auth.NewLimiter(5, 15*time.Minute), networks: auth.NewLimiter(25, 15*time.Minute), mux: http.NewServeMux(),
	}
	if h.opens, err = openOpens(sites.Root()); err != nil {
		return nil, err
	}
	h.made.tidy(sites)
	h.templates.tidy(true)
	h.tidyOpens()
	if err := h.firstSettings(); err != nil {
		return nil, err
	}
	if n := len(cfg.AdminURLs); n > 1 {
		slog.Info("the owner can log in at more than one address", "count", n, "ADMIN_URL", cfg.AdminURLs)
	}
	for _, u := range cfg.AdminURLs {
		if u.Scheme == "http" {
			slog.Warn("passwords sent to this address are not encrypted; use it only on a private network", "ADMIN_URL", u.String())
		}
	}
	h.routes()
	return h, nil
}

func (h *Handler) routes() {
	on := func(pattern string, do http.HandlerFunc) { h.mux.HandleFunc(pattern, do) }
	on("GET /api/session", h.session)
	on("POST /api/setup", h.setup)
	on("POST /api/login", h.login)
	on("POST /api/logout", h.logout)
	on("POST /api/password", h.changePassword)

	on("GET /api/state", h.state)
	on("PUT /api/settings", h.changeSettings)

	on("PATCH /api/sites/{id}", h.changeSite)
	on("DELETE /api/sites/{id}", h.deleteSite)
	on("POST /api/sites/{id}/new-link", h.newLink)
	on("POST /api/sites/{id}/new-round", h.newRound)
	on("GET /api/sites/{id}/files", h.listFiles)
	on("GET /api/sites/{id}/files/{path...}", h.readSiteFile)
	on("POST /api/sites/{id}/files", h.replace)
	on("GET /api/sites/{id}/made", h.showMade)
	on("POST /api/sites/{id}/check", h.recheck)
	on("POST /api/sites/{id}/undo", h.undo)
	on("GET /api/sites/{id}/download", h.download)
	on("GET /api/sites/{id}/qr", h.qrCodes)
	on("POST /api/sites/{id}/icon", h.changeIcon)
	on("GET /api/sites/{id}/icons/{sum}", h.iconImage)

	on("POST /api/uploads", h.receiveUpload)
	on("PUT /api/sites/{id}/group", h.moveSite)

	on("POST /api/groups", h.createGroup)
	on("PATCH /api/groups/{id}", h.changeGroup)
	on("DELETE /api/groups/{id}", h.deleteGroup)

	on("GET /api/uploads/{id}", h.showUpload)
	on("GET /api/templates", h.listTemplates)
	on("POST /api/templates", h.saveTemplate)
	on("POST /api/templates/upload", h.addTemplate)
	on("PUT /api/templates/{id}", h.saveTemplate)
	on("DELETE /api/templates/{id}", h.deleteTemplate)
	on("POST /api/templates/{id}/copy", h.copyTemplate)
	on("GET /api/templates/{id}/download", h.downloadTemplate)
	on("GET /api/templates/{id}/pictures/{path...}", h.templatePicture)

	on("POST /api/drafts", h.startDraft)
	on("PUT /api/drafts/{id}/made", h.writeMade)
	on("GET /api/drafts/{id}/files/{path...}", h.readDraftFile)
	on("PUT /api/drafts/{id}/files/{path...}", h.writeDraftFile)
	on("DELETE /api/drafts/{id}/files/{path...}", h.deleteDraftFile)
	on("POST /api/drafts/{id}/check", h.checkDraft)
	on("POST /api/drafts/{id}/publish", h.publishDraft)
	on("DELETE /api/drafts/{id}", h.discardUpload)
	on("POST /api/uploads/{id}/fix", h.fixUpload)
	on("POST /api/uploads/{id}/publish", h.publishUpload)
	on("DELETE /api/uploads/{id}", h.discardUpload)
	on("/", func(w http.ResponseWriter, r *http.Request) { h.failed(w, r, store.ErrNotFound) })
}

// Tidy removes uploads that waited too long and files that are only kept for an undo. Call it now
// and then.
func (h *Handler) Tidy() {
	h.uploads.clear(false)
	if err := h.sites.Tidy(time.Now()); err != nil {
		slog.Error("could not tidy up the sites", "error", web.Cause(err))
	}
	h.made.tidy(h.sites)
	h.templates.tidy(false)
	h.tidyOpens()
}

// open lists the few addresses that work without a login.
var open = map[string]bool{"/api/session": true, "/api/setup": true, "/api/login": true}

// ServeHTTP lets a request through only when it may be there.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	head := w.Header()
	head.Set("Content-Security-Policy", h.policy())
	head.Set("Cache-Control", "no-store")
	head.Set("Referrer-Policy", "same-origin")
	head.Set("X-Content-Type-Options", "nosniff")
	head.Set("X-Robots-Tag", "noindex, nofollow")

	switch {
	case r.URL.Path == "/healthz":
		w.Write([]byte("ok\n"))
		return
	case r.URL.Path == web.FontPath:
		web.ServeFont(w)
		return
	case strings.HasPrefix(r.URL.Path, "/static/"):
		static(w, r)
		return
	case r.URL.Path == "/reach":
		reachPage(w)
		return
	case r.URL.Path == "/frame":
		framePage(w, r)
		return
	case !strings.HasPrefix(r.URL.Path, "/api/"):
		shell(w, r)
		return
	}

	// The sites' hostname belongs to the same site, so the login cookie alone does not prove that
	// a change came from the admin's own pages.
	if r.Method != http.MethodGet && r.Method != http.MethodHead && h.from(r) == nil {
		fail(w, http.StatusForbidden, words.T("error.origin"))
		return
	}
	if !open[r.URL.Path] {
		owner, err := h.owner.get()
		if err != nil {
			h.failed(w, r, err)
			return
		}
		if owner == nil || !h.loggedIn(r, owner) {
			fail(w, http.StatusUnauthorized, words.T("login.expired"))
			return
		}
		// Strangers get only the server's short time to send something. An upload can take longer.
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(time.Hour))
	}
	h.mux.ServeHTTP(w, r)
}

// policy says what the owner's pages may load. Only previews come from another address.
func (h *Handler) policy() string {
	share := ""
	if u := h.shareURL(); u != nil {
		share = " " + u.String()
	}
	return "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; font-src 'self'; " +
		"manifest-src 'self'; connect-src 'self'; frame-src 'self'" + share + "; form-action 'none'; base-uri 'none'; frame-ancestors 'none'"
}

// from is the one of the owner's addresses that a request says it comes from, or nil. Browsers say it
// with every change, and a page cannot make it up.
func (h *Handler) from(r *http.Request) *url.URL {
	origin := r.Header.Get("Origin")
	for _, u := range h.cfg.AdminURLs {
		if u.String() == origin {
			return u
		}
	}
	return nil
}

func cookieName(u *url.URL) string {
	if u.Scheme == "https" {
		return "__Host-owner" // the prefix keeps other hostnames from setting it
	}
	return "owner"
}

// loggedIn looks for the cookie of the address that the request comes from, so a page at an http
// address cannot use a login at an https one. Browsers do not say where a simple read comes from, but
// they do not let another address see the answer either.
func (h *Handler) loggedIn(r *http.Request, o *owner) bool {
	from := h.from(r)
	for _, u := range h.cfg.AdminURLs {
		if from != nil && from != u {
			continue
		}
		if c, err := r.Cookie(cookieName(u)); err == nil && auth.Signed(o.SessionKey, cookieUse, c.Value, time.Now()) {
			return true
		}
	}
	return false
}

// setLogin answers a change, so the request always comes from one of the owner's addresses.
func (h *Handler) setLogin(w http.ResponseWriter, r *http.Request, o *owner) {
	u := h.from(r)
	http.SetCookie(w, &http.Cookie{
		Name: cookieName(u), Value: auth.Sign(o.SessionKey, cookieUse, time.Now().Add(loginLife)),
		Path: "/", MaxAge: int(loginLife.Seconds()), HttpOnly: true, Secure: u.Scheme == "https", SameSite: http.SameSiteStrictMode,
	})
}

// session tells the browser app where to start. With a login it also sends the lists, because the
// app would ask for them next.
func (h *Handler) session(w http.ResponseWriter, r *http.Request) {
	o, err := h.owner.get()
	if err != nil {
		h.failed(w, r, err)
		return
	}
	switch {
	case o == nil:
		reply(w, map[string]any{"state": "setup"})
	case !h.loggedIn(r, o):
		reply(w, map[string]any{"state": "login"})
	default:
		lists, err := h.lists()
		if err != nil {
			h.failed(w, r, err)
			return
		}
		reply(w, map[string]any{"state": "in", "lists": lists})
	}
}

func (h *Handler) setup(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password string }
	err := readJSON(w, r, &in)
	if err == nil {
		err = checkNewPassword(in.Password)
	}
	var o *owner
	if err == nil {
		o, err = h.owner.create(in.Password)
	}
	if errors.Is(err, errOwnerExists) {
		fail(w, http.StatusConflict, words.T("login.exists"))
		return
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	slog.Info("the owner's password was created")
	h.setLogin(w, r, o)
	reply(w, nil)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password string }
	if err := readJSON(w, r, &in); err != nil {
		h.failed(w, r, err)
		return
	}
	if o, ok := h.checkPassword(w, r, in.Password); ok {
		h.setLogin(w, r, o)
		reply(w, nil)
	}
}

// checkPassword compares the owner's password and answers the request when it is wrong.
func (h *Handler) checkPassword(w http.ResponseWriter, r *http.Request, password string) (*owner, bool) {
	who := auth.Visitor(r, h.cfg.Proxies)
	network := auth.Network(who)
	giveBack := func() {
		h.logins.GiveBack(who)
		h.networks.GiveBack(network)
	}
	if !h.logins.Take(who) {
		fail(w, http.StatusTooManyRequests, words.T("login.locked"))
		return nil, false
	}
	if network != who && !h.networks.Take(network) {
		h.logins.GiveBack(who)
		fail(w, http.StatusTooManyRequests, words.T("login.locked"))
		return nil, false
	}
	o, err := h.owner.get()
	if err != nil || o == nil {
		giveBack()
		h.failed(w, r, errors.Join(err, store.ErrNotFound))
		return nil, false
	}
	right := false
	if len(password) <= 4*maxPassword {
		if right, err = auth.Verify(password, o.PasswordHash); err != nil {
			h.failed(w, r, err)
			return nil, false
		}
	}
	if !right {
		h.failed(w, r, problem("login.wrong"))
		return nil, false
	}
	giveBack()
	return o, true
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.owner.logout(); err != nil {
		h.failed(w, r, err)
		return
	}
	reply(w, nil)
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Current, Password string }
	err := readJSON(w, r, &in)
	if err == nil {
		err = checkNewPassword(in.Password)
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	old, ok := h.checkPassword(w, r, in.Current)
	if !ok {
		return
	}
	o, err := h.owner.change(old, in.Password)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	h.setLogin(w, r, o)
	reply(w, nil)
}
