// Package admin is the owner's side of the app: login, uploads and site settings.
package admin

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"static-share/internal/auth"
	"static-share/internal/config"
	"static-share/internal/store"
	"static-share/internal/web"
)

const (
	loginLife   = 30 * 24 * time.Hour
	cookieUse   = "owner"
	maxFormSize = 64 << 10
)

// Handler answers requests from the owner.
type Handler struct {
	cfg     *config.Config
	sites   *store.Store
	uploads *uploads
	owner   *ownerStore
	icons   *icons
	logins  *auth.Limiter
	mux     *http.ServeMux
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
		cfg: cfg, sites: sites, uploads: up, owner: &ownerStore{root: sites.Root()}, icons: pictures,
		logins: auth.NewLimiter(5, 15*time.Minute), mux: http.NewServeMux(),
	}
	if cfg.AdminURL.Scheme == "http" {
		slog.Warn("ADMIN_URL does not use https; use this only on a private network")
	}

	h.mux.HandleFunc("GET /setup", h.setupPage)
	h.mux.HandleFunc("POST /setup", h.setup)
	h.mux.HandleFunc("GET /login", h.loginPage)
	h.mux.HandleFunc("POST /login", h.login)
	h.mux.HandleFunc("POST /logout", h.logout)
	h.mux.HandleFunc("GET /settings", h.settingsPage)
	h.mux.HandleFunc("POST /settings/password", h.changePassword)

	h.mux.HandleFunc("GET /{$}", h.listPage)
	h.mux.HandleFunc("GET /sites/new", h.newPage)
	h.mux.HandleFunc("POST /sites", h.create)
	h.mux.HandleFunc("GET /sites/{id}", h.sitePage)
	for _, page := range []string{"files", "who", "alias", "name", "off", "new-link", "delete"} {
		h.mux.HandleFunc("GET /sites/{id}/"+page, h.siteSubPage(page))
	}
	h.mux.HandleFunc("GET /sites/{id}/icon", h.iconPage)
	h.mux.HandleFunc("POST /sites/{id}/icon", h.changeIcon)
	h.mux.HandleFunc("GET /sites/{id}/icons/{sum}", h.iconImage)
	h.mux.HandleFunc("GET /sites/{id}/qr", h.qrPage)
	h.mux.HandleFunc("POST /sites/{id}/files", h.replace)
	h.mux.HandleFunc("POST /sites/{id}/check", h.recheck)
	h.mux.HandleFunc("POST /sites/{id}/settings", h.changeSite)
	h.mux.HandleFunc("POST /sites/{id}/new-link", h.newLink)
	h.mux.HandleFunc("POST /sites/{id}/delete", h.deleteSite)

	h.mux.HandleFunc("GET /uploads/{id}", h.uploadPage)
	h.mux.HandleFunc("POST /uploads/{id}/fix", h.fixUpload)
	h.mux.HandleFunc("POST /uploads/{id}/publish", h.publishUpload)
	h.mux.HandleFunc("POST /uploads/{id}/cancel", h.cancelUpload)
	h.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { h.notFound(w) })
	return h, nil
}

// ClearUploads removes uploads that waited too long. Call it now and then.
func (h *Handler) ClearUploads() { h.uploads.clear(false) }

// ServeHTTP lets a request through only when it may be there.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	head := w.Header()
	head.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; "+
		"font-src 'self'; manifest-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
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
	}

	// The sites' hostname belongs to the same site, so the login cookie alone does not prove that
	// a change came from the admin's own pages.
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("Origin") != h.cfg.AdminURL.String() {
		h.problem(w, r, http.StatusForbidden, "This request did not come from the admin page. If it did, check that ADMIN_URL matches the address you use.")
		return
	}

	owner, err := h.owner.get()
	if err != nil {
		h.failed(w, r, err)
		return
	}
	setup, login := r.URL.Path == "/setup", r.URL.Path == "/login"
	switch {
	case owner == nil && !setup:
		h.done(w, r, "/setup")
	case owner == nil:
		h.mux.ServeHTTP(w, r)
	case h.loggedIn(r, owner) && (setup || login), setup:
		h.done(w, r, "/")
	case !h.loggedIn(r, owner) && !login:
		h.done(w, r, "/login")
	default:
		h.mux.ServeHTTP(w, r)
	}
}

func (h *Handler) secure() bool { return h.cfg.AdminURL.Scheme == "https" }

func (h *Handler) cookieName() string {
	if h.secure() {
		return "__Host-owner" // the prefix keeps other hostnames from setting it
	}
	return "owner"
}

func (h *Handler) loggedIn(r *http.Request, w *owner) bool {
	c, err := r.Cookie(h.cookieName())
	return err == nil && auth.Signed(w.SessionKey, cookieUse, c.Value, time.Now())
}

func (h *Handler) setLogin(w http.ResponseWriter, o *owner) {
	http.SetCookie(w, &http.Cookie{
		Name: h.cookieName(), Value: auth.Sign(o.SessionKey, cookieUse, time.Now().Add(loginLife)),
		Path: "/", MaxAge: int(loginLife.Seconds()), HttpOnly: true, Secure: h.secure(), SameSite: http.SameSiteStrictMode,
	})
}

func (h *Handler) setupPage(w http.ResponseWriter, r *http.Request) { h.render(w, 200, "setup", nil) }

func (h *Handler) setup(w http.ResponseWriter, r *http.Request) {
	password := h.form(w, r).Get("password")
	if err := checkNewPassword(password, r.PostForm.Get("again")); err != nil {
		h.render(w, http.StatusUnprocessableEntity, "setup", view{"Error": err.Error()})
		return
	}
	o, err := h.owner.create(password)
	if errors.Is(err, errOwnerExists) {
		h.done(w, r, "/login")
		return
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	slog.Info("the owner's password was created")
	h.setLogin(w, o)
	h.done(w, r, "/")
}

func (h *Handler) loginPage(w http.ResponseWriter, r *http.Request) { h.render(w, 200, "login", nil) }

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	password := h.form(w, r).Get("password")
	o, ok := h.checkPassword(w, r, "login", nil, password)
	if !ok {
		return
	}
	h.setLogin(w, o)
	h.done(w, r, "/")
}

// checkPassword compares the owner's password and shows the page again when it is wrong.
func (h *Handler) checkPassword(w http.ResponseWriter, r *http.Request, page string, v view, password string) (*owner, bool) {
	who := auth.Visitor(r, h.cfg.Proxies)
	if !h.logins.Take(who) {
		h.render(w, http.StatusTooManyRequests, page, v.with("Error", "Too many wrong passwords. Wait 15 minutes and try again."))
		return nil, false
	}
	o, err := h.owner.get()
	if err != nil || o == nil {
		h.failed(w, r, err)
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
		h.render(w, http.StatusUnprocessableEntity, page, v.with("Error", "That password is not right."))
		return nil, false
	}
	h.logins.GiveBack(who)
	return o, true
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.owner.logout(); err != nil {
		h.failed(w, r, err)
		return
	}
	h.done(w, r, "/login")
}

func (h *Handler) settingsPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, 200, "settings", h.notice(r))
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	form := h.form(w, r)
	old, ok := h.checkPassword(w, r, "settings", view{}, form.Get("current"))
	if !ok {
		return
	}
	if err := checkNewPassword(form.Get("password"), form.Get("again")); err != nil {
		h.render(w, http.StatusUnprocessableEntity, "settings", view{"Error": err.Error()})
		return
	}
	o, err := h.owner.change(old, form.Get("password"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	h.setLogin(w, o)
	h.done(w, r, "/settings?done=password")
}

// form reads an ordinary form. A broken or huge one counts as empty.
func (h *Handler) form(w http.ResponseWriter, r *http.Request) formValues {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormSize)
	if err := r.ParseForm(); err != nil {
		return formValues{}
	}
	return formValues(r.PostForm)
}

type formValues map[string][]string

func (f formValues) Get(name string) string {
	if v := f[name]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// wantsJSON is true for the upload script, which shows progress and errors on the same page.
func wantsJSON(r *http.Request) bool { return r.Header.Get("Accept") == "application/json" }

// done sends the owner to another page.
func (h *Handler) done(w http.ResponseWriter, r *http.Request, location string) {
	if wantsJSON(r) {
		writeJSON(w, http.StatusOK, map[string]string{"location": location})
		return
	}
	http.Redirect(w, r, location, http.StatusSeeOther)
}

// problem shows an error on a page of its own.
func (h *Handler) problem(w http.ResponseWriter, r *http.Request, status int, text string) {
	if wantsJSON(r) {
		writeJSON(w, status, map[string]string{"error": text})
		return
	}
	h.render(w, status, "problem", view{"Error": text})
}

// failed hides the details of an unexpected error from the page and logs them.
func (h *Handler) failed(w http.ResponseWriter, r *http.Request, err error) {
	var own userError
	switch {
	case errors.As(err, &own):
		h.problem(w, r, http.StatusUnprocessableEntity, own.Error())
	case errors.Is(err, store.ErrNotFound):
		h.notFound(w)
	default:
		slog.Error("request failed", "request", r.Pattern, "error", web.Cause(err))
		h.problem(w, r, http.StatusInternalServerError, "Something went wrong. Nothing was changed. Try again, and check the app's log if it keeps happening.")
	}
}

func (h *Handler) notFound(w http.ResponseWriter) {
	h.render(w, http.StatusNotFound, "problem", view{"Error": "This page does not exist. The site may have been deleted."})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
