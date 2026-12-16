package client

import (
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"static-share/internal/opens"
	"static-share/internal/store"
	"static-share/internal/web"
)

// countOpen adds one open of a site, on the day that it is where the owner lives.
func (h *Handler) countOpen(r *http.Request, id string) {
	if h.opens == nil || !byPerson(r) {
		return
	}
	settings, err := h.sites.Settings()
	if err != nil {
		slog.Error("could not read the settings", "error", web.Cause(err))
		settings = &store.Settings{}
	}
	h.opens.Add(id, time.Now(), opens.Zone(settings.TimeZone))
}

// fromOutside is true when a page of the site at base is opened in a tab by anything but the site
// itself: a link elsewhere, a typed address, a QR code.
func fromOutside(r *http.Request, base string) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if mode := r.Header.Get("Sec-Fetch-Mode"); mode != "" {
		if mode != "navigate" || r.Header.Get("Sec-Fetch-Dest") != "document" {
			return false
		}
	} else if !strings.Contains(r.Header.Get("Accept"), "text/html") { // browsers send no Sec-Fetch headers over http
		return false
	}
	from, err := url.Parse(r.Referer())
	if err != nil || r.Referer() == "" {
		// The page did not say which one it is, but the browser says that it is on this address.
		return r.Header.Get("Sec-Fetch-Site") != "same-origin"
	}
	if token := strings.TrimSuffix(strings.TrimPrefix(base, "/s/"), "/"); from.Path == "/unlock/"+token {
		return false // the right answer has been counted already
	}
	return !strings.HasPrefix(from.Path, base) // no other address has the site's token in its path
}

// byPerson is false for programs that say they are one, such as those that make the link previews of
// chat apps, and for pages that a browser only loads in advance.
func byPerson(r *http.Request) bool {
	if strings.Contains(r.Header.Get("Sec-Purpose")+r.Header.Get("Purpose"), "prefetch") {
		return false
	}
	agent := strings.ToLower(r.UserAgent())
	if !strings.HasPrefix(agent, "mozilla/") && !strings.HasPrefix(agent, "opera/") {
		return false
	}
	agent = strings.ReplaceAll(agent, "cubot", "") // a brand of phones
	for _, word := range []string{"bot", "crawl", "spider", "preview", "externalhit", "headless", "lighthouse"} {
		if strings.Contains(agent, word) {
			return false
		}
	}
	return true
}
