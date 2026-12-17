package client

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"static-share/internal/auth"
	"static-share/internal/store"
)

func gateOf(t *testing.T, prompt, answer string) *store.Gate {
	t.Helper()
	hash, err := auth.Hash(auth.CleanAnswer(answer, false))
	if err != nil {
		t.Fatal(err)
	}
	return &store.Gate{Prompt: prompt, AnswerHash: hash}
}

func (s *fixture) answer(site *store.Site, text, from string) *httptest.ResponseRecorder {
	s.t.Helper()
	r := httptest.NewRequest("POST", "https://share.example.com/unlock/"+site.Token,
		strings.NewReader(url.Values{"answer": {text}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.RemoteAddr = from + ":1234"
	w := httptest.NewRecorder()
	s.h.ServeHTTP(w, r)
	return w
}

// open asks for a file with the cookie from an earlier answer.
func (s *fixture) open(path string, from *httptest.ResponseRecorder, header ...string) int {
	s.t.Helper()
	for _, c := range from.Result().Cookies() {
		header = append(header, "Cookie", c.Name+"="+c.Value)
	}
	return s.do("GET", path, header...).Code
}

func TestGate(t *testing.T) {
	s := newFixture(t)
	site := s.site(example)
	if err := s.store.SetGate(site.ID, gateOf(t, "Where did we <meet>?", "Central Park")); err != nil {
		t.Fatal(err)
	}
	base := "/s/" + site.Token

	page := s.do("GET", base+"/")
	body := page.Body.String()
	if page.Code != 403 || !strings.Contains(body, "Where did we &lt;meet&gt;?") {
		t.Fatalf("got %d %s", page.Code, body)
	}
	if strings.Contains(body, "Private name") || strings.Contains(body, "home") {
		t.Error("the gate page shows the site's name or content")
	}
	if page.Header().Get("Cache-Control") != "no-store" {
		t.Error("the gate page may be stored")
	}
	for name := range example {
		target := (&url.URL{Path: base + "/" + name}).EscapedPath()
		if w := s.do("GET", target, "If-None-Match", `"`+site.Version+`"`, "Range", "bytes=0-1"); w.Code != 403 {
			t.Errorf("%s: status = %d", name, w.Code)
		}
	}

	wrong := s.answer(site, "Hyde Park", "192.0.2.1")
	if wrong.Code != 403 || !strings.Contains(wrong.Body.String(), "not it") || len(wrong.Result().Cookies()) != 0 {
		t.Errorf("wrong answer: %d %s", wrong.Code, wrong.Body)
	}
	right := s.answer(site, " central  PARK ", "192.0.2.1")
	if right.Code != 303 || right.Header().Get("Location") != base+"/" {
		t.Fatalf("right answer: %d to %q", right.Code, right.Header().Get("Location"))
	}
	c := right.Result().Cookies()[0]
	if c.Path != base+"/" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie = %+v", c)
	}
	if code := s.open(base+"/style.css", right); code != 200 {
		t.Errorf("after the right answer: %d", code)
	}

	// The cookie must not open another site, and a change must end it.
	other := s.site(example)
	if err := s.store.SetGate(other.ID, gateOf(t, "Where did we <meet>?", "Central Park")); err != nil {
		t.Fatal(err)
	}
	if code := s.open("/s/"+other.Token+"/", right); code != 403 {
		t.Errorf("another site: %d", code)
	}
	if _, err := s.store.Replace(site.ID, s.stage(example), ""); err != nil {
		t.Fatal(err)
	}
	if code := s.open(base+"/", right); code != 200 {
		t.Errorf("after new files: %d", code)
	}
	moved, err := s.store.NewLink(site.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if code := s.open("/s/"+moved.Token+"/", right); code != 403 {
		t.Errorf("after a new link: %d", code)
	}
	again := s.answer(moved, "Central Park", "192.0.2.1")
	if err := s.store.SetGate(site.ID, gateOf(t, "Where did we <meet>?", "Central Park")); err != nil {
		t.Fatal(err)
	}
	if code := s.open("/s/"+moved.Token+"/", again); code != 403 {
		t.Errorf("after a changed gate: %d", code)
	}
	if err := s.store.SetEnabled(site.ID, false); err != nil {
		t.Fatal(err)
	}
	if w := s.answer(moved, "Central Park", "192.0.2.1"); w.Code != 404 {
		t.Errorf("site that is off: %d", w.Code)
	}
}

func TestGuessLimits(t *testing.T) {
	s := newFixture(t)
	site := s.site(example)
	if err := s.store.SetGate(site.ID, gateOf(t, store.PasswordPrompt, "secret")); err != nil {
		t.Fatal(err)
	}
	for range 12 { // right answers do not count
		if w := s.answer(site, "secret", "192.0.2.1"); w.Code != 303 {
			t.Fatalf("right answer: %d", w.Code)
		}
	}
	for range 10 {
		if w := s.answer(site, "wrong", "192.0.2.1"); w.Code != 403 {
			t.Fatalf("wrong answer: %d", w.Code)
		}
	}
	if w := s.answer(site, "secret", "192.0.2.1"); w.Code != 429 {
		t.Errorf("after 10 wrong answers: %d", w.Code)
	}
	if w := s.answer(site, "secret", "198.51.100.1"); w.Code != 303 {
		t.Errorf("another visitor: %d", w.Code)
	}
}

// TestNobodyLocksASite checks that many wrong answers, from many addresses, do not keep out a visitor
// who knows the answer.
func TestNobodyLocksASite(t *testing.T) {
	s := newFixture(t)
	site := s.site(example)
	set := func(answer string) {
		t.Helper()
		if err := s.store.SetGate(site.ID, gateOf(t, store.PasswordPrompt, answer)); err != nil {
			t.Fatal(err)
		}
		site, _ = s.store.Get(site.ID)
	}
	flood := func() {
		for i := range 100 {
			if _, ok := s.h.guesses.take(site, fmt.Sprint("198.18.0.", i)); !ok {
				t.Fatalf("address %d got no try", i)
			}
		}
	}
	code := func(answer, from string) int { return s.answer(site, answer, from).Code }

	set("secret")
	for range 99 {
		s.h.guesses.take(site, "198.18.1.1") // only its first 10 count
	}
	if a, b := code("wrong", "192.0.2.9"), code("wrong", "192.0.2.9"); a != 403 || b != 403 {
		t.Errorf("strict before there were 100 wrong answers: %d, %d", a, b)
	}
	before := s.answer(site, "secret", "203.0.113.1")
	flood()
	for range 3 { // a right answer does not use up the one try
		if got := code("secret", "192.0.2.1"); got != 303 {
			t.Errorf("right answer during a flood: %d", got)
		}
	}
	if a, b, c := code("wrong", "192.0.2.2"), code("secret", "192.0.2.2"), code("secret", "192.0.2.3"); a != 403 || b != 429 || c != 303 {
		t.Errorf("one wrong answer during a flood: %d, then %d; another address: %d", a, b, c)
	}

	// The owner lets everyone try again. Those who were in stay in.
	if err := s.store.NewRound(site.ID); err != nil {
		t.Fatal(err)
	}
	site, _ = s.store.Get(site.ID)
	if a, b := code("wrong", "192.0.2.2"), code("secret", "192.0.2.2"); a != 403 || b != 303 {
		t.Errorf("in a new round: %d, %d", a, b)
	}
	if got := s.open("/s/"+site.Token+"/", before); got != 200 {
		t.Errorf("who was in is out: %d", got)
	}

	// So does a new password.
	flood()
	code("wrong", "192.0.2.4")
	set("other")
	if a, b := code("wrong", "192.0.2.4"), code("other", "192.0.2.4"); a != 403 || b != 303 {
		t.Errorf("after a new password: %d, %d", a, b)
	}
}

// TestBrokenGate checks that a fault of the app does not cost a visitor a try.
func TestBrokenGate(t *testing.T) {
	s := newFixture(t)
	site := s.site(example)
	if err := s.store.SetGate(site.ID, &store.Gate{Prompt: "Where?", AnswerHash: "damaged"}); err != nil {
		t.Fatal(err)
	}
	for range 12 {
		if w := s.answer(site, "here", "192.0.2.1"); w.Code != 500 {
			t.Fatalf("got %d", w.Code)
		}
	}
}

// TestNetworksInAFlood checks that a large IPv6 network does not get a try for each of its addresses.
func TestNetworksInAFlood(t *testing.T) {
	g := newGuesses(3, 5)
	site := &store.Site{ID: "a"}
	for i := range 5 {
		if _, ok := g.take(site, fmt.Sprint("192.0.2.", i)); !ok {
			t.Fatal("stopped too early")
		}
	}
	for i := range 6 {
		if _, ok := g.take(site, fmt.Sprintf("2001:db8:1:%d::/64", i)); ok != (i < 3) {
			t.Errorf("address %d of the network: %v", i, ok)
		}
	}
	if _, ok := g.take(site, "2001:db8:2:1::/64"); !ok {
		t.Error("another network has to wait")
	}
	if _, ok := g.take(&store.Site{ID: "b"}, "192.0.2.1"); !ok {
		t.Error("another site is affected")
	}
}

func TestUnlockAddress(t *testing.T) {
	s := newFixture(t)
	site := s.site(example)
	if w := s.do("GET", "/unlock/"+site.Token); w.Code != 303 {
		t.Errorf("GET: %d", w.Code)
	}
	if w := s.answer(site, "x", "192.0.2.1"); w.Code != 303 || len(w.Result().Cookies()) != 0 {
		t.Errorf("site without a gate: %d", w.Code)
	}
	if w := s.do("POST", "/unlock/abcdefghijkm"); w.Code != 404 {
		t.Errorf("unknown site: %d", w.Code)
	}
}

// TestGatePageWords checks what a visitor is told before and after too many tries.
func TestGatePageWords(t *testing.T) {
	s := newFixture(t)
	site := s.site(map[string]string{"index.html": "secret home"})
	gate := gateOf(t, "Where <b>did</b> we meet?", "here")
	gate.From = "Mira <i>"
	if err := s.store.SetGate(site.ID, gate); err != nil {
		t.Fatal(err)
	}
	page := s.do("GET", "/s/"+site.Token+"/").Body.String()
	for _, want := range []string{"Mira &lt;i&gt; sent you a private page", "Where &lt;b&gt;did&lt;/b&gt; we meet?", "Your answer"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	for _, secret := range []string{"secret home", "Private name", "scrypt"} {
		if strings.Contains(page, secret) {
			t.Errorf("the page shows %q", secret)
		}
	}
	gate.From, gate.Prompt = "", store.PasswordPrompt
	if err := s.store.SetGate(site.ID, gate); err != nil {
		t.Fatal(err)
	}
	page = s.do("GET", "/s/"+site.Token+"/").Body.String()
	if strings.Contains(page, "sent you") || !strings.Contains(page, "This page is private") || !strings.Contains(page, `type="password"`) {
		t.Error("the page for a password is not right")
	}
	site, _ = s.store.Get(site.ID)
	for range 11 {
		page = s.answer(site, "wrong", "192.0.2.1").Body.String()
	}
	if !strings.Contains(page, "Too many tries") || strings.Contains(page, "<input") {
		t.Error("after too many tries there is still a field")
	}
}

// TestExactAnswer checks when capitals count. A gate from an older version has no mark for it.
func TestExactAnswer(t *testing.T) {
	s := newFixture(t)
	site := s.site(example)
	for _, exact := range []bool{false, true} {
		hash, err := auth.Hash(auth.CleanAnswer("Pine Cone", exact))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.store.SetGate(site.ID, &store.Gate{Prompt: store.PasswordPrompt, AnswerHash: hash, Exact: exact}); err != nil {
			t.Fatal(err)
		}
		wrong := 303
		if exact {
			wrong = 403
		}
		for answer, want := range map[string]int{"Pine Cone": 303, " Pine  Cone ": 303, "pine cone": wrong, "PINE CONE": wrong, "pine": 403} {
			if got := s.answer(site, answer, "192.0.2.1").Code; got != want {
				t.Errorf("exact %v, %q: %d, want %d", exact, answer, got, want)
			}
		}
	}
}
