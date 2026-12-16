// Package opens keeps how often each site was opened: a number for each day, and when it was opened
// last. The client writes these files and the admin reads them. There is nothing in them about who
// opened a site.
package opens

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"static-share/internal/store"
	"static-share/internal/web"
)

const (
	// Dir is the folder in the data folder.
	Dir = "opens"
	// Shown is how many days the owner's pages need: three months, and the three before to compare.
	Shown = 182

	kept     = 190 // days
	maxFile  = 64 << 10
	maxCount = 1_000_000_000
)

// Counts belong to one site.
type Counts struct {
	Last time.Time      `json:"last"`
	Days map[string]int `json:"days"` // by date, such as 2026-12-16
}

// errDamaged means that a file holds something else than counts. Trying again would not help.
var errDamaged = errors.New("opens: not a file of counts")

var siteID = regexp.MustCompile(`^[0-9a-f]{16}$`)

// Zone returns the owner's time zone, or UTC when it is not known.
func Zone(name string) *time.Location {
	zone, err := time.LoadLocation(name)
	if err != nil || name == "Local" {
		return time.UTC
	}
	return zone
}

// Read returns the counts of a site. The client talks to strangers, so nothing in its files is taken
// for granted: one that does not fit is an error, and a day that cannot be is left out.
func Read(root *os.Root, id string, now time.Time) (Counts, error) {
	c := Counts{Days: map[string]int{}}
	if !siteID.MatchString(id) {
		return c, fmt.Errorf("opens: %q is not a site", id)
	}
	// Without O_NONBLOCK, opening something that is not a file could wait forever.
	f, err := root.OpenFile(id+".json", os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return c, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxFile {
		return c, errDamaged
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFile))
	if err != nil {
		return c, err
	}
	var got Counts
	if err := json.Unmarshal(b, &got); err != nil {
		return c, errDamaged
	}
	// A day more on both sides, because the time zone can have changed.
	first, last := now.AddDate(0, 0, -kept-1), now.AddDate(0, 0, 1)
	for day, n := range got.Days {
		date, err := time.Parse(time.DateOnly, day)
		if err == nil && n > 0 && n <= maxCount && date.After(first) && date.Before(last) {
			c.Days[day] = n
		}
	}
	if len(c.Days) > 0 && got.Last.After(first) && got.Last.Before(last) {
		c.Last = got.Last.UTC()
	}
	return c, nil
}

// Series returns the last n days, the newest at the end. Days before the first open are left out.
func (c Counts) Series(n int, now time.Time, zone *time.Location) []int {
	today := now.In(zone)
	date := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	out := []int{}
	for i := n - 1; i >= 0; i-- {
		count := c.Days[date.AddDate(0, 0, -i).Format(time.DateOnly)]
		if count > 0 || len(out) > 0 {
			out = append(out, count)
		}
	}
	return out
}

// Recorder counts in memory and saves now and then. A nil Recorder counts nothing.
type Recorder struct {
	root  *os.Root
	mu    sync.Mutex
	sites map[string]*record
	files sync.Mutex // one save at a time
}

type record struct {
	Counts
	changed bool
	unread  bool // the counts from before could not be read yet
}

// NewRecorder writes to the folder, which the admin makes.
func NewRecorder(dir string) (*Recorder, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	probe := ".probe"
	if err := errors.Join(root.WriteFile(probe, nil, 0o600), root.Remove(probe)); err != nil {
		root.Close()
		return nil, err
	}
	return &Recorder{root: root, sites: map[string]*record{}}, nil
}

// Add counts one open.
func (r *Recorder) Add(id string, now time.Time, zone *time.Location) {
	if r == nil || !siteID.MatchString(id) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	one := r.sites[id]
	if one == nil {
		one = &record{Counts: Counts{Days: map[string]int{}}, unread: true}
		r.sites[id] = one
	}
	r.load(id, one, now)
	day := now.In(zone).Format(time.DateOnly)
	if one.Days[day] == 0 { // a new day: the oldest can go
		old := now.AddDate(0, 0, -kept).Format(time.DateOnly)
		maps.DeleteFunc(one.Days, func(d string, _ int) bool { return d < old })
	}
	one.Days[day] = min(one.Days[day]+1, maxCount)
	one.Last, one.changed = now.UTC().Truncate(time.Second), true
}

// load adds the counts from before. Until that works, nothing is written over them.
func (r *Recorder) load(id string, one *record, now time.Time) {
	if !one.unread {
		return
	}
	c, err := Read(r.root, id, now)
	if err != nil && !errors.Is(err, errDamaged) {
		slog.Error("could not read the opens of a site; trying again later", "site", id, "error", web.Cause(err))
		return
	}
	if err != nil {
		slog.Error("the opens of a site start again, because its file is damaged", "site", id)
	}
	one.unread = false
	for day, n := range c.Days {
		one.Days[day] = min(one.Days[day]+n, maxCount)
	}
	if c.Last.After(one.Last) {
		one.Last = c.Last
	}
}

// Save writes what is new. What cannot be written is tried again the next time.
func (r *Recorder) Save() {
	if r == nil {
		return
	}
	r.files.Lock()
	defer r.files.Unlock()
	r.mu.Lock()
	texts := map[string][]byte{}
	for id, one := range r.sites {
		if one.changed && one.unread {
			r.load(id, one, time.Now())
		}
		if one.changed && !one.unread {
			if b, err := json.Marshal(one.Counts); err == nil {
				texts[id] = b
			}
			one.changed = false
		}
	}
	r.mu.Unlock()
	for id, text := range texts {
		if err := store.WriteFile(r.root, id+".json", text); err != nil {
			slog.Error("could not save how often a site was opened", "site", id, "error", web.Cause(err))
			r.mu.Lock()
			r.sites[id].changed = true
			r.mu.Unlock()
		}
	}
}

// Close saves for the last time.
func (r *Recorder) Close() {
	if r != nil {
		r.Save()
		r.root.Close()
	}
}

// Tidy removes the counts of sites that are gone.
func Tidy(root *os.Root, sites []string) error {
	entries, err := fs.ReadDir(root.FS(), ".")
	for _, e := range entries {
		id, isCounts := strings.CutSuffix(e.Name(), ".json")
		if isCounts && !slices.Contains(sites, id) {
			err = errors.Join(err, root.RemoveAll(e.Name()))
		}
	}
	return err
}
