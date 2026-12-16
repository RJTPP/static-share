package client

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"static-share/internal/auth"
	"static-share/internal/opens"
	"static-share/internal/store"
)

const person = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Safari/604.1"

func (s *fixture) counted(id string) int {
	s.t.Helper()
	s.opens.Save()
	root, err := s.store.Root().OpenRoot("opens")
	if err != nil {
		s.t.Fatal(err)
	}
	defer root.Close()
	c, err := opens.Read(root, id, time.Now())
	if err != nil {
		s.t.Fatal(err)
	}
	n := 0
	for _, day := range c.Series(opens.Shown, time.Now(), time.UTC) {
		n += day
	}
	return n
}

// visit opens an address as a browser does when somebody follows a link.
func (s *fixture) visit(target string, header ...string) int {
	s.t.Helper()
	return s.do("GET", target, append([]string{"User-Agent", person, "Accept", "text/html,*/*;q=0.8", "Sec-Fetch-Mode", "navigate",
		"Sec-Fetch-Dest", "document", "Sec-Fetch-Site", "none"}, header...)...).Code
}

func TestCountOpens(t *testing.T) {
	s := newFixture(t)
	c := s.site(map[string]string{"index.html": "home", "about.html": "about", "style.css": "css", "404.html": "gone"})
	other := s.site(map[string]string{"index.html": "other"})
	if err := s.store.SetAlias(c.ID, "party", ""); err != nil {
		t.Fatal(err)
	}
	base := "/s/" + c.Token + "/"
	own := "https://share.example.com" + base
	for _, one := range []struct {
		name   string
		target string
		header []string
		want   int
	}{
		{"a typed address", base, nil, 1},
		{"a link elsewhere", base, []string{"Sec-Fetch-Site", "cross-site", "Referer", "https://chat.example.org/"}, 1},
		{"a page inside, from elsewhere", base + "about", nil, 1},
		{"a browser without the new headers", base, []string{"Sec-Fetch-Mode", "", "Sec-Fetch-Dest", "", "Sec-Fetch-Site", ""}, 1},
		{"what the browser still has", base, []string{"If-None-Match", `"` + c.Version + `"`}, 1},
		{"a link from another site here", base, []string{"Sec-Fetch-Site", "same-origin", "Referer", "https://share.example.com/s/" + other.Token + "/"}, 1},
		{"a brand of phones", base, []string{"User-Agent", "Mozilla/5.0 (Linux; Android 14; CUBOT P80) Chrome/130 Mobile"}, 1},

		{"a link in the site", base + "about", []string{"Sec-Fetch-Site", "same-origin", "Referer", own}, 0},
		{"a link in the site, over http", base + "about", []string{"Sec-Fetch-Mode", "", "Sec-Fetch-Dest", "", "Sec-Fetch-Site", "", "Referer", own + "x"}, 0},
		{"a site that hides where links come from", base + "about", []string{"Sec-Fetch-Site", "same-origin"}, 0},
		{"another file", base + "style.css", nil, 0},
		{"a page that is not there", base + "nothing", nil, 0},
		{"a script that reads the page", base, []string{"Sec-Fetch-Mode", "cors", "Sec-Fetch-Dest", "empty"}, 0},
		{"a frame", base, []string{"Sec-Fetch-Dest", "iframe"}, 0},
		{"a page loaded in advance", base, []string{"Sec-Purpose", "prefetch;prerender"}, 0},
		{"a chat app", base, []string{"User-Agent", "TelegramBot (like TwitterBot)"}, 0},
		{"a chat app that looks like a browser", base, []string{"User-Agent", "Mozilla/5.0 (compatible; Discordbot/2.0)"}, 0},
		{"another chat app", base, []string{"User-Agent", "WhatsApp/2.23.20.0"}, 0},
		{"a program", base, []string{"User-Agent", "curl/8.7.1", "Sec-Fetch-Mode", "", "Accept", "*/*"}, 0},
		{"the short link itself", "/s/party", nil, 0}, // it forwards to the site, and that is counted
	} {
		before := s.counted(c.ID)
		s.visit(one.target, one.header...)
		if got := s.counted(c.ID) - before; got != one.want {
			t.Errorf("%s: counted %d, want %d", one.name, got, one.want)
		}
	}
	before := s.counted(c.ID)
	s.do("HEAD", base, "User-Agent", person, "Accept", "text/html")
	settings, err := s.store.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if code := s.visit(settings.PreviewPath(c.ID, time.Now())); code != 200 || s.counted(c.ID) != before {
		t.Errorf("a preview (%d) or a HEAD request was counted", code)
	}
	if err := s.store.SetEnabled(c.ID, false); err != nil {
		t.Fatal(err)
	}
	if s.visit(base); s.counted(c.ID) != before {
		t.Error("a site that is off was counted")
	}
	if s.counted(other.ID) != 0 {
		t.Error("the other site has opens")
	}
}

// TestCountAtGate checks that a gate counts once for a right answer, and not for anything else.
func TestCountAtGate(t *testing.T) {
	s := newFixture(t)
	c := s.site(map[string]string{"index.html": "home"})
	hash, err := auth.Hash("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.SetGate(c.ID, &store.Gate{Prompt: store.PasswordPrompt, AnswerHash: hash}); err != nil {
		t.Fatal(err)
	}
	base := "/s/" + c.Token + "/"
	s.visit(base)
	answer := func(text string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "https://share.example.com/unlock/"+c.Token, strings.NewReader("answer="+text))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("User-Agent", person)
		w := httptest.NewRecorder()
		s.h.ServeHTTP(w, r)
		return w
	}
	answer("wrong")
	if n := s.counted(c.ID); n != 0 {
		t.Fatalf("%d opens before the right answer", n)
	}
	w := answer("correct+horse")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("code = %d", w.Code)
	}
	cookie := []string{"Cookie", strings.SplitN(w.Header().Get("Set-Cookie"), ";", 2)[0]}
	if code := s.visit(base, append(cookie, "Sec-Fetch-Site", "same-origin", "Referer", "https://share.example.com"+base)...); code != 200 || s.counted(c.ID) != 1 {
		t.Errorf("code %d, %d opens after the right answer", code, s.counted(c.ID))
	}
	// After a wrong answer the gate is at another address, and the right one leads to the site from there.
	if s.visit(base, append(cookie, "Sec-Fetch-Site", "same-origin", "Referer", "https://share.example.com/unlock/"+c.Token)...); s.counted(c.ID) != 1 {
		t.Errorf("%d opens after a wrong and a right answer", s.counted(c.ID))
	}
	if s.visit(base, cookie...); s.counted(c.ID) != 2 {
		t.Errorf("%d opens after coming back", s.counted(c.ID))
	}
}

// TestDaysOfOwner checks that a day is the owner's day.
func TestDaysOfOwner(t *testing.T) {
	s := newFixture(t)
	c := s.site(map[string]string{"index.html": "home"})
	for _, zone := range []string{"Pacific/Kiritimati", "Pacific/Pago_Pago"} { // always on different dates
		if _, err := s.store.ChangeSettings(func(x *store.Settings) { x.TimeZone = zone }); err != nil {
			t.Fatal(err)
		}
		s.visit("/s/" + c.Token + "/")
	}
	s.opens.Save()
	b, err := s.store.Root().ReadFile("opens/" + c.ID + ".json")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), ":1"); n < 2 || !strings.Contains(string(b), time.Now().In(opens.Zone("Pacific/Kiritimati")).Format(time.DateOnly)) {
		t.Errorf("file = %s", b)
	}
}
