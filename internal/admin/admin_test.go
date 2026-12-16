package admin

import (
	"bytes"
	"encoding/json"
	"errors"
	"html"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"static-share/internal/auth"
	"static-share/internal/config"
	"static-share/internal/store"
)

const password = "four random words here"

type browser struct {
	t      *testing.T
	h      *Handler
	dir    string
	cookie *http.Cookie
}

func newBrowser(t *testing.T) *browser {
	t.Helper()
	b := &browser{t: t, dir: t.TempDir()}
	b.restart()
	return b
}

// restart opens the data folder again, as a new container would.
func (b *browser) restart() {
	b.t.Helper()
	s, err := store.Open(b.dir)
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { s.Close() })
	share, _ := url.Parse("https://share.example.com")
	admin, _ := url.Parse("https://share-admin.example.com")
	if b.h, err = New(&config.Config{ShareURL: share, AdminURL: admin, MaxUpload: 1 << 20}, s); err != nil {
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
	return b.send(httptest.NewRequest("GET", "https://share-admin.example.com"+path, nil))
}

func (b *browser) post(path string, fields ...string) *httptest.ResponseRecorder {
	b.t.Helper()
	form := url.Values{}
	for i := 0; i < len(fields); i += 2 {
		form.Set(fields[i], fields[i+1])
	}
	r := httptest.NewRequest("POST", "https://share-admin.example.com"+path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "https://share-admin.example.com")
	return b.send(r)
}

func (b *browser) upload(path, fileName string, data []byte, fields ...string) *httptest.ResponseRecorder {
	b.t.Helper()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	if fileName != "" {
		w, _ := m.CreateFormFile("file", fileName)
		w.Write(data)
	}
	for i := 0; i < len(fields); i += 2 {
		m.WriteField(fields[i], fields[i+1])
	}
	m.Close()
	r := httptest.NewRequest("POST", "https://share-admin.example.com"+path, &body)
	r.Header.Set("Content-Type", m.FormDataContentType())
	r.Header.Set("Origin", "https://share-admin.example.com")
	return b.send(r)
}

func (b *browser) goesTo(w *httptest.ResponseRecorder, pattern string) string {
	b.t.Helper()
	got := w.Header().Get("Location")
	if w.Code != http.StatusSeeOther || !regexp.MustCompile("^"+pattern+"$").MatchString(got) {
		b.t.Fatalf("got %d to %q, want %s\n%s", w.Code, got, pattern, w.Body)
	}
	return got
}

func (b *browser) shows(w *httptest.ResponseRecorder, status int, texts ...string) {
	b.t.Helper()
	if w.Code != status {
		b.t.Fatalf("status = %d, want %d\n%s", w.Code, status, w.Body)
	}
	page := html.UnescapeString(w.Body.String())
	for _, text := range texts {
		if !strings.Contains(page, text) {
			b.t.Fatalf("the page does not show %q\n%s", text, page)
		}
	}
}

func (b *browser) sites() []*store.Site {
	b.t.Helper()
	sites, err := b.h.sites.List()
	if err != nil {
		b.t.Fatal(err)
	}
	return sites
}

func (b *browser) file(c *store.Site, name string) string {
	b.t.Helper()
	files, err := b.h.sites.Files(c)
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

func (b *browser) staged() int {
	entries, _ := os.ReadDir(filepath.Join(b.dir, "admin", "staging"))
	return len(entries)
}

func loggedIn(t *testing.T) *browser {
	t.Helper()
	b := newBrowser(t)
	b.goesTo(b.post("/setup", "password", password, "again", password), "/")
	return b
}

func TestSetup(t *testing.T) {
	b := newBrowser(t)
	for _, path := range []string{"/", "/login", "/settings", "/sites/new"} {
		b.goesTo(b.get(path), "/setup")
	}
	b.shows(b.get("/setup"), 200, "Create your password")
	b.shows(b.post("/setup", "password", "7 chars", "again", "7 chars"), 422, "at least 8")
	b.shows(b.post("/setup", "password", password, "again", password+"x"), 422, "not the same")
	b.goesTo(b.post("/setup", "password", password, "again", password), "/")
	b.shows(b.get("/"), 200, "Show something off")

	c := b.cookie
	if c.Name != "__Host-owner" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" {
		t.Errorf("cookie = %+v", c)
	}
	b.cookie = nil
	b.goesTo(b.get("/setup"), "/")
	b.goesTo(b.post("/setup", "password", "another password", "again", "another password"), "/")
	b.shows(b.post("/login", "password", "another password"), 422, "not right")
	b.goesTo(b.post("/login", "password", password), "/")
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
	b.goesTo(b.upload("/sites", "a.html", []byte("hi")), "/sites/.+")
	if err := ForgetPassword(b.dir); err != nil {
		t.Fatal(err)
	}
	if ForgetPassword(b.dir) == nil {
		t.Error("want an error when there is no password")
	}
	b.goesTo(b.get("/"), "/setup")
	b.goesTo(b.post("/setup", "password", "a brand new password", "again", "a brand new password"), "/")
	if len(b.sites()) != 1 {
		t.Error("the site is gone")
	}
}

func TestLoginIsNeeded(t *testing.T) {
	b := loggedIn(t)
	b.goesTo(b.upload("/sites", "a.html", []byte("hi")), "/sites/.+")
	id := b.sites()[0].ID
	good := b.cookie
	forged := *good
	forged.Value = "9" + good.Value
	for name, cookie := range map[string]*http.Cookie{"none": nil, "forged": &forged} {
		for _, path := range []string{"/", "/settings", "/sites/new", "/sites/" + id, "/uploads/x", "/nothing"} {
			b.cookie = cookie
			b.goesTo(b.get(path), "/login")
		}
		for _, path := range []string{"/sites", "/logout", "/settings/password", "/sites/" + id + "/delete", "/sites/" + id + "/new-link", "/uploads/x/publish"} {
			b.cookie = cookie
			b.goesTo(b.post(path), "/login")
		}
		_ = name
	}
	if len(b.sites()) != 1 {
		t.Error("a request without a login deleted the site")
	}
}

func TestOtherOriginsAreRefused(t *testing.T) {
	b := loggedIn(t)
	for _, origin := range []string{"", "null", "https://share.example.com", "http://share-admin.example.com", "https://share-admin.example.com.evil.example"} {
		r := httptest.NewRequest("POST", "https://share-admin.example.com/logout", nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if w := b.send(r); w.Code != http.StatusForbidden {
			t.Errorf("origin %q: status = %d", origin, w.Code)
		}
	}
	b.shows(b.get("/"), 200)
}

func TestLoginLimit(t *testing.T) {
	b := loggedIn(t)
	b.cookie = nil
	for range 10 { // right passwords do not count
		b.goesTo(b.post("/login", "password", password), "/")
		b.cookie = nil
	}
	for range 5 {
		b.shows(b.post("/login", "password", "wrong"), 422)
	}
	b.shows(b.post("/login", "password", password), 429, "Wait 15 minutes")
}

func TestPasswordChangeAndLogout(t *testing.T) {
	b := loggedIn(t)
	other := b.cookie
	b.shows(b.post("/settings/password", "current", "wrong", "password", "a brand new password", "again", "a brand new password"), 422, "not right")
	b.shows(b.post("/settings/password", "current", password, "password", "7 chars", "again", "7 chars"), 422, "at least 8")
	b.goesTo(b.post("/settings/password", "current", password, "password", "a brand new password", "again", "a brand new password"), `/settings\?done=password`)
	b.shows(b.get("/settings?done=password"), 200, "was changed")

	mine := b.cookie
	b.cookie = other
	b.goesTo(b.get("/"), "/login")
	b.cookie = mine
	b.goesTo(b.post("/logout"), "/login")
	b.cookie = mine
	b.goesTo(b.get("/"), "/login")
	b.goesTo(b.post("/login", "password", "a brand new password"), "/")
}

func TestCreateSite(t *testing.T) {
	b := loggedIn(t)
	b.shows(b.get("/sites/new"), 200, "Up to 1 MB")
	page := b.goesTo(b.upload("/sites", "Birthday.html", []byte("<p>hi"), "name", " My\nsite ", "alias", "My Project"), `/sites/[0-9a-f]{16}\?done=created`)
	b.shows(b.get(page), 200, "My site is live", "https://share.example.com/s/my-project")
	b.goesTo(b.upload("/sites", "Second site.zip", zipOf(t, file{name: "index.html", text: "x"})), `/sites/.+\?done=created`)
	b.shows(b.get("/"), 200, "My site", "Second site")
	if b.staged() != 0 {
		t.Error("the staging folder is not empty")
	}

	b.shows(b.upload("/sites", "", nil), 422, "Choose a file first")
	b.shows(b.upload("/sites", "a.pdf", []byte("x"), "name", "Kept name"), 422, "Choose a ZIP file", "Kept name")
	b.shows(b.upload("/sites", "a.html", []byte("x"), "alias", "no/slash"), 422, "3 to 40 letters")
	b.shows(b.upload("/sites", "a.html", []byte("x"), "alias", "my-project"), 422, "“My site”")
	b.shows(b.upload("/sites", "a.html", bytes.Repeat([]byte("x"), 3<<20)), 422, "too large. The limit is 1 MB")
	if b.staged() != 0 || len(b.sites()) != 2 {
		t.Error("a refused upload left something behind")
	}
}

// TestUploadWithoutLength covers a body whose size is not announced.
func TestUploadWithoutLength(t *testing.T) {
	b := loggedIn(t)
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	w, _ := m.CreateFormFile("file", "a.html")
	w.Write(bytes.Repeat([]byte("x"), 3<<20))
	m.Close()
	r := httptest.NewRequest("POST", "https://share-admin.example.com/sites", io.MultiReader(&body))
	r.ContentLength = -1
	r.Header.Set("Content-Type", m.FormDataContentType())
	r.Header.Set("Origin", "https://share-admin.example.com")
	r.Header.Set("Accept", "application/json")
	got := b.send(r)
	var answer map[string]string
	if err := json.Unmarshal(got.Body.Bytes(), &answer); err != nil || !strings.Contains(answer["error"], "too large") {
		t.Errorf("got %d %s", got.Code, got.Body)
	}
	if b.staged() != 0 {
		t.Error("the staging folder is not empty")
	}
}

func problemZip(t *testing.T) []byte {
	return zipOf(t, file{name: "index.html", text: `<img src="/a.png"><img src="/gone.png">`}, file{name: "a.png"})
}

func TestFixAndPublish(t *testing.T) {
	b := loggedIn(t)
	check := b.goesTo(b.upload("/sites", "a.zip", problemZip(t), "name", "Site", "alias", "my-site"), "/uploads/[0-9a-f]{16}")
	b.shows(b.get(check), 200, "Not live yet", "Fix links for me", "Publish as is", "/gone.png", "Files in the ZIP: a.png, index.html")
	if len(b.sites()) != 0 {
		t.Fatal("the site is already live")
	}
	b.shows(b.get("/"), 200, "waiting for your decision")
	b.goesTo(b.post(check+"/fix"), check)
	w := b.get(check)
	b.shows(w, 200, "1 link was fixed", "/gone.png")
	if strings.Contains(w.Body.String(), "Fix links for me") {
		t.Error("the fix is still offered")
	}
	b.goesTo(b.post(check+"/publish"), `/sites/.+\?done=created`)
	b.goesTo(b.post(check+"/publish"), "/") // a double click
	sites := b.sites()
	if len(sites) != 1 || sites[0].Alias != "my-site" {
		t.Fatalf("sites = %+v", sites)
	}
	if got := b.file(sites[0], "index.html"); got != `<img src="a.png"><img src="/gone.png">` {
		t.Errorf("index.html = %s", got)
	}
}

func TestPublishAsIs(t *testing.T) {
	b := loggedIn(t)
	check := b.goesTo(b.upload("/sites", "a.zip", problemZip(t)), "/uploads/.+")
	b.goesTo(b.post(check+"/publish"), `/sites/.+\?done=created`)
	if got := b.file(b.sites()[0], "index.html"); !strings.Contains(got, `"/a.png"`) {
		t.Errorf("the file was changed: %s", got)
	}
}

func TestAIDetailsHoldNoLink(t *testing.T) {
	b := loggedIn(t)
	b.goesTo(b.upload("/sites", "a.zip", problemZip(t), "name", "Secret name", "alias", "secret-alias"), "/uploads/.+")
	text := b.h.uploads.waiting()[0].Report.ForAI()
	for _, secret := range []string{"Secret name", "secret-alias", "share.example.com"} {
		if strings.Contains(text, secret) {
			t.Errorf("the text holds %q", secret)
		}
	}
}

func TestReplace(t *testing.T) {
	b := loggedIn(t)
	b.goesTo(b.upload("/sites", "a.html", []byte("first")), "/sites/.+")
	site := b.sites()[0]
	base := "/sites/" + site.ID

	b.shows(b.upload(base+"/files", "a.zip", []byte("broken")), 422, "damaged")
	check := b.goesTo(b.upload(base+"/files", "a.zip", problemZip(t)), "/uploads/.+")
	if got := b.file(b.sites()[0], "index.html"); got != "first" {
		t.Errorf("the old files are not live any more: %s", got)
	}
	b.goesTo(b.post(check+"/cancel"), base+`\?done=canceled`)
	b.goesTo(b.upload(base+"/files", "a.html", []byte("second")), base+`\?done=replaced`)
	after := b.sites()[0]
	if b.file(after, "index.html") != "second" || after.Token != site.Token {
		t.Errorf("site = %+v", after)
	}
}

func TestRecheck(t *testing.T) {
	b := loggedIn(t)
	b.goesTo(b.upload("/sites", "a.html", []byte("fine")), "/sites/.+")
	base := "/sites/" + b.sites()[0].ID
	b.goesTo(b.post(base+"/check"), base+`\?done=checked`)

	b.goesTo(b.post(b.goesTo(b.upload(base+"/files", "a.zip", problemZip(t)), "/uploads/.+")+"/publish"), base+".*")
	check := b.goesTo(b.post(base+"/check"), "/uploads/.+")
	b.shows(b.get(check), 200, "This site is live", "Back")
	b.goesTo(b.post(check+"/fix"), check)
	b.goesTo(b.post(check+"/publish"), base+`\?done=replaced`)
	if got := b.file(b.sites()[0], "index.html"); !strings.Contains(got, `"a.png"`) {
		t.Errorf("index.html = %s", got)
	}

	// A fix made from older files must not undo a newer upload.
	b.goesTo(b.post(b.goesTo(b.upload(base+"/files", "a.zip", problemZip(t)), "/uploads/.+")+"/publish"), base+".*")
	check = b.goesTo(b.post(base+"/check"), "/uploads/.+")
	b.goesTo(b.post(check+"/fix"), check)
	b.goesTo(b.upload(base+"/files", "a.html", []byte("newer")), base+".*")
	b.shows(b.post(check+"/publish"), 422, "Check the site again")
	if got := b.file(b.sites()[0], "index.html"); got != "newer" {
		t.Errorf("index.html = %s", got)
	}
}

func TestSiteSettings(t *testing.T) {
	b := loggedIn(t)
	b.goesTo(b.upload("/sites", "a.html", []byte("x"), "name", "One"), "/sites/.+")
	one := b.sites()[0]
	b.goesTo(b.upload("/sites", "a.html", []byte("x"), "name", "Two", "alias", "christmas"), "/sites/.+")
	two, err := b.h.sites.ByAlias("christmas")
	if err != nil {
		t.Fatal(err)
	}
	base := "/sites/" + one.ID
	saved := base + `\?done=saved`
	now := func() *store.Site {
		c, err := b.h.sites.Get(one.ID)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	b.goesTo(b.post(base+"/settings", "change", "name", "name", "<b>New</b>"), saved)
	if w := b.get(base); strings.Contains(w.Body.String(), "<b>New") {
		t.Error("the name is not escaped")
	}
	b.shows(b.post(base+"/settings", "change", "name", "name", " "), 422, "Give the site a name")
	b.shows(b.post(base+"/settings", "change", "nothing"), 422)

	b.shows(b.post(base+"/settings", "change", "alias", "alias", "christmas"), 422, "“Two”", "Move it here")
	if now().Alias != "" {
		t.Error("the alias moved without asking")
	}
	b.goesTo(b.post(base+"/settings", "change", "alias", "alias", "christmas", "move-from", two.ID), saved)
	if now().Alias != "christmas" {
		t.Error("the alias did not move")
	}

	b.goesTo(b.post(base+"/settings", "change", "off"), base+`\?done=off`)
	b.shows(b.get(base), 200, "is off")
	b.goesTo(b.post(base+"/settings", "change", "on"), base+`\?done=on`)

	b.goesTo(b.post(base+"/new-link"), base+`\?done=new-link`)
	if c := now(); c.Token == one.Token || c.Alias != "christmas" {
		t.Errorf("site = %+v", c)
	}
	b.goesTo(b.post(base+"/new-link", "drop-alias", "yes"), base+`\?done=new-link`)
	if now().Alias != "" {
		t.Error("the alias was kept")
	}

	b.goesTo(b.post(base+"/delete"), `/\?done=deleted`)
	b.shows(b.get(base), 404)
	b.shows(b.post(base+"/delete"), 404)
	if len(b.sites()) != 1 {
		t.Error("want one site left")
	}
}

func TestUploadsAreCleared(t *testing.T) {
	b := loggedIn(t)
	old := strings.TrimPrefix(b.goesTo(b.upload("/sites", "a.zip", problemZip(t)), "/uploads/.+"), "/uploads/")
	fresh := b.goesTo(b.upload("/sites", "a.zip", problemZip(t)), "/uploads/.+")
	if err := os.MkdirAll(filepath.Join(b.dir, "admin", "staging", "00000000000000aa", "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	up, err := b.h.uploads.get(old)
	if err != nil {
		t.Fatal(err)
	}
	up.CreatedAt = up.CreatedAt.Add(-uploadLife - time.Minute)
	if err := b.h.uploads.write(up); err != nil {
		t.Fatal(err)
	}
	b.h.ClearUploads()
	if b.staged() != 2 {
		t.Errorf("%d folders left, want the fresh upload and the unfinished one", b.staged())
	}
	b.restart()
	if b.staged() != 1 {
		t.Errorf("%d folders left after a restart, want the fresh upload", b.staged())
	}
	b.shows(b.get(fresh), 200, "Fix links for me")
}

func TestHeadersAndStatic(t *testing.T) {
	b := newBrowser(t)
	w := b.get("/setup")
	if policy := w.Header().Get("Content-Security-Policy"); !strings.Contains(policy, "frame-ancestors 'none'") || strings.Contains(policy, "unsafe") {
		t.Errorf("policy = %q", policy)
	}
	if strings.Contains(w.Body.String(), "<style") || strings.Contains(w.Body.String(), "style=") {
		t.Error("the page has inline styles, which the policy blocks")
	}
	for _, m := range regexp.MustCompile(`"(/static/[^"]+)"`).FindAllStringSubmatch(w.Body.String(), -1) {
		if w := b.get(html.UnescapeString(m[1])); w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("%s: %d %q", m[1], w.Code, w.Header().Get("Cache-Control"))
		}
	}
	if w := b.get("/static/../pages/login.html"); w.Code == 200 {
		t.Error("a page's source can be read")
	}
	if w := b.get("/healthz"); w.Code != 200 {
		t.Errorf("health: %d", w.Code)
	}
}

// TestFailedFix checks that a fix which stops halfway changes nothing.
func TestFailedFix(t *testing.T) {
	b := loggedIn(t)
	check := b.goesTo(b.upload("/sites", "a.zip", zipOf(t, file{name: "index.html", text: `<img src="/a.png">`},
		file{name: "index.html.tmp", text: "mine"}, file{name: "sub/b.html", text: `<img src="/a.png">`}, file{name: "a.png"})), "/uploads/.+")
	staged := filepath.Join(b.dir, "admin", "staging", strings.TrimPrefix(check, "/uploads/"))
	// The result cannot be recorded, so the fix does not count.
	if err := os.Chmod(filepath.Join(staged, "files", "a.png"), 0); err != nil {
		t.Fatal(err)
	}
	b.shows(b.post(check+"/fix"), 500, "Nothing was changed")
	b.restart()
	if _, err := os.Stat(filepath.Join(staged, "fixed")); !os.IsNotExist(err) {
		t.Error("the stopped fix left files behind")
	}
	if err := os.Chmod(filepath.Join(staged, "files", "a.png"), 0o644); err != nil {
		t.Fatal(err)
	}
	b.shows(b.get(check), 200, "Fix links for me", "Publish as is")
	if text, _ := os.ReadFile(filepath.Join(staged, "files", "index.html")); string(text) != `<img src="/a.png">` {
		t.Errorf("index.html = %s", text)
	}
	b.goesTo(b.post(check+"/fix"), check)
	b.goesTo(b.post(check+"/publish"), "/sites/.+")
	site := b.sites()[0]
	if b.file(site, "index.html") != `<img src="a.png">` || b.file(site, "sub/b.html") != `<img src="../a.png">` || b.file(site, "index.html.tmp") != "mine" {
		t.Error("the files are not what the fix should leave")
	}
}

// TestUploadWithoutFiles is what a crash during publishing can leave.
func TestUploadWithoutFiles(t *testing.T) {
	b := loggedIn(t)
	check := b.goesTo(b.upload("/sites", "a.zip", problemZip(t)), "/uploads/.+")
	if err := os.RemoveAll(filepath.Join(b.dir, "admin", "staging", strings.TrimPrefix(check, "/uploads/"), "files")); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.get("/").Body.String(), "waiting for your decision") {
		t.Error("the upload is still offered")
	}
	b.restart()
	if b.staged() != 0 {
		t.Error("the upload was kept after a restart")
	}
}

func TestUnreadableUploadIsKept(t *testing.T) {
	b := loggedIn(t)
	check := b.goesTo(b.upload("/sites", "a.zip", problemZip(t)), "/uploads/.+")
	name := filepath.Join(b.dir, "admin", "staging", strings.TrimPrefix(check, "/uploads/"), "upload.json")
	if err := os.Chmod(name, 0); err != nil {
		t.Fatal(err)
	}
	b.restart()
	if err := os.Chmod(name, 0o644); err != nil {
		t.Fatal(err)
	}
	b.shows(b.get(check), 200, "Fix links for me")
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

func TestGateSettings(t *testing.T) {
	b := loggedIn(t)
	b.shows(b.get("/sites/new"), 200, "Who can open it")
	b.shows(b.upload("/sites", "a.html", []byte("x"), "who", "password"), 422, "Type the password")
	b.shows(b.upload("/sites", "a.html", []byte("x"), "who", "question", "question", "Where?"), 422, "both the question and its answer", "Where?")
	b.shows(b.upload("/sites", "a.html", []byte("x"), "who", "somebody"), 422, "Choose who")
	b.goesTo(b.upload("/sites", "a.html", []byte("x"), "who", "question", "question", "Where did\nwe meet?", "answer", " The PARK "), "/sites/.+")
	site := b.sites()[0]
	if site.Gate == nil || site.Gate.Prompt != "Where did we meet?" {
		t.Fatalf("gate = %+v", site.Gate)
	}
	if ok, err := auth.Verify("the park", site.Gate.AnswerHash); !ok || err != nil {
		t.Errorf("the answer does not match: %v", err)
	}
	base := "/sites/" + site.ID
	b.shows(b.get(base), 200, "Anyone who can answer “Where did we meet?”")
	b.goesTo(b.post(base+"/settings", "change", "gate", "who", "password", "password", "Rosebud"), base+`\?done=gate`)
	b.shows(b.get(base), 200, "Anyone with the password")
	if page := b.get(base).Body.String(); strings.Contains(strings.ToLower(page), "rosebud") || strings.Contains(page, "scrypt") {
		t.Error("the page shows the password")
	}
	b.goesTo(b.post(base+"/settings", "change", "gate", "who", "anyone"), base+`\?done=gate`)
	if b.sites()[0].Gate != nil {
		t.Error("the gate was not removed")
	}

	// The gate chosen with an upload must survive the Check page.
	check := b.goesTo(b.upload("/sites", "a.zip", problemZip(t), "name", "Second", "who", "password", "password", "x"), "/uploads/.+")
	b.goesTo(b.post(check+"/publish"), "/sites/.+")
	for _, c := range b.sites() {
		if c.Name == "Second" && c.Gate == nil {
			t.Error("the site went live without its gate")
		}
	}
}

func TestSettingsPages(t *testing.T) {
	b := loggedIn(t)
	b.goesTo(b.upload("/sites", "a.html", []byte("x"), "name", "One"), "/sites/.+")
	base := "/sites/" + b.sites()[0].ID
	page := b.get(base).Body.String()
	for path, text := range map[string]string{
		"icon": "Letter", "files": "Replace files", "who": "With a question", "alias": "Leave it empty", "name": "Only you see this",
		"off": "until you turn the site on again", "new-link": "stops working at once", "delete": "cannot be undone",
	} {
		b.shows(b.get(base+"/"+path), 200, text, "One")
		if !strings.Contains(page, `href="`+base+"/"+path+`"`) {
			t.Errorf("the site's page has no link to %s", path)
		}
		b.shows(b.get("/sites/0000000000000000/"+path), 404)
	}
	// An error keeps the owner on the page where they were.
	b.shows(b.post(base+"/settings", "change", "name", "name", ""), 422, "Give the site a name", "Only you see this")
	b.shows(b.post(base+"/settings", "change", "gate", "who", "password"), 422, "Type the password", "With a question")
	b.shows(b.post(base+"/settings", "change", "alias", "alias", "-"), 422, "3 to 40 letters", "Leave it empty")
}

func TestTile(t *testing.T) {
	for name, want := range map[string]string{"portfolio": "P", "  (2026) trip": "2", "\u00e9t\u00e9": "\u00c9", "\u3053\u3093": "\u3053", "!!!": "\u2022", "": "\u2022"} {
		if letter, tone := tile(name, "00112233445566aa"); letter != want || tone < 0 || tone >= tones {
			t.Errorf("%q: %q, %d", name, letter, tone)
		}
	}
}

func TestShortestPassword(t *testing.T) {
	if err := checkNewPassword("8 chars!", "8 chars!"); err != nil {
		t.Errorf("8 characters: %v", err)
	}
	if checkNewPassword("7 chars", "7 chars") == nil {
		t.Error("7 characters were accepted")
	}
}

func pngFile(side int) []byte {
	p := image.NewGray(image.Rect(0, 0, side, side))
	var b bytes.Buffer
	png.Encode(&b, p)
	return b.Bytes()
}

// icon sends the Icon page's form.
func (b *browser) icon(site, choice string, data []byte) *httptest.ResponseRecorder {
	b.t.Helper()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	m.WriteField("choice", choice)
	w, _ := m.CreateFormFile("image", "x")
	w.Write(data)
	m.Close()
	r := httptest.NewRequest("POST", "https://share-admin.example.com"+site+"/icon", &body)
	r.Header.Set("Content-Type", m.FormDataContentType())
	r.Header.Set("Origin", "https://share-admin.example.com")
	return b.send(r)
}

func (b *browser) iconFiles(id string) int {
	entries, _ := os.ReadDir(filepath.Join(b.dir, "admin", "icons", id))
	return len(entries)
}

func TestIcon(t *testing.T) {
	b := loggedIn(t)
	withIcon := func(side int) []byte {
		return zipOf(t, file{name: "index.html", text: "x"}, file{name: "favicon.png", text: string(pngFile(side))})
	}
	b.goesTo(b.upload("/sites", "a.zip", withIcon(64), "name", "One"), "/sites/.+")
	id := b.sites()[0].ID
	base := "/sites/" + id
	image := regexp.MustCompile(`href="(/sites/[0-9a-f]+/icons/[0-9a-f]{32})"`)
	shown := func() string {
		t.Helper()
		m := image.FindStringSubmatch(b.get("/").Body.String())
		if m == nil {
			return ""
		}
		return m[1]
	}

	first := shown()
	if first == "" {
		t.Fatal("the site's own icon is not shown")
	}
	w := b.get(first)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), pngFile(64)) {
		t.Errorf("icon: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	if policy := w.Header().Get("Content-Security-Policy"); !strings.Contains(policy, "sandbox") || strings.Contains(policy, "script-src") {
		t.Errorf("policy = %q", policy)
	}
	b.shows(b.get(base), 200, "From the site")
	b.shows(b.get(base+"/icon"), 200, "Found in your files: favicon.png")

	// New files bring a new icon.
	b.goesTo(b.upload(base+"/files", "a.zip", withIcon(80)), base+".*")
	second := shown()
	if second == "" || second == first {
		t.Errorf("after new files: %q, before %q", second, first)
	}
	b.shows(b.get(first), 404)

	// The owner's image wins, and stays when the files change.
	b.shows(b.icon(base, "own", nil), 422, "Choose an image first")
	b.shows(b.icon(base, "own", []byte("hello")), 422, "cannot be used as an icon")
	b.shows(b.icon(base, "own", pngFile(20)), 422, "too small")
	b.shows(b.icon(base, "own", make([]byte, 5<<20)), 422, "too large")
	drawing := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><script>alert(1)</script></svg>`)
	b.shows(b.icon(base, "letter", drawing), 422, "also choose “Your own image”")
	b.goesTo(b.icon(base, "own", drawing), base+`\?done=saved`)
	own := shown()
	if own == second || b.get(own).Header().Get("Content-Type") != "image/svg+xml" {
		t.Errorf("own image: %q", own)
	}
	b.goesTo(b.upload(base+"/files", "a.html", []byte("no icon")), base+".*")
	if shown() != own {
		t.Error("the owner's image was lost")
	}
	b.shows(b.get(base), 200, "Your own image")

	b.goesTo(b.icon(base, "letter", nil), base+`\?done=saved`)
	if shown() != "" {
		t.Error("the letter is not shown")
	}
	b.goesTo(b.icon(base, "own", nil), base+`\?done=saved`)
	if shown() != own {
		t.Error("the earlier image was not kept")
	}
	b.shows(b.icon(base, "nothing", nil), 422, "Choose which icon")
	if n := b.iconFiles(id); n != 2 { // icon.json and the image
		t.Errorf("%d files are kept", n)
	}

	good := b.cookie
	b.cookie = nil
	b.goesTo(b.get(own), "/login")
	b.cookie = good
	b.shows(b.get(base+"/icons/icon.json"), 404)
	b.goesTo(b.post(base+"/delete"), ".+")
	if b.iconFiles(id) != 0 {
		t.Error("the icon outlived its site")
	}
}

// TestIconsOfOlderSites covers a data folder from before there were icons.
func TestIconsOfOlderSites(t *testing.T) {
	b := loggedIn(t)
	b.goesTo(b.upload("/sites", "a.zip", zipOf(t, file{name: "index.html"}, file{name: "favicon.png", text: string(pngFile(64))})), "/sites/.+")
	id := b.sites()[0].ID
	icons := filepath.Join(b.dir, "admin", "icons")
	if err := errors.Join(os.RemoveAll(icons), os.MkdirAll(filepath.Join(icons, "00000000000000aa"), 0o700)); err != nil {
		t.Fatal(err)
	}
	b.restart()
	b.shows(b.get("/sites/"+id), 200, "From the site")
	if b.iconFiles("00000000000000aa") != 0 {
		t.Error("the icon of a missing site was kept")
	}
}

func TestQRPage(t *testing.T) {
	b := loggedIn(t)
	b.goesTo(b.upload("/sites", "a.html", []byte("x"), "name", "One", "alias", "my-site"), "/sites/.+")
	base := "/sites/" + b.sites()[0].ID
	chosen := func(path string) string {
		t.Helper()
		w := b.get(base + path)
		b.shows(w, 200, "QR code for share.example.com/s/my-site")
		m := regexp.MustCompile(`aria-current="true">([^<]+)<`).FindStringSubmatch(w.Body.String())
		if m == nil {
			t.Fatal("no choice is marked")
		}
		return m[1]
	}
	for path, want := range map[string]string{"/qr": "StaticShare", "/qr?icon=site": "StaticShare", "/qr?icon=none": "None", "/qr?icon=x": "StaticShare"} {
		if got := chosen(path); got != want {
			t.Errorf("%s: %s is chosen, want %s", path, got, want)
		}
	}
	b.shows(b.get(base+"/qr"), 200, "Add an icon")
	b.goesTo(b.icon(base, "own", pngFile(64)), ".+")
	for path, want := range map[string]string{"/qr": "Site icon", "/qr?icon=app": "StaticShare", "/qr?icon=none": "None"} {
		if got := chosen(path); got != want {
			t.Errorf("with an icon, %s: %s is chosen, want %s", path, got, want)
		}
	}
	if strings.Contains(b.get(base+"/qr?icon=none").Body.String(), "data-mark") {
		t.Error("an icon is shown without being chosen")
	}
	b.goesTo(b.post(base+"/settings", "change", "off"), ".+")
	b.goesTo(b.get(base+"/qr"), base)
}

func TestQRCode(t *testing.T) {
	for _, length := range []int{24, 44, 58, 59, 74, 75, 110} {
		link := "https://a.example/s/" + strings.Repeat("a", length-20)
		plain, err := newQR(link, false)
		if err != nil {
			t.Fatal(err)
		}
		marked, err := newQR(link, true)
		if err != nil {
			t.Fatal(err)
		}
		if plain.MarkSize != 0 || marked.Size <= plain.Size-1 {
			t.Errorf("%s: sizes %d and %d", link, plain.Size, marked.Size)
		}
		if side := marked.Size - 2*quietZone; length <= 74 && side > 41 {
			t.Errorf("%d characters: the icon is over a mark that scanners use (%d)", length, side)
		}
		// The correction recovers 25% or more of the code. Stay far below that.
		side := float64(marked.Size - 2*quietZone)
		if part := (marked.MarkSize + 1.5) * (marked.MarkSize + 1.5) / (side * side); part > 0.09 {
			t.Errorf("%s: the icon covers %.0f%%", link, part*100)
		}
		if middle := marked.MarkAt + marked.MarkSize/2; middle != float64(marked.Size)/2 {
			t.Errorf("%s: the icon is not in the middle", link)
		}
	}
}

// TestIconAfterInterruption covers what a crash or a damaged file can leave.
func TestIconAfterInterruption(t *testing.T) {
	b := loggedIn(t)
	withIcon := func(side int) []byte {
		return zipOf(t, file{name: "index.html", text: "x"}, file{name: "favicon.png", text: string(pngFile(side))})
	}
	b.goesTo(b.upload("/sites", "a.zip", withIcon(64)), "/sites/.+")
	id := b.sites()[0].ID
	dir := filepath.Join(b.dir, "admin", "icons", id)
	b.goesTo(b.icon("/sites/"+id, "own", pngFile(100)), ".+")
	before := b.h.icons.get(id)

	// New files went live, but the app stopped before it looked for their icon.
	old, err := os.ReadFile(filepath.Join(dir, "icon.json"))
	if err != nil {
		t.Fatal(err)
	}
	b.goesTo(b.upload("/sites/"+id+"/files", "a.zip", withIcon(80)), ".+")
	if err := errors.Join(os.WriteFile(filepath.Join(dir, "icon.json"), old, 0o644),
		os.WriteFile(filepath.Join(dir, "leftover"), nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	b.restart()
	after := b.h.icons.get(id)
	if after.Found == nil || after.Found.Sum == before.Found.Sum || after.Own.Sum != before.Own.Sum || after.Choice != "own" {
		t.Errorf("state = %+v", after)
	}
	if b.iconFiles(id) != 3 {
		t.Errorf("%d files are kept", b.iconFiles(id))
	}

	// A state that cannot be read must not cost the owner's image.
	if err := os.WriteFile(filepath.Join(dir, "icon.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	b.goesTo(b.upload("/sites/"+id+"/files", "a.html", []byte("x")), ".+")
	b.restart()
	b.shows(b.get("/sites/"+id), 200)
	if _, err := os.Stat(filepath.Join(dir, before.Own.Sum)); err != nil {
		t.Errorf("the owner's image is gone: %v", err)
	}
}

func TestIconOfDeletedSite(t *testing.T) {
	b := loggedIn(t)
	b.goesTo(b.upload("/sites", "a.html", []byte("x")), "/sites/.+")
	id := b.sites()[0].ID
	b.goesTo(b.post("/sites/"+id+"/delete"), ".+")
	b.h.icons.find(id) // as if a slow request came late
	if _, err := os.Stat(filepath.Join(b.dir, "admin", "icons", id)); !os.IsNotExist(err) {
		t.Errorf("the folder is back: %v", err)
	}
}

// TestSavingKeepsLooking saves the Icon page of a site without an icon as it is. New files with an
// icon must still bring it.
func TestSavingKeepsLooking(t *testing.T) {
	b := loggedIn(t)
	b.goesTo(b.upload("/sites", "a.html", []byte("x")), "/sites/.+")
	base := "/sites/" + b.sites()[0].ID
	if !regexp.MustCompile(`value="site" checked`).MatchString(b.get(base + "/icon").Body.String()) {
		t.Error("another choice is marked")
	}
	b.goesTo(b.icon(base, "site", nil), ".+")
	b.goesTo(b.upload(base+"/files", "a.zip", zipOf(t, file{name: "index.html"}, file{name: "favicon.png", text: string(pngFile(64))})), ".+")
	b.shows(b.get(base), 200, "From the site")
}
