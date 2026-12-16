package client

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"static-share/internal/store"
)

func TestPreview(t *testing.T) {
	s := newFixture(t)
	site := s.site(map[string]string{"index.html": "home", "pics/index.html": "pics", "style.css": "css"})
	settings, err := s.store.Settings()
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSuffix(settings.PreviewPath(site.ID, time.Now()), "/")
	if err := s.store.SetGate(site.ID, gateOf(t, "Where?", "here")); err != nil {
		t.Fatal(err)
	}
	if err := s.store.SetEnabled(site.ID, false); err != nil {
		t.Fatal(err)
	}
	// The gate and "off" are for visitors.
	for path, want := range map[string]string{"/": "home", "/style.css": "css", "/pics/": "pics"} {
		if w := s.do("GET", base+path); w.Code != 200 || w.Body.String() != want {
			t.Errorf("%s: %d %q", path, w.Code, w.Body)
		}
	}
	if w := s.do("GET", "/s/"+site.Token+"/"); w.Code != http.StatusNotFound {
		t.Errorf("a visitor gets %d", w.Code)
	}
	// Links work as on the real address.
	if w := s.do("GET", base+"/pics"); w.Header().Get("Location") != base+"/pics/" {
		t.Errorf("folder: %q", w.Header().Get("Location"))
	}
	if w := s.do("GET", "/style.css?v=1", "Referer", "https://share.example.com"+base+"/"); w.Header().Get("Location") != base+"/style.css?v=1" {
		t.Errorf("root link: %q", w.Header().Get("Location"))
	}
	for what, path := range map[string]string{
		"no slash": base, "another signature": base + "x/", "nothing": "/p/", "a file that is missing": base + "/gone.txt",
		"a way out": base + "/..%2F..%2Fsite.json",
	} {
		if w := s.do("GET", path); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", what, w.Code)
		}
	}
	if w := s.do("POST", base+"/"); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", w.Code)
	}
	if w := s.do("GET", base+"/style.css", "Service-Worker", "script"); w.Code != http.StatusNotFound {
		t.Errorf("service worker: %d", w.Code)
	}
}

func TestDraftPreview(t *testing.T) {
	s := newFixture(t)
	id := store.NewID()
	root := s.store.Root()
	if err := root.MkdirAll("shares/drafts/"+id+"/files", 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(text string) {
		t.Helper()
		if err := root.WriteFile("shares/drafts/"+id+"/files/index.html", []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	settings, err := s.store.Settings()
	if err != nil {
		t.Fatal(err)
	}
	write("one")
	w := s.do("GET", settings.DraftPath(id, time.Now()))
	if !strings.HasPrefix(w.Body.String(), "one<script>") || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("ETag") != "" {
		t.Errorf("draft: %q, %v", w.Body, w.Header())
	}
	write("two")
	if w := s.do("GET", settings.DraftPath(id, time.Now())); !strings.HasPrefix(w.Body.String(), "two<script>") {
		t.Errorf("after a change: %q", w.Body)
	}
	if w := s.do("GET", settings.DraftPath(store.NewID(), time.Now())); w.Code != http.StatusNotFound {
		t.Errorf("a draft that is gone: %d", w.Code)
	}
}

// TestShareAddressChanges checks that the client follows the setting without a restart.
func TestShareAddressChanges(t *testing.T) {
	s := newFixture(t)
	site := s.site(map[string]string{"index.html": "home"})
	if _, err := s.store.ChangeSettings(func(c *store.Settings) { c.ShareURL = "https://new.example.com" }); err != nil {
		t.Fatal(err)
	}
	link := "/s/" + site.Token + "/"
	if w := s.do("GET", "/style.css", "Referer", "https://new.example.com"+link); w.Header().Get("Location") != link+"style.css" {
		t.Errorf("Location = %q", w.Header().Get("Location"))
	}
	if w := s.do("GET", "/style.css", "Referer", "https://share.example.com"+link); w.Header().Get("Location") != "" {
		t.Error("the old address still counts")
	}
}
