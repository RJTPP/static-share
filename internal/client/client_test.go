package client

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"static-share/internal/config"
	"static-share/internal/store"
)

type site struct {
	t     *testing.T
	store *store.Store
	h     *Handler
}

func newSite(t *testing.T) *site {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	r, err := store.OpenReader(filepath.Join(dir, "shares"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(); r.Close() })
	share, _ := url.Parse("https://share.example.com")
	return &site{t, s, New(&config.Config{ShareURL: share}, r)}
}

func (s *site) stage(files map[string]string) string {
	s.t.Helper()
	for name, text := range files {
		full := filepath.Join(s.store.Root().Name(), "staged", name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			s.t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			s.t.Fatal(err)
		}
	}
	return "staged"
}

func (s *site) card(files map[string]string) *store.Card {
	s.t.Helper()
	c, err := s.store.Create("Private name", nil, s.stage(files))
	if err != nil {
		s.t.Fatal(err)
	}
	return c
}

func (s *site) do(method, target string, header ...string) *httptest.ResponseRecorder {
	s.t.Helper()
	r := httptest.NewRequest(method, "https://share.example.com"+target, nil)
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	s.h.ServeHTTP(w, r)
	return w
}

var example = map[string]string{
	"index.html":            "home",
	"about.html":            "about",
	"style.css":             "css",
	"pics/index.html":       "pics",
	"pics/café 1.jpg":       "photo",
	"こん.txt":                "non-latin",
	"percent%41.txt":        "percent",
	"notes.unknown":         "bytes",
	"media/song.mp3":        "0123456789",
	"media/deep/nested.txt": "nested",
}

func TestServeFiles(t *testing.T) {
	s := newSite(t)
	base := "/s/" + s.card(example).Token
	tests := []struct {
		path   string
		status int
		want   string // body, or the Location of a redirect
	}{
		{"/", 200, "home"},
		{"", 302, base + "/"},
		{"?a=1", 302, base + "/?a=1"},
		{"/index.html", 200, "home"},
		{"/about", 200, "about"},
		{"/about.html", 200, "about"},
		{"/pics", 302, base + "/pics/"},
		{"/pics/", 200, "pics"},
		{"/pics/cafe%CC%81%201.jpg", 200, "photo"}, // the accent as a separate character
		{"/pics/caf%C3%A9%201.jpg", 200, "photo"},
		{"/%E3%81%93%E3%82%93.txt", 200, "non-latin"},
		{"/percent%2541.txt", 200, "percent"},
		{"/percent%41.txt", 404, ""}, // decoded once only: this asks for percentA.txt
		{"/media/", 404, ""},
		{"/style.css/", 404, ""},
		{"/style.css/x", 404, ""},
		{"/missing.png", 404, ""},
		{"/../card.json", 404, ""},
		{"/%2e%2e/%2e%2e/card.json", 404, ""},
		{"/..%2f..%2fcard.json", 404, ""},
		{"/%252e%252e/card.json", 404, ""},
		{"/pics/../style.css", 404, ""},
		{"/pics//index.html", 404, ""},
		{"//style.css", 404, ""},
		{"/pics%5cindex.html", 404, ""},
		{"/style.css%00", 404, ""},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := s.do("GET", base+tt.path)
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d", w.Code, tt.status)
			}
			switch {
			case tt.status == 200 && w.Body.String() != tt.want:
				t.Errorf("body = %q, want %q", w.Body, tt.want)
			case tt.status == 302 && w.Header().Get("Location") != tt.want:
				t.Errorf("Location = %q, want %q", w.Header().Get("Location"), tt.want)
			}
		})
	}
}

func TestHeaders(t *testing.T) {
	s := newSite(t)
	card := s.card(example)
	base := "/s/" + card.Token
	want := func(w *httptest.ResponseRecorder, name, value string) {
		t.Helper()
		if got := w.Header().Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}

	w := s.do("GET", base+"/style.css")
	want(w, "Cache-Control", "private, no-cache")
	want(w, "Referrer-Policy", "same-origin")
	want(w, "X-Robots-Tag", "noindex, nofollow")
	want(w, "X-Content-Type-Options", "nosniff")
	want(w, "Content-Type", "text/css; charset=utf-8")
	want(s.do("GET", base+"/notes.unknown"), "Content-Type", "application/octet-stream")

	tag := w.Header().Get("ETag")
	if w := s.do("GET", base+"/style.css", "If-None-Match", tag); w.Code != 304 {
		t.Errorf("unchanged file: status = %d", w.Code)
	}
	if _, err := s.store.Replace(card.ID, s.stage(example)); err != nil {
		t.Fatal(err)
	}
	if w := s.do("GET", base+"/style.css", "If-None-Match", tag); w.Code != 200 {
		t.Errorf("replaced file: status = %d", w.Code)
	}

	for _, path := range []string{base, base + "/missing", "/s/nothing/"} {
		want(s.do("GET", path), "Cache-Control", "no-store")
	}
}

func TestRange(t *testing.T) {
	s := newSite(t)
	w := s.do("GET", "/s/"+s.card(example).Token+"/media/song.mp3", "Range", "bytes=2-5")
	if w.Code != 206 || w.Body.String() != "2345" || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Errorf("got %d %q %q", w.Code, w.Body, w.Header().Get("Content-Type"))
	}
}

func TestRootLinks(t *testing.T) {
	s := newSite(t)
	base := "/s/" + s.card(example).Token
	tests := []struct{ name, path, referer, want string }{
		{"page", "/style.css", "https://share.example.com" + base + "/", base + "/style.css"},
		{"nested page", "/a%20b.js?v=2", "https://share.example.com" + base + "/pics/", base + "/a%20b.js?v=2"},
		{"home", "/", "https://share.example.com" + base + "/about.html", base + "/"},
		{"looks like another site", "//evil.example/x", "https://share.example.com" + base + "/", base + "//evil.example/x"},
		{"no referer", "/style.css", "", ""},
		{"another site", "/style.css", "https://evil.example" + base + "/", ""},
		{"another scheme", "/style.css", "http://share.example.com" + base + "/", ""},
		{"not a card", "/style.css", "https://share.example.com/other/", ""},
		{"bad token", "/style.css", "https://share.example.com/s/../x/", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "https://share.example.com/", nil)
			r.URL, _ = url.ParseRequestURI(tt.path)
			r.Header.Set("Referer", tt.referer)
			w := httptest.NewRecorder()
			s.h.ServeHTTP(w, r)
			if got := w.Header().Get("Location"); got != tt.want {
				t.Errorf("Location = %q, want %q", got, tt.want)
			}
			if tt.want == "" && w.Code != 404 {
				t.Errorf("status = %d", w.Code)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Error("the answer may be stored")
			}
		})
	}
}

func TestAliasForwards(t *testing.T) {
	s := newSite(t)
	card := s.card(example)
	if err := s.store.SetAlias(card.ID, "my-card", false); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"/s/my-card": "/", "/s/my-card/": "/", "/s/My-Card": "/", "/s/my-card/about.html?x=1": "/about.html?x=1",
	} {
		w := s.do("GET", path)
		if got := w.Header().Get("Location"); w.Code != 302 || got != "/s/"+card.Token+want {
			t.Errorf("%s: %d to %q", path, w.Code, got)
		}
	}
}

// TestUnavailable checks that a visitor cannot tell why a link does not work.
func TestUnavailable(t *testing.T) {
	s := newSite(t)
	card := s.card(example)
	if err := s.store.SetAlias(card.ID, "my-card", false); err != nil {
		t.Fatal(err)
	}
	old := card.Token
	card, err := s.store.NewLink(card.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.SetEnabled(card.ID, false); err != nil {
		t.Fatal(err)
	}
	want := s.do("GET", "/s/abcdefghijkm/")
	if want.Code != 404 || !strings.Contains(want.Body.String(), "available") {
		t.Fatalf("got %d %s", want.Code, want.Body)
	}
	for name, path := range map[string]string{
		"old link": "/s/" + old + "/", "card that is off": "/s/" + card.Token + "/",
		"card that is off, no slash": "/s/" + card.Token, "file": "/s/" + card.Token + "/style.css",
		"alias of a card that is off": "/s/my-card", "unknown alias": "/s/nobody", "nothing": "/s/", "root": "/",
	} {
		got := s.do("GET", path)
		if got.Code != want.Code || got.Body.String() != want.Body.String() {
			t.Errorf("%s: the answer differs (%d)", name, got.Code)
		}
		for k := range want.Header() {
			if got.Header().Get(k) != want.Header().Get(k) {
				t.Errorf("%s: header %s differs", name, k)
			}
		}
	}
}

func TestRefused(t *testing.T) {
	s := newSite(t)
	base := "/s/" + s.card(map[string]string{"index.html": "x", "sw.js": "x"}).Token
	if w := s.do("POST", base+"/"); w.Code != 405 {
		t.Errorf("POST: %d", w.Code)
	}
	if w := s.do("GET", base+"/sw.js", "Service-Worker", "script"); w.Code != 404 {
		t.Errorf("service worker: %d", w.Code)
	}
	if w := s.do("GET", base+"/sw.js"); w.Code != 200 {
		t.Errorf("ordinary script: %d", w.Code)
	}
}

// TestSymlink checks that a link inside a card cannot lead out of it.
func TestSymlink(t *testing.T) {
	s := newSite(t)
	card := s.card(example)
	dir := filepath.Join(s.store.Root().Name(), "shares", "cards", card.ID, "files", card.Version)
	if err := os.Symlink("../../card.json", filepath.Join(dir, "out.txt")); err != nil {
		t.Fatal(err)
	}
	if w := s.do("GET", "/s/"+card.Token+"/out.txt"); w.Code != http.StatusNotFound {
		t.Errorf("status = %d", w.Code)
	}
	if _, err := fs.Stat(os.DirFS(dir), "out.txt"); err != nil {
		t.Fatalf("the link itself should work outside the app: %v", err)
	}
}
