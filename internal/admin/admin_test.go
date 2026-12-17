package admin

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"static-share/internal/config"
	"static-share/internal/store"
)

const (
	password = "four random words here"
	address  = "https://share-admin.example.com"
)

// browser is the owner with a login cookie.
type browser struct {
	t      *testing.T
	h      *Handler
	dir    string
	cookie *http.Cookie
	more   []string // further addresses of the owner
}

func newBrowser(t *testing.T) *browser {
	t.Helper()
	b := &browser{t: t, dir: t.TempDir()}
	b.restart()
	return b
}

// restart opens the data folder again, as a new container would.
func (b *browser) restart() { b.t.Helper(); b.restartWith("https://share.example.com") }

func (b *browser) restartWith(share string) {
	b.t.Helper()
	s, err := store.Open(b.dir)
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { s.Close() })
	var admins []*url.URL
	for _, a := range append([]string{address}, b.more...) {
		u, _ := url.Parse(a)
		admins = append(admins, u)
	}
	if b.h, err = New(&config.Config{ShareURL: share, AdminURLs: admins, MaxUpload: 1 << 20}, s); err != nil {
		b.t.Fatal(err)
	}
}

func (b *browser) send(r *http.Request) *httptest.ResponseRecorder {
	b.t.Helper()
	if b.cookie != nil {
		r.AddCookie(b.cookie)
	}
	w := httptest.NewRecorder()
	b.h.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		b.cookie = c
	}
	return w
}

func (b *browser) get(path string) *httptest.ResponseRecorder {
	b.t.Helper()
	return b.send(httptest.NewRequest("GET", address+path, nil))
}

// ask sends JSON to the API. body is text such as `{"name":"One"}`.
func (b *browser) ask(method, path, body string) *httptest.ResponseRecorder {
	b.t.Helper()
	r := httptest.NewRequest(method, address+"/api/"+path, strings.NewReader(body))
	r.Header.Set("Origin", address)
	return b.send(r)
}

// form sends a file and fields, as the upload area does.
func (b *browser) form(path, field, fileName string, data []byte, fields ...string) *httptest.ResponseRecorder {
	b.t.Helper()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	for i := 0; i < len(fields); i += 2 {
		m.WriteField(fields[i], fields[i+1])
	}
	if fileName != "" {
		w, _ := m.CreateFormFile(field, fileName)
		w.Write(data)
	}
	m.Close()
	r := httptest.NewRequest("POST", address+"/api/"+path, &body)
	r.Header.Set("Content-Type", m.FormDataContentType())
	r.Header.Set("Origin", address)
	return b.send(r)
}

// says checks the status and that the answer contains the texts.
func (b *browser) says(w *httptest.ResponseRecorder, status int, texts ...string) {
	b.t.Helper()
	if w.Code != status {
		b.t.Fatalf("status = %d, want %d\n%s", w.Code, status, w.Body)
	}
	for _, text := range texts {
		if !strings.Contains(w.Body.String(), text) {
			b.t.Fatalf("the answer does not say %q\n%s", text, w.Body)
		}
	}
}

// answer reads a good answer into v.
func (b *browser) answer(w *httptest.ResponseRecorder, v any) {
	b.t.Helper()
	b.says(w, 200)
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		b.t.Fatal(err)
	}
}

type siteAnswer struct {
	Site   siteJSON
	Upload string
}

// upload sends the file of a new site and returns its id.
func (b *browser) upload(fileName string, data []byte) string {
	b.t.Helper()
	var up struct{ ID string }
	b.answer(b.form("uploads", "file", fileName, data), &up)
	return up.ID
}

// create makes a site. It returns the site, or the id of the upload if the files have problems.
func (b *browser) create(fileName string, data []byte, details string) siteAnswer {
	b.t.Helper()
	var a siteAnswer
	b.answer(b.ask("POST", "uploads/"+b.upload(fileName, data)+"/publish", details), &a)
	return a
}

func (b *browser) site(name string) siteJSON {
	b.t.Helper()
	return b.create("a.html", []byte("x"), `{"name":"`+name+`"}`).Site
}

func (b *browser) sites() []*store.Site {
	b.t.Helper()
	sites, err := b.h.sites.List()
	if err != nil {
		b.t.Fatal(err)
	}
	return sites
}

func (b *browser) stored(id string) *store.Site {
	b.t.Helper()
	c, err := b.h.sites.Get(id)
	if err != nil {
		b.t.Fatal(err)
	}
	return c
}

func (b *browser) file(id, name string) string {
	b.t.Helper()
	files, err := b.h.sites.Files(b.stored(id))
	if err != nil {
		b.t.Fatal(err)
	}
	defer files.Close()
	data, err := files.ReadFile(name)
	if err != nil {
		b.t.Fatal(err)
	}
	return string(data)
}

// drafts counts what is left of uploads.
func (b *browser) drafts() int {
	files, _ := os.ReadDir(filepath.Join(b.dir, "shares", "drafts"))
	known, _ := os.ReadDir(filepath.Join(b.dir, "admin", "uploads"))
	return max(len(files), len(known))
}

func loggedIn(t *testing.T) *browser {
	t.Helper()
	b := newBrowser(t)
	b.says(b.ask("POST", "setup", `{"password":"`+password+`"}`), 200)
	return b
}

func TestSetup(t *testing.T) {
	b := newBrowser(t)
	b.says(b.get("/api/session"), 200, `"setup"`)
	b.says(b.get("/api/state"), 401)
	b.says(b.ask("POST", "setup", `{"password":"7 chars"}`), 422, "at least 8")
	b.says(b.ask("POST", "setup", `{"password":"`+strings.Repeat("x", 201)+`"}`), 422, "at most 200")
	b.says(b.ask("POST", "setup", `{"password":"8 chars!"}`), 200)
	b.says(b.get("/api/session"), 200, `"in"`, `"lists":{"shareUrl"`)

	c := b.cookie
	if c.Name != "__Host-owner" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" {
		t.Errorf("cookie = %+v", c)
	}
	b.cookie = nil
	b.says(b.ask("POST", "setup", `{"password":"another password"}`), 409, "already exists")
	if w := b.get("/api/session"); w.Body.String() != `{"state":"login"}`+"\n" {
		t.Errorf("a stranger gets %s", w.Body)
	}
	b.says(b.ask("POST", "login", `{"password":"another password"}`), 422, "Wrong password")
	b.says(b.ask("POST", "login", `{"password":"8 chars!"}`), 200)
}

func TestSetupOnlyOnce(t *testing.T) {
	b := newBrowser(t)
	var wins int
	var mu sync.Mutex
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if _, err := b.h.owner.create(password); err == nil {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		})
	}
	group.Wait()
	if wins != 1 {
		t.Errorf("%d setups succeeded", wins)
	}
}

func TestForgottenPassword(t *testing.T) {
	b := loggedIn(t)
	b.site("One")
	if err := ForgetPassword(b.dir); err != nil {
		t.Fatal(err)
	}
	if ForgetPassword(b.dir) == nil {
		t.Error("want an error when there is no password")
	}
	b.says(b.get("/api/session"), 200, `"setup"`)
	b.says(b.get("/api/state"), 401)
	b.says(b.ask("POST", "login", `{"password":"x"}`), 404)
	b.says(b.ask("POST", "setup", `{"password":"a brand new password"}`), 200)
	if len(b.sites()) != 1 {
		t.Error("the site is gone")
	}
}

// TestLoginIsNeeded tries every address of the API without a login.
func TestLoginIsNeeded(t *testing.T) {
	b := loggedIn(t)
	id := b.site("One").ID
	good := b.cookie
	forged := *good
	forged.Value = "9" + good.Value
	for name, cookie := range map[string]*http.Cookie{"none": nil, "forged": &forged} {
		for _, path := range []string{"state", "sites/" + id + "/files", "sites/" + id + "/qr", "uploads/x", "nothing"} {
			b.cookie = cookie
			if w := b.get("/api/" + path); w.Code != 401 {
				t.Errorf("%s cookie, GET %s: %d", name, path, w.Code)
			}
		}
		for _, request := range [][2]string{
			{"POST", "logout"}, {"POST", "password"}, {"PUT", "settings"}, {"POST", "uploads"}, {"POST", "uploads/x/publish"},
			{"POST", "uploads/x/fix"}, {"DELETE", "uploads/x"}, {"PATCH", "sites/" + id}, {"DELETE", "sites/" + id},
			{"POST", "sites/" + id + "/new-link"}, {"POST", "sites/" + id + "/files"}, {"POST", "sites/" + id + "/icon"}, {"POST", "sites/" + id + "/check"},
		} {
			b.cookie = cookie
			if w := b.ask(request[0], request[1], `{}`); w.Code != 401 {
				t.Errorf("%s cookie, %s: %d", name, request, w.Code)
			}
		}
	}
	if len(b.sites()) != 1 {
		t.Error("a request without a login deleted the site")
	}
}

func TestOtherOriginsAreRefused(t *testing.T) {
	b := loggedIn(t)
	for _, origin := range []string{"", "null", "https://share.example.com", "http://share-admin.example.com", "https://share-admin.example.com.evil.example"} {
		for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
			r := httptest.NewRequest(method, address+"/api/logout", strings.NewReader("{}"))
			if origin != "" {
				r.Header.Set("Origin", origin)
			}
			if w := b.send(r); w.Code != http.StatusForbidden {
				t.Errorf("%s from %q: status = %d", method, origin, w.Code)
			}
		}
	}
	b.says(b.get("/api/state"), 200)
}

// TestSeveralAddresses checks that each of the owner's addresses has a login of its own, and that a
// page at the http one cannot use the login of the https one.
func TestSeveralAddresses(t *testing.T) {
	const home = "http://192.0.2.10:8081"
	b := &browser{t: t, dir: t.TempDir(), more: []string{home, "https://admin.home.example.com"}}
	b.restart()
	send := func(method, path, origin, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/"+path, strings.NewReader(body))
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		b.h.ServeHTTP(w, r)
		return w
	}
	login := `{"password":"` + password + `"}`
	first := send("POST", "setup", address, login)
	b.says(first, 200)
	second := send("POST", "login", home, login)
	b.says(second, 200)
	third := send("POST", "login", "https://admin.home.example.com", login)
	b.says(third, 200)
	strict, plain, inside := first.Result().Cookies()[0], second.Result().Cookies()[0], third.Result().Cookies()[0]
	if strict.Name != "__Host-owner" || !strict.Secure || inside.Name != "__Host-owner" || !inside.Secure {
		t.Errorf("https cookies: %v, %v", strict, inside)
	}
	if plain.Name != "owner" || plain.Secure || !plain.HttpOnly || plain.SameSite != http.SameSiteStrictMode {
		t.Errorf("http cookie: %v", plain)
	}
	for _, c := range []*http.Cookie{strict, plain, inside} {
		b.says(send("GET", "state", "", "", c), 200)
	}
	zone := `{"timeZone":"UTC"}`
	b.says(send("PUT", "settings", address, zone, strict), 200)
	b.says(send("PUT", "settings", home, zone, plain), 200)
	b.says(send("PUT", "settings", home, zone, strict), 401)
	b.says(send("PUT", "settings", address, zone, plain), 401)
	for _, other := range []string{"", "null", "https://192.0.2.10:8081", "http://192.0.2.10", "https://share.example.com", address + "," + home} {
		b.says(send("PUT", "settings", other, zone, strict, plain), 403)
		b.says(send("POST", "login", other, login), 403)
	}
	for _, share := range []string{"http://192.0.2.10:9000", "https://admin.home.example.com:8443", address + ":1"} {
		b.says(send("PUT", "settings", address, `{"shareUrl":"`+share+`"}`, strict), 422, "log in address")
	}
	b.says(send("POST", "logout", home, "", plain), 200) // logs out everywhere
	b.says(send("GET", "state", "", "", strict), 401)
	b.says(send("GET", "state", "", "", plain), 401)
}

func TestLoginLimit(t *testing.T) {
	b := loggedIn(t)
	b.cookie = nil
	for range 10 { // right passwords do not count
		b.says(b.ask("POST", "login", `{"password":"`+password+`"}`), 200)
		b.cookie = nil
	}
	for range 5 {
		b.says(b.ask("POST", "login", `{"password":"wrong"}`), 422)
	}
	b.says(b.ask("POST", "login", `{"password":"`+password+`"}`), 429, "15 minutes")
}

func TestPasswordChangeAndLogout(t *testing.T) {
	b := loggedIn(t)
	other := b.cookie
	b.says(b.ask("POST", "password", `{"current":"wrong","password":"a brand new password"}`), 422, "Wrong password")
	b.says(b.ask("POST", "password", `{"current":"`+password+`","password":"7 chars"}`), 422, "at least 8")
	b.says(b.ask("POST", "password", `{"current":"`+password+`","password":"a brand new password"}`), 200)

	mine := b.cookie
	b.cookie = other
	b.says(b.get("/api/state"), 401)
	b.cookie = mine
	b.says(b.ask("POST", "logout", ""), 200)
	b.cookie = mine
	b.says(b.get("/api/state"), 401)
	b.says(b.ask("POST", "login", `{"password":"a brand new password"}`), 200)
}

func TestPasswordChangedMeanwhile(t *testing.T) {
	b := loggedIn(t)
	old, err := b.h.owner.get()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.h.owner.change(old, "a brand new password"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.h.owner.change(old, "another new password"); err == nil {
		t.Error("the second change also succeeded")
	}
}
