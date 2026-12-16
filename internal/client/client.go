// Package client serves cards to visitors. It only reads the cards.
package client

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"static-share/internal/auth"
	"static-share/internal/config"
	"static-share/internal/store"
	"static-share/internal/web"
)

// Handler answers requests from visitors.
type Handler struct {
	cfg        *config.Config
	cards      *store.Reader
	perVisitor *auth.Limiter // wrong answers by one visitor on one card
	perCard    *auth.Limiter // wrong answers on one card
}

// New makes the visitor side of the app.
func New(cfg *config.Config, cards *store.Reader) *Handler {
	return &Handler{
		cfg: cfg, cards: cards,
		perVisitor: auth.NewLimiter(10, 15*time.Minute), perCard: auth.NewLimiter(100, time.Hour),
	}
}

// ServeHTTP does its own routing, because http.ServeMux redirects unusual paths and those belong
// to the cards.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/healthz":
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte("ok\n"))
	case strings.HasPrefix(r.URL.Path, "/s/"):
		h.card(w, r)
	case strings.HasPrefix(r.URL.Path, "/unlock/"):
		h.unlock(w, r)
	default:
		h.rootLink(w, r)
	}
}

// card handles /s/<token>/..., and /s/<alias> which forwards there.
func (h *Handler) card(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed.", http.StatusMethodNotAllowed)
		return
	}
	name, file, slash := strings.Cut(strings.TrimPrefix(r.URL.Path, "/s/"), "/")

	card, err := h.cards.ByToken(name)
	forward := !slash // without the slash, relative links in the card would miss its folder
	if errors.Is(err, store.ErrNotFound) {
		card, err = h.cards.ByAlias(strings.ToLower(name))
		forward = true
	}
	if err != nil || !card.Enabled {
		h.unavailable(w, err)
		return
	}
	if forward {
		_, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.EscapedPath(), "/s/"), "/")
		redirect(w, r, card.Token, rest)
		return
	}
	if !h.unlocked(r, card) {
		h.gate(w, card, http.StatusForbidden, "")
		return
	}
	// A card must not keep running from a visitor's browser after it is replaced or turned off.
	if r.Header.Get("Service-Worker") == "script" {
		h.missing(w)
		return
	}
	h.serveFile(w, r, card, file)
}

// rootLink handles links such as /style.css, which miss the card's folder. The page that asked
// is in the Referer header, and its path names the card.
func (h *Handler) rootLink(w http.ResponseWriter, r *http.Request) {
	from, err := url.Parse(r.Referer())
	if err == nil && (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
		from.Scheme == h.cfg.ShareURL.Scheme && strings.EqualFold(from.Host, h.cfg.ShareURL.Host) {
		path, inCard := strings.CutPrefix(from.Path, "/s/")
		if token, _, _ := strings.Cut(path, "/"); inCard && store.ValidToken(token) {
			redirect(w, r, token, strings.TrimPrefix(r.URL.EscapedPath(), "/"))
			return
		}
	}
	h.unavailable(w, nil)
}

// redirect sends the visitor to a path inside a card. It must not be stored: an alias can move,
// and two cards can both ask for /style.css.
func redirect(w http.ResponseWriter, r *http.Request, token, escapedPath string) {
	to := "/s/" + token + "/" + escapedPath
	if r.URL.RawQuery != "" {
		to += "?" + r.URL.RawQuery
	}
	web.PrivateHeaders(w.Header())
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", to)
	w.WriteHeader(http.StatusFound)
}

var unavailablePage = web.NewVisitorPage(`
{{define "title"}}This page isn’t available{{end}}
{{define "body"}}<h1>This page isn’t available</h1>
<p>The link may have changed. Ask the person who sent it for a new one.</p>{{end}}`)

// unavailable gives the same answer for an unknown link, an old one and a card that is off.
func (h *Handler) unavailable(w http.ResponseWriter, err error) {
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		slog.Error("could not read a card", "error", err)
	}
	unavailablePage.Write(w, http.StatusNotFound, nil)
}

// missing answers for a file that is not in the card.
func (h *Handler) missing(w http.ResponseWriter) {
	web.PrivateHeaders(w.Header())
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, "Not found.", http.StatusNotFound)
}
