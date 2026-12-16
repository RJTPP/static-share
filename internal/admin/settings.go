package admin

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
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
	h.setShare(s.Share())
	return nil
}

func (h *Handler) shareURL() *url.URL {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.share
}

func (h *Handler) setShare(u *url.URL) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.share = u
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
	case strings.EqualFold(u.Hostname(), h.cfg.AdminURL.Hostname()):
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
	h.setShare(s.Share())
	h.state(w, r)
}
