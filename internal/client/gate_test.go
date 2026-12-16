package client

import (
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
	hash, err := auth.Hash(auth.CleanAnswer(answer))
	if err != nil {
		t.Fatal(err)
	}
	return &store.Gate{Prompt: prompt, AnswerHash: hash}
}

func (s *site) answer(card *store.Card, text, from string) *httptest.ResponseRecorder {
	s.t.Helper()
	r := httptest.NewRequest("POST", "https://share.example.com/unlock/"+card.Token,
		strings.NewReader(url.Values{"answer": {text}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.RemoteAddr = from + ":1234"
	w := httptest.NewRecorder()
	s.h.ServeHTTP(w, r)
	return w
}

// open asks for a file with the cookie from an earlier answer.
func (s *site) open(path string, from *httptest.ResponseRecorder, header ...string) int {
	s.t.Helper()
	for _, c := range from.Result().Cookies() {
		header = append(header, "Cookie", c.Name+"="+c.Value)
	}
	return s.do("GET", path, header...).Code
}

func TestGate(t *testing.T) {
	s := newSite(t)
	card := s.card(example)
	if err := s.store.SetGate(card.ID, gateOf(t, "Where did we <meet>?", "Central Park")); err != nil {
		t.Fatal(err)
	}
	base := "/s/" + card.Token

	page := s.do("GET", base+"/")
	body := page.Body.String()
	if page.Code != 403 || !strings.Contains(body, "Where did we &lt;meet&gt;?") {
		t.Fatalf("got %d %s", page.Code, body)
	}
	if strings.Contains(body, "Private name") || strings.Contains(body, "home") {
		t.Error("the gate page shows the card's name or content")
	}
	if page.Header().Get("Cache-Control") != "no-store" {
		t.Error("the gate page may be stored")
	}
	for name := range example {
		target := (&url.URL{Path: base + "/" + name}).EscapedPath()
		if w := s.do("GET", target, "If-None-Match", `"`+card.Version+`"`, "Range", "bytes=0-1"); w.Code != 403 {
			t.Errorf("%s: status = %d", name, w.Code)
		}
	}

	wrong := s.answer(card, "Hyde Park", "192.0.2.1")
	if wrong.Code != 403 || !strings.Contains(wrong.Body.String(), "not it") || len(wrong.Result().Cookies()) != 0 {
		t.Errorf("wrong answer: %d %s", wrong.Code, wrong.Body)
	}
	right := s.answer(card, " central  PARK ", "192.0.2.1")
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

	// The cookie must not open another card, and a change must end it.
	other := s.card(example)
	if err := s.store.SetGate(other.ID, gateOf(t, "Where did we <meet>?", "Central Park")); err != nil {
		t.Fatal(err)
	}
	if code := s.open("/s/"+other.Token+"/", right); code != 403 {
		t.Errorf("another card: %d", code)
	}
	if _, err := s.store.Replace(card.ID, s.stage(example), ""); err != nil {
		t.Fatal(err)
	}
	if code := s.open(base+"/", right); code != 200 {
		t.Errorf("after new files: %d", code)
	}
	moved, err := s.store.NewLink(card.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if code := s.open("/s/"+moved.Token+"/", right); code != 403 {
		t.Errorf("after a new link: %d", code)
	}
	again := s.answer(moved, "Central Park", "192.0.2.1")
	if err := s.store.SetGate(card.ID, gateOf(t, "Where did we <meet>?", "Central Park")); err != nil {
		t.Fatal(err)
	}
	if code := s.open("/s/"+moved.Token+"/", again); code != 403 {
		t.Errorf("after a changed gate: %d", code)
	}
	if err := s.store.SetEnabled(card.ID, false); err != nil {
		t.Fatal(err)
	}
	if w := s.answer(moved, "Central Park", "192.0.2.1"); w.Code != 404 {
		t.Errorf("card that is off: %d", w.Code)
	}
}

func TestGuessLimits(t *testing.T) {
	s := newSite(t)
	card := s.card(example)
	if err := s.store.SetGate(card.ID, gateOf(t, store.PasswordPrompt, "secret")); err != nil {
		t.Fatal(err)
	}
	for range 12 { // right answers do not count
		if w := s.answer(card, "secret", "192.0.2.1"); w.Code != 303 {
			t.Fatalf("right answer: %d", w.Code)
		}
	}
	for range 10 {
		if w := s.answer(card, "wrong", "192.0.2.1"); w.Code != 403 {
			t.Fatalf("wrong answer: %d", w.Code)
		}
	}
	if w := s.answer(card, "secret", "192.0.2.1"); w.Code != 429 {
		t.Errorf("after 10 wrong answers: %d", w.Code)
	}
	if w := s.answer(card, "secret", "198.51.100.1"); w.Code != 303 {
		t.Errorf("another visitor: %d", w.Code)
	}
	for s.h.perCard.Take(card.ID) { // as if many visitors had guessed
	}
	if w := s.answer(card, "secret", "198.51.100.1"); w.Code != 429 {
		t.Errorf("after too many wrong answers on the card: %d", w.Code)
	}
}

func TestUnlockAddress(t *testing.T) {
	s := newSite(t)
	card := s.card(example)
	if w := s.do("GET", "/unlock/"+card.Token); w.Code != 303 {
		t.Errorf("GET: %d", w.Code)
	}
	if w := s.answer(card, "x", "192.0.2.1"); w.Code != 303 || len(w.Result().Cookies()) != 0 {
		t.Errorf("card without a gate: %d", w.Code)
	}
	if w := s.do("POST", "/unlock/abcdefghijkm"); w.Code != 404 {
		t.Errorf("unknown card: %d", w.Code)
	}
}
