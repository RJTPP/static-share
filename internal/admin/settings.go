package admin

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"static-share/internal/config"
	"static-share/internal/store"
)

// firstSettings makes the key for previews, and takes over the share address of an installation
// that still has it in its environment.
func (h *Handler) firstSettings() error {
	s, err := h.sites.ChangeSettings(func(s *store.Settings) {
		if s.ShareURL != "" || h.cfg.ShareURL == "" {
			return
		}
		u, err := h.readShareURL(h.cfg.ShareURL)
		if err != nil {
			slog.Warn("SHARE_URL was not used; set the share address in the app", "error", err)
			return
		}
		s.ShareURL = u.String()
	})
	if err != nil {
		return err
	}
	h.keepSettings(s)
	if u := h.shareURL(); u != nil && h.ownersHost(u) { // ADMIN_URL was changed later
		slog.Warn("the share address and ADMIN_URL have the same hostname, so a shared site could use the owner's login; change one of them")
	}
	return nil
}

// ownersHost reports whether the owner logs in at the same hostname.
func (h *Handler) ownersHost(u *url.URL) bool {
	return slices.ContainsFunc(h.cfg.AdminURLs, func(a *url.URL) bool { return strings.EqualFold(a.Hostname(), u.Hostname()) })
}

func (h *Handler) shareURL() *url.URL {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.settings.Share()
}

func (h *Handler) keepSettings(s *store.Settings) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.settings = *s
}

// previewURL is where the owner sees a site without its gate, or a draft of one. It is empty before
// the share address is set.
func (h *Handler) previewURL(id string, draft bool) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	u := h.settings.Share()
	if u == nil {
		return ""
	}
	if draft {
		return u.String() + h.settings.DraftPath(id, time.Now())
	}
	return u.String() + h.settings.PreviewPath(id, time.Now())
}

// readShareURL checks an address for the sites.
func (h *Handler) readShareURL(value string) (*url.URL, error) {
	value = strings.TrimSpace(value)
	if value != "" && !strings.Contains(value, "://") {
		value = "https://" + value
	}
	u, err := config.Origin(value)
	switch {
	case errors.Is(err, config.ErrHasPath):
		return nil, problem("address.path")
	case err != nil || !strings.Contains(u.Host, ".") && u.Hostname() != "localhost" && !strings.Contains(u.Host, "["):
		return nil, problem("address.bad")
	// Ports do not count: browsers share cookies between ports of one hostname.
	case h.ownersHost(u):
		return nil, problem("address.same")
	}
	return u, nil
}

func (h *Handler) changeSettings(w http.ResponseWriter, r *http.Request) {
	var in struct{ ShareURL, TimeZone *string }
	err := readJSON(w, r, &in)
	var share *url.URL
	if err == nil && in.ShareURL != nil {
		share, err = h.readShareURL(*in.ShareURL)
	}
	if err == nil && in.TimeZone != nil {
		if _, bad := time.LoadLocation(*in.TimeZone); bad != nil || *in.TimeZone == "Local" {
			err = problem("error.unclear")
		}
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	s, err := h.sites.ChangeSettings(func(s *store.Settings) {
		if share != nil {
			s.ShareURL = share.String()
		}
		if in.TimeZone != nil {
			s.TimeZone = *in.TimeZone
		}
	})
	if err != nil {
		h.failed(w, r, err)
		return
	}
	h.keepSettings(s)
	h.state(w, r)
}
