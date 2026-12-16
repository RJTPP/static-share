package admin

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"time"

	"static-share/internal/opens"
	"static-share/internal/web"
)

// openOpens makes the folder that the client writes to. It gets a root of its own, so that nothing
// in it can point to the rest of the data.
func openOpens(root *os.Root) (*os.Root, error) {
	if err := root.Mkdir(opens.Dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	return root.OpenRoot(opens.Dir)
}

func (h *Handler) tidyOpens() {
	sites, err := h.sites.List()
	if err == nil {
		ids := make([]string, len(sites))
		for i, c := range sites {
			ids[i] = c.ID
		}
		err = opens.Tidy(h.opens, ids)
	}
	if err != nil {
		slog.Error("could not tidy up the opens", "error", web.Cause(err))
	}
}

// opensOf returns the opens of a site by day, and when it was opened last.
func (h *Handler) opensOf(id string, now time.Time) ([]int, string) {
	c, err := opens.Read(h.opens, id, now)
	if err != nil {
		slog.Error("could not read how often a site was opened", "site", id, "error", web.Cause(err))
	}
	h.mu.Lock()
	zone := opens.Zone(h.settings.TimeZone)
	h.mu.Unlock()
	last := ""
	if !c.Last.IsZero() {
		last = c.Last.Format(time.RFC3339)
	}
	return c.Series(opens.Shown, now, zone), last
}
