package admin

import (
	"io/fs"
	"log/slog"
	"net/http"
	"sync"
	"syscall"
	"time"
	"unicode"

	"static-share/internal/opens"
	"static-share/internal/store"
	"static-share/internal/web"
)

// siteJSON is a site as the browser app needs it.
type siteJSON struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Link    string    `json:"link"`  // the one to share
	Token   string    `json:"token"` // the last part of the permanent link
	Alias   string    `json:"alias"`
	Live    bool      `json:"live"`
	Gate    *gateJSON `json:"gate"`
	Letter  string    `json:"letter"`
	Tone    int       `json:"tone"`
	Icon    iconJSON  `json:"icon"`
	Size    int64     `json:"size"`
	Count   int       `json:"count"` // files
	Updated time.Time `json:"updated"`
	Version string    `json:"version"` // changes with the files
	Preview string    `json:"preview"` // where the owner sees it without its gate
	Opens   []int     `json:"opens"`   // by day, up to today; days before the first open are left out
	Last    string    `json:"last"`    // when it was opened last
	// Made from a template, so its answers can be changed but not its files.
	Template bool `json:"template"`
}

type gateJSON struct {
	Kind     string `json:"kind"` // "password" or "question"
	Question string `json:"question,omitempty"`
	Exact    bool   `json:"exact,omitempty"` // capitals count in the answer to the question
	From     string `json:"from,omitempty"`
}

func (h *Handler) siteJSON(c *store.Site) siteJSON {
	v := siteJSON{
		ID: c.ID, Name: c.Name, Link: h.link(c), Token: c.Token, Alias: c.Alias, Live: c.Enabled,
		Icon: h.iconJSON(c.ID), Updated: c.UpdatedAt, Version: c.Version, Preview: h.previewURL(c.ID, false), Template: h.made.has(c),
	}
	if c.Gate != nil {
		v.Gate = &gateJSON{Kind: "password", From: c.Gate.From}
		if c.Gate.Prompt != store.PasswordPrompt {
			v.Gate.Kind, v.Gate.Question, v.Gate.Exact = "question", c.Gate.Prompt, c.Gate.Exact
		}
	}
	v.Letter, v.Tone = tile(c.Name, c.ID)
	v.Size, v.Count = h.sizes.of(h.sites, c)
	v.Opens, v.Last = h.opensOf(c.ID, time.Now())
	return v
}

// link is the address to share, or nothing before the share address is set.
func (h *Handler) link(c *store.Site) string {
	u := h.shareURL()
	if u == nil {
		return ""
	}
	if c.Alias != "" {
		return u.String() + "/s/" + c.Alias
	}
	return u.String() + "/s/" + c.Token + "/"
}

func (h *Handler) state(w http.ResponseWriter, r *http.Request) {
	lists, err := h.lists()
	if err != nil {
		h.failed(w, r, err)
		return
	}
	reply(w, lists)
}

// lists is all that the lists show.
func (h *Handler) lists() (any, error) {
	sites, err := h.sites.List()
	if err != nil {
		return nil, err
	}
	settings, err := h.sites.Settings()
	if err != nil {
		return nil, err
	}
	type waiting struct {
		ID       string `json:"id"`
		SiteID   string `json:"siteId,omitempty"`
		Name     string `json:"name"`
		Letter   string `json:"letter"`
		Tone     int    `json:"tone"`
		Problems int    `json:"problems"`
	}
	out := struct {
		ShareURL    string     `json:"shareUrl"`
		TimeZone    string     `json:"timeZone"`
		Today       string     `json:"today"` // the last day of the opens
		MaxUploadMB int64      `json:"maxUploadMB"`
		Version     string     `json:"version"` // of the app
		Free        int64      `json:"free"`    // bytes on the disk
		Sites       []siteJSON `json:"sites"`
		Waiting     []waiting  `json:"waiting"`
		Groups      []group    `json:"groups"`
	}{
		ShareURL: settings.ShareURL, TimeZone: settings.TimeZone, Today: time.Now().In(opens.Zone(settings.TimeZone)).Format(time.DateOnly), MaxUploadMB: h.cfg.MaxUpload >> 20, Version: h.cfg.Version,
		Free: h.uploads.free(), Sites: make([]siteJSON, len(sites)), Waiting: []waiting{},
	}
	for i, c := range sites {
		out.Sites[i] = h.siteJSON(c)
	}
	if out.Groups, err = h.groups.list(); err != nil { // without groups the list still works
		slog.Error("could not read the groups", "error", web.Cause(err))
		out.Groups = []group{}
	}
	for _, up := range h.uploads.waiting() {
		letter, tone := tile(up.Name, up.owner())
		out.Waiting = append(out.Waiting, waiting{up.ID, up.SiteID, up.Name, letter, tone, len(up.Report.Problems) + up.Report.More})
	}
	return out, nil
}

// listFiles sends the names and sizes of a site's files.
func (h *Handler) listFiles(w http.ResponseWriter, r *http.Request) {
	site, err := h.sites.Get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	files, err := h.sites.Files(site)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	defer files.Close()
	list, err := listOf(files.FS())
	if err != nil {
		h.failed(w, r, err)
		return
	}
	reply(w, map[string]any{"files": list})
}

func eachFile(files fs.FS, do func(name string, size int64)) error {
	return fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err == nil {
			do(name, info.Size())
		}
		return err
	})
}

// sizes remembers how large each site is. The files of a version never change.
type sizes struct {
	mu    sync.Mutex
	known map[string]siteSize // by site
}

type siteSize struct {
	version string
	bytes   int64
	files   int
}

func (s *sizes) of(sites *store.Store, c *store.Site) (int64, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if got := s.known[c.ID]; got.version == c.Version {
		return got.bytes, got.files
	}
	got := siteSize{version: c.Version}
	files, err := sites.Files(c)
	if err == nil {
		err = eachFile(files.FS(), func(_ string, size int64) { got.bytes += size; got.files++ })
		files.Close()
	}
	if err != nil {
		slog.Error("could not measure a site", "site", c.ID, "error", web.Cause(err))
		return 0, 0
	}
	if s.known == nil {
		s.known = map[string]siteSize{}
	}
	s.known[c.ID] = got
	return got.bytes, got.files
}

// free is the room on the disk in bytes.
func (u *uploads) free() int64 {
	var s syscall.Statfs_t
	if err := syscall.Statfs(u.root.Name(), &s); err != nil {
		return -1
	}
	return int64(uint64(s.Bavail) * uint64(s.Bsize))
}

// tones is how many tile colours there are in the stylesheet.
const tones = 6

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
