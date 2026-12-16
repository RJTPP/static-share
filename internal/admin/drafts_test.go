package admin

import (
	"bytes"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type draftAnswer struct {
	ID, Preview string
	Files       []draftFile
}

func (b *browser) draft(site string) string {
	b.t.Helper()
	var a draftAnswer
	b.answer(b.ask("POST", "drafts", `{"site":"`+site+`"}`), &a)
	if !strings.HasPrefix(a.Preview, "https://share.example.com/p/draft-"+a.ID+".") {
		b.t.Errorf("preview = %q", a.Preview)
	}
	return "drafts/" + a.ID
}

// put sends a file's content as it is.
func (b *browser) put(path, text string) *httptest.ResponseRecorder {
	b.t.Helper()
	return b.ask("PUT", path, text)
}

func TestNewSiteFromCode(t *testing.T) {
	b := loggedIn(t)
	draft := b.draft("")
	b.says(b.ask("POST", draft+"/publish", `{"name":"A"}`), 422, "Your page is empty")
	b.says(b.put(draft+"/files/index.html", ""), 200)
	b.says(b.ask("POST", draft+"/publish", `{"name":"A"}`), 422, "Your page is empty")
	b.says(b.put(draft+"/files/index.html", `<link rel=stylesheet href="look.css"><img src="/pics/a.png">`), 200)
	b.says(b.put(draft+"/files/pics/a.png", "x"), 200)
	b.says(b.get("/api/"+draft+"/files/index.html"), 200, "look.css")
	b.says(b.get("/api/state"), 200, `"waiting":[]`) // it is not waiting for a decision

	b.says(b.ask("POST", draft+"/publish", `{"name":"A"}`), 200, `"problem"`, `"kind":"missing"`, "look.css")
	b.says(b.put(draft+"/files/look.css", "h1{}"), 200)
	b.says(b.ask("POST", draft+"/publish", `{"name":"A"}`), 200, `"kind":"root"`)
	b.says(b.ask("POST", draft+"/publish", `{"anyway":true}`), 422, "Type a name")
	b.says(b.ask("POST", draft+"/publish", `{"anyway":true,"name":"A","alias":"-"}`), 422, "3 to 40")
	var a siteAnswer
	b.answer(b.ask("POST", draft+"/publish", `{"anyway":true,"name":"A","alias":"code","gate":{"kind":"password","secret":"x"}}`), &a)
	if a.Site.Alias != "code" || a.Site.Gate == nil || a.Site.Count != 3 || b.drafts() != 0 {
		t.Errorf("site = %+v, %d drafts left", a.Site, b.drafts())
	}
	b.says(b.ask("POST", draft+"/publish", `{"anyway":true,"name":"A"}`), 404) // a double click
}

func TestEditSite(t *testing.T) {
	b := loggedIn(t)
	site := b.create("a.zip", zipOf(t, file{name: "index.html", text: "old"}, file{name: "a/b/c.txt", text: "c"}, file{name: "big.txt", text: "same"}), `{"name":"One"}`).Site
	draft := b.draft(site.ID)

	// Changing the draft must not reach the live site, although they share files on the disk.
	b.says(b.put(draft+"/files/index.html", "new"), 200)
	b.says(b.ask("DELETE", draft+"/files/a/b/c.txt", ""), 200)
	b.says(b.ask("DELETE", draft+"/files/a/b/c.txt", ""), 404)
	if b.file(site.ID, "index.html") != "old" || b.file(site.ID, "a/b/c.txt") != "c" {
		t.Error("the live site changed")
	}
	b.says(b.put(draft+"/files/a", "now a file"), 200) // its folder went with the last file
	b.says(b.ask("DELETE", draft+"/files/index.html", ""), 422, "first page")

	var a siteAnswer
	b.answer(b.ask("POST", draft+"/publish", `{}`), &a)
	if a.Site.Token != site.Token || b.file(site.ID, "index.html") != "new" || b.file(site.ID, "a") != "now a file" || b.file(site.ID, "big.txt") != "same" {
		t.Errorf("site = %+v", a.Site)
	}
	b.says(b.ask("POST", "sites/"+site.ID+"/undo", `{"version":"`+a.Site.Version+`"}`), 200)
	if b.file(site.ID, "index.html") != "old" || b.file(site.ID, "a/b/c.txt") != "c" {
		t.Error("the undo did not bring the files back")
	}

	// A draft is not published over files that are newer than it.
	draft = b.draft(site.ID)
	b.says(b.put(draft+"/files/index.html", "from the draft"), 200)
	b.says(b.form("sites/"+site.ID+"/files", "file", "a.html", []byte("newer")), 200)
	b.says(b.ask("POST", draft+"/publish", `{"anyway":true}`), 200, `"kind":"newer"`)
	if got := b.file(site.ID, "index.html"); got != "newer" {
		t.Errorf("index.html = %s", got)
	}
	b.says(b.get("/api/"+draft+"/files/index.html"), 200, "from the draft") // the work is not lost
	b.answer(b.ask("POST", draft+"/publish", `{"replace":true}`), &a)
	if got := b.file(site.ID, "index.html"); got != "from the draft" {
		t.Errorf("index.html = %s", got)
	}
	b.says(b.ask("POST", "sites/"+site.ID+"/undo", `{"version":"`+a.Site.Version+`"}`), 200)
	if got := b.file(site.ID, "index.html"); got != "newer" {
		t.Errorf("after the undo: %s", got)
	}
	b.says(b.ask("POST", "drafts", `{"site":"0000000000000000"}`), 404)
	if b.drafts() != 0 {
		t.Errorf("%d drafts left", b.drafts())
	}
}

func TestDraftNamesAndLimits(t *testing.T) {
	b := loggedIn(t)
	draft := b.draft("")
	for _, name := range []string{"..%2Fx.html", "a%2F..%2F..%2Fx", ".env", "a/.git/x", "a%5Cb.html", "a%00.html", "x/" + strings.Repeat("y/", 25) + "z"} {
		for _, method := range []string{"PUT", "GET", "DELETE"} {
			if w := b.ask(method, draft+"/files/"+name, "x"); w.Code != 422 && w.Code != 404 {
				t.Errorf("%s %s: %d", method, name, w.Code)
			}
		}
	}
	b.says(b.put(draft+"/files/a.txt", "x"), 200)
	b.says(b.put(draft+"/files/a.txt/b.txt", "x"), 422, "clashes")
	b.says(b.put(draft+"/files/d/e.txt", "x"), 200)
	b.says(b.put(draft+"/files/d", "x"), 422, "clashes")
	b.says(b.put(draft+"/files/"+strings.Repeat("n", 300)+".txt", "x"), 422, "clashes")
	b.says(b.put(draft+"/files/large.bin", string(bytes.Repeat([]byte("x"), 3<<20))), 422, "too large")
	b.says(b.put(draft+"/files/cafe%CC%81.txt", "x"), 200) // an accent as two characters, as a Mac writes it
	b.says(b.get("/api/"+draft+"/files/caf%C3%A9.txt"), 200)

	w := b.get("/api/" + draft + "/files/a.txt")
	if policy := w.Header().Get("Content-Security-Policy"); policy != "default-src 'none'; sandbox" || w.Header().Get("Content-Type") != "application/octet-stream" {
		t.Errorf("policy = %q, type = %q", policy, w.Header().Get("Content-Type"))
	}
	// An upload is not a draft, so its files cannot be changed here.
	up := b.upload("a.html", []byte("x"))
	b.says(b.put("drafts/"+up+"/files/index.html", "y"), 404)
	entries, _ := os.ReadDir(filepath.Join(b.dir, "admin", "uploads"))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "part-") {
			t.Errorf("%s was left behind", e.Name())
		}
	}
}

// TestOldDraftInUse checks that a draft which is still being changed is not cleared up.
func TestOldDraftInUse(t *testing.T) {
	b := loggedIn(t)
	draft := b.draft("")
	id := strings.TrimPrefix(draft, "drafts/")
	up, err := b.h.uploads.get(id)
	if err != nil {
		t.Fatal(err)
	}
	up.CreatedAt = up.CreatedAt.Add(-uploadLife + time.Minute)
	if err := b.h.uploads.write(up); err != nil {
		t.Fatal(err)
	}
	b.says(b.put(draft+"/files/index.html", "x"), 200)
	up, err = b.h.uploads.get(id)
	if err != nil || time.Since(up.CreatedAt) > time.Minute {
		t.Errorf("the draft is %v old: %v", time.Since(up.CreatedAt), err)
	}
}

func TestDraftFolders(t *testing.T) {
	b := loggedIn(t)
	draft := b.draft("")
	root := filepath.Join(b.dir, "shares", draft, "files")
	for i := range maxFiles / 2 {
		dir := filepath.Join(root, strconv.Itoa(i), "x")
		if err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, "a"), nil, 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	b.says(b.put(draft+"/files/one/more/a.txt", "x"), 422, "folders")
	b.says(b.put(draft+"/files/1/x/b.txt", "x"), 200)
}

// TestCleanUpDuringSave checks that the decision to remove a draft is made under the lock.
func TestCleanUpDuringSave(t *testing.T) {
	b := loggedIn(t)
	draft := b.draft("")
	up, err := b.h.uploads.get(strings.TrimPrefix(draft, "drafts/"))
	if err != nil {
		t.Fatal(err)
	}
	up.CreatedAt = up.CreatedAt.Add(-uploadLife - time.Minute)
	if err := b.h.uploads.write(up); err != nil {
		t.Fatal(err)
	}
	b.h.uploads.mu.Lock() // a save is going on
	done := make(chan bool)
	go func() { b.h.Tidy(); close(done) }()
	time.Sleep(50 * time.Millisecond)
	up.CreatedAt = time.Now()
	if err := b.h.uploads.write(up); err != nil {
		t.Fatal(err)
	}
	b.h.uploads.mu.Unlock()
	<-done
	b.says(b.put(draft+"/files/index.html", "x"), 200)
}
