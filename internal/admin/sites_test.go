package admin

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"static-share/internal/auth"
	"static-share/internal/store"
)

func TestCreateSite(t *testing.T) {
	b := loggedIn(t)
	one := b.create("Birthday.html", []byte("<p>hi"), `{"name":" My\nsite ","alias":"My Project"}`).Site
	if one.Name != "My site" || one.Link != "https://share.example.com/s/my-project" || one.Count != 1 || one.Size != 5 || !one.Live {
		t.Errorf("site = %+v", one)
	}
	two := b.create("Second site.zip", zipOf(t, file{name: "index.html", text: "x"}, file{name: "a.txt", text: "yz"}), `{"name":" "}`).Site
	if two.Name != "Second site" || two.Link != "https://share.example.com/s/"+two.Token+"/" || two.Count != 2 || two.Size != 3 {
		t.Errorf("site = %+v", two)
	}
	b.says(b.get("/api/sites/"+two.ID+"/files"), 200, `{"path":"a.txt","size":2}`, `{"path":"index.html","size":1}`)
	if b.drafts() != 0 {
		t.Error("an upload was left behind")
	}

	b.says(b.form("uploads", "file", "", nil), 422, "Choose a file first")
	b.says(b.form("uploads", "file", "a.pdf", []byte("x")), 422, "Choose a ZIP file")
	b.says(b.form("uploads", "file", "a.html", nil), 422, "empty")
	b.says(b.form("uploads", "file", "a.html", bytes.Repeat([]byte("x"), 3<<20)), 422, "too large. The limit is 1 MB")
	if b.drafts() != 0 {
		t.Error("a refused upload left something behind")
	}

	// A mistake in the details keeps the upload, so the owner can correct it.
	up := b.upload("a.html", []byte("x"))
	b.says(b.ask("POST", "uploads/"+up+"/publish", `{"name":"X","alias":"no/slash"}`), 422, "3 to 40 letters")
	b.says(b.ask("POST", "uploads/"+up+"/publish", `{"name":"X","alias":"my-project"}`), 422, "“My site” uses this link")
	b.says(b.ask("POST", "uploads/"+up+"/publish", `{"name":"X","alias":"other"}`), 200)
	if len(b.sites()) != 3 {
		t.Error("want three sites")
	}
}

// TestUnfinishedUpload checks that an upload is not offered before its details were sent.
func TestUnfinishedUpload(t *testing.T) {
	b := loggedIn(t)
	up := b.upload("a.zip", problemZip(t))
	b.says(b.get("/api/state"), 200, `"waiting":[]`)
	b.says(b.ask("POST", "uploads/"+up+"/publish", `{"anyway":true}`), 422) // it has no name yet
	b.says(b.ask("DELETE", "uploads/"+up, ""), 200)
	b.says(b.ask("DELETE", "uploads/"+up, ""), 404)
	if b.drafts() != 0 || len(b.sites()) != 0 {
		t.Error("something was left behind")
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
	r := httptest.NewRequest("POST", address+"/api/uploads", io.MultiReader(&body))
	r.ContentLength = -1
	r.Header.Set("Content-Type", m.FormDataContentType())
	r.Header.Set("Origin", address)
	b.says(b.send(r), 422, "too large")
	if b.drafts() != 0 {
		t.Error("the upload was left behind")
	}
}

func problemZip(t *testing.T) []byte {
	return zipOf(t, file{name: "index.html", text: `<img src="/a.png"><img src="/gone.png">`}, file{name: "a.png"})
}

func TestFixAndPublish(t *testing.T) {
	b := loggedIn(t)
	up := b.create("a.zip", problemZip(t), `{"name":"Site","alias":"my-site"}`).Upload
	var v uploadJSON
	b.answer(b.get("/api/uploads/"+up), &v)
	if v.Name != "Site" || v.Fixed || len(v.Fixable) != 1 || len(v.Missing) != 1 || v.Missing[0].Link != "/gone.png" || !strings.Contains(v.ForAI, "Files in the ZIP: a.png, index.html") {
		t.Errorf("upload = %+v", v)
	}
	if len(b.sites()) != 0 {
		t.Fatal("the site is already live")
	}
	b.says(b.get("/api/state"), 200, `"waiting":[{"id":"`+up+`"`, `"problems":2`)
	b.answer(b.ask("POST", "uploads/"+up+"/fix", ""), &v)
	if !v.Fixed || v.Changed != 1 || len(v.Fixable) != 0 || len(v.Missing) != 1 {
		t.Errorf("after the fix: %+v", v)
	}
	b.says(b.ask("POST", "uploads/"+up+"/publish", `{}`), 200, `{"upload":"`+up+`"}`) // something is still missing
	b.says(b.ask("POST", "uploads/"+up+"/publish", `{"anyway":true}`), 200, `"site"`)
	b.says(b.ask("POST", "uploads/"+up+"/publish", `{"anyway":true}`), 404) // a double click
	sites := b.sites()
	if len(sites) != 1 || sites[0].Alias != "my-site" {
		t.Fatalf("sites = %+v", sites)
	}
	if got := b.file(sites[0].ID, "index.html"); got != `<img src="a.png"><img src="/gone.png">` {
		t.Errorf("index.html = %s", got)
	}
}

func TestPublishAnyway(t *testing.T) {
	b := loggedIn(t)
	up := b.create("a.zip", problemZip(t), `{"name":""}`).Upload
	b.says(b.ask("POST", "uploads/"+up+"/publish", `{"anyway":true}`), 200)
	if got := b.file(b.sites()[0].ID, "index.html"); !strings.Contains(got, `"/a.png"`) {
		t.Errorf("the file was changed: %s", got)
	}
}

func TestAIDetailsHoldNoLink(t *testing.T) {
	b := loggedIn(t)
	b.create("a.zip", problemZip(t), `{"name":"Secret name","alias":"secret-alias"}`)
	text := b.h.uploads.waiting()[0].Report.ForAI()
	for _, secret := range []string{"Secret name", "secret-alias", "share.example.com"} {
		if strings.Contains(text, secret) {
			t.Errorf("the text holds %q", secret)
		}
	}
}

func TestReplace(t *testing.T) {
	b := loggedIn(t)
	site := b.create("a.html", []byte("first"), `{"name":"One"}`).Site
	files := "sites/" + site.ID + "/files"

	b.says(b.form(files, "file", "a.zip", []byte("broken")), 422, "damaged")
	var a siteAnswer
	b.answer(b.form(files, "file", "a.zip", problemZip(t)), &a)
	if got := b.file(site.ID, "index.html"); got != "first" {
		t.Errorf("the old files are not live any more: %s", got)
	}
	b.says(b.ask("DELETE", "uploads/"+a.Upload, ""), 200)
	b.answer(b.form(files, "file", "a.html", []byte("second")), &a)
	if b.file(site.ID, "index.html") != "second" || a.Site.Token != site.Token || a.Site.Size != 6 {
		t.Errorf("site = %+v", a.Site)
	}
	b.says(b.form("sites/0000000000000000/files", "file", "a.html", []byte("x")), 404)
}

func TestRecheck(t *testing.T) {
	b := loggedIn(t)
	id := b.create("a.html", []byte("fine"), `{"name":"One"}`).Site.ID
	b.says(b.ask("POST", "sites/"+id+"/check", ""), 200, "{}")

	withProblems := func() {
		t.Helper()
		var a siteAnswer
		b.answer(b.form("sites/"+id+"/files", "file", "a.zip", problemZip(t)), &a)
		b.says(b.ask("POST", "uploads/"+a.Upload+"/publish", `{"anyway":true}`), 200)
	}
	check := func() string {
		t.Helper()
		var a siteAnswer
		b.answer(b.ask("POST", "sites/"+id+"/check", ""), &a)
		return "uploads/" + a.Upload
	}
	withProblems()
	up := check()
	b.says(b.get("/api/"+up), 200, `"siteId":"`+id+`"`)
	b.says(b.ask("POST", up+"/fix", ""), 200)
	b.says(b.ask("POST", up+"/publish", `{"anyway":true}`), 200)
	if got := b.file(id, "index.html"); !strings.Contains(got, `"a.png"`) {
		t.Errorf("index.html = %s", got)
	}

	// A fix made from older files must not undo a newer upload.
	withProblems()
	up = check()
	b.says(b.ask("POST", up+"/fix", ""), 200)
	b.says(b.form("sites/"+id+"/files", "file", "a.html", []byte("newer")), 200)
	b.says(b.ask("POST", up+"/publish", `{"anyway":true}`), 422, "Check the site again")
	if got := b.file(id, "index.html"); got != "newer" {
		t.Errorf("index.html = %s", got)
	}
}

func TestSiteSettings(t *testing.T) {
	b := loggedIn(t)
	one := b.site("One")
	two := b.create("a.html", []byte("x"), `{"name":"Two","alias":"christmas"}`).Site
	path := "sites/" + one.ID

	b.says(b.ask("PATCH", path, `{"name":"<b>New</b>"}`), 200, `"name":"\u003cb\u003eNew`)
	b.says(b.ask("PATCH", path, `{"name":" "}`), 422, "Type a name")
	b.says(b.ask("PATCH", path, `{`), 422, "not understood")

	b.says(b.ask("PATCH", path, `{"alias":"-"}`), 422, "3 to 40 letters")
	b.says(b.ask("PATCH", path, `{"alias":"Christmas"}`), 409, "“Two” uses this link", `"id":"`+two.ID+`"`, `"alias":"christmas"`)
	if b.stored(one.ID).Alias != "" {
		t.Error("the alias moved without asking")
	}
	b.says(b.ask("PATCH", path, `{"alias":"christmas","moveFrom":"`+two.ID+`"}`), 200, "/s/christmas")
	if b.stored(one.ID).Alias != "christmas" || b.stored(two.ID).Alias != "" {
		t.Error("the alias did not move")
	}

	b.says(b.ask("PATCH", path, `{"live":false}`), 200, `"live":false`)
	b.says(b.ask("PATCH", path, `{"live":true}`), 200, `"live":true`)

	b.says(b.ask("POST", path+"/new-link", `{}`), 200)
	if c := b.stored(one.ID); c.Token == one.Token || c.Alias != "christmas" {
		t.Errorf("site = %+v", c)
	}
	b.says(b.ask("POST", path+"/new-link", `{"dropAlias":true}`), 200, `"alias":""`)

	b.says(b.ask("DELETE", path, ""), 200)
	b.says(b.ask("PATCH", path, `{"name":"x"}`), 404)
	b.says(b.ask("DELETE", path, ""), 404)
	if len(b.sites()) != 1 {
		t.Error("want one site left")
	}
}

// TestExactGate checks that capitals count in a password, and in an answer if the owner wants that.
func TestExactGate(t *testing.T) {
	b := loggedIn(t)
	var a siteAnswer
	up := "uploads/" + b.upload("a.html", []byte("x")) + "/publish"
	b.answer(b.ask("POST", up, `{"name":"A","gate":{"kind":"password","secret":" PineCone "}}`), &a)
	id := a.Site.ID
	check := func(answer string, exact bool) {
		t.Helper()
		g := b.stored(id).Gate
		if ok, err := auth.Verify(answer, g.AnswerHash); !ok || err != nil || g.Exact != exact {
			t.Errorf("%q does not match, or exact is %v: %v", answer, g.Exact, err)
		}
	}
	check("PineCone", true)
	b.says(b.ask("PATCH", "sites/"+id, `{"gate":{"kind":"password","from":"Mira"}}`), 200)
	check("PineCone", true)

	ask := func(more string) *httptest.ResponseRecorder {
		return b.ask("PATCH", "sites/"+id, `{"gate":{"kind":"question","question":"Where?"`+more+`}}`)
	}
	b.says(ask(`,"secret":"Rome"`), 200)
	check("rome", false)
	b.says(ask(`,"exact":true`), 422, "Type the answer again")
	check("rome", false)
	b.says(ask(`,"exact":true,"secret":"Rome"`), 200, `"exact":true`)
	check("Rome", true)
	b.says(ask(`,"exact":true`), 200)
	check("Rome", true)
	b.says(ask(``), 422, "Type the answer again")

	// A password of an older version goes on as it was until it is typed again.
	hash, err := auth.Hash("rosebud")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.h.sites.SetGate(id, &store.Gate{Prompt: store.PasswordPrompt, AnswerHash: hash}); err != nil {
		t.Fatal(err)
	}
	b.says(b.ask("PATCH", "sites/"+id, `{"gate":{"kind":"password","from":"Jun"}}`), 200)
	check("rosebud", false)
	b.says(b.ask("PATCH", "sites/"+id, `{"gate":{"kind":"password","secret":"Rosebud"}}`), 200)
	check("Rosebud", true)
}

func TestGateSettings(t *testing.T) {
	b := loggedIn(t)
	up := "uploads/" + b.upload("a.html", []byte("x")) + "/publish"
	b.says(b.ask("POST", up, `{"name":"A","gate":{"kind":"password"}}`), 422, "Type the password")
	b.says(b.ask("POST", up, `{"name":"A","gate":{"kind":"question","secret":"x"}}`), 422, "Type a question")
	b.says(b.ask("POST", up, `{"name":"A","gate":{"kind":"question","question":"Where?"}}`), 422, "Type the answer")
	b.says(b.ask("POST", up, `{"name":"A","gate":{"kind":"somebody","secret":"x"}}`), 422)
	b.says(b.ask("POST", up, `{"name":"A","gate":{"kind":"password","secret":"`+strings.Repeat("x", 201)+`"}}`), 422, "at most 200")
	var a siteAnswer
	b.answer(b.ask("POST", up, `{"name":"A","gate":{"kind":"question","question":"Where did\nwe meet?","secret":" The PARK ","from":" Mira "}}`), &a)
	if a.Site.Gate == nil || *a.Site.Gate != (gateJSON{Kind: "question", Question: "Where did we meet?", From: "Mira"}) {
		t.Fatalf("gate = %+v", a.Site.Gate)
	}
	id := a.Site.ID
	before := b.stored(id)
	if ok, err := auth.Verify("the park", before.Gate.AnswerHash); !ok || err != nil {
		t.Errorf("the answer does not match: %v", err)
	}

	// Without a new answer the old one stays. Only a new name does not end earlier unlocks.
	b.says(b.ask("PATCH", "sites/"+id, `{"gate":{"kind":"question","question":"Where did we meet?","from":"Jun"}}`), 200, "Jun")
	after := b.stored(id)
	if after.Gate.AnswerHash != before.Gate.AnswerHash || !bytes.Equal(after.UnlockKey, before.UnlockKey) {
		t.Error("changing the sender changed more than that")
	}
	b.says(b.ask("PATCH", "sites/"+id, `{"gate":{"kind":"question","question":"Where?"}}`), 200)
	if c := b.stored(id); c.Gate.AnswerHash != before.Gate.AnswerHash || bytes.Equal(c.UnlockKey, before.UnlockKey) {
		t.Error("a new question must keep the answer and end earlier unlocks")
	}
	b.says(b.ask("PATCH", "sites/"+id, `{"gate":{"kind":"password"}}`), 422, "Type the password") // the answer is not a password
	b.says(b.ask("PATCH", "sites/"+id, `{"gate":{"kind":"password","secret":"Rosebud"}}`), 200, `"kind":"password"`)
	if text := b.get("/api/state").Body.String(); strings.Contains(strings.ToLower(text), "rosebud") || strings.Contains(text, "scrypt") {
		t.Error("the answer holds the password")
	}
	b.says(b.ask("PATCH", "sites/"+id, `{"name":"B"}`), 200, `"kind":"password"`)
	b.says(b.ask("PATCH", "sites/"+id, `{"gate":null}`), 200, `"gate":null`)
	if b.stored(id).Gate != nil {
		t.Error("the gate was not removed")
	}

	// The gate chosen with an upload must survive the Check page.
	check := b.create("a.zip", problemZip(t), `{"name":"Second","gate":{"kind":"password","secret":"x"}}`).Upload
	b.answer(b.ask("POST", "uploads/"+check+"/publish", `{"anyway":true}`), &a)
	if a.Site.Gate == nil {
		t.Error("the site went live without its gate")
	}
}

func TestUploadsAreCleared(t *testing.T) {
	b := loggedIn(t)
	old := b.create("a.zip", problemZip(t), `{"name":"Old"}`).Upload
	fresh := b.create("a.zip", problemZip(t), `{"name":"Fresh"}`).Upload
	if err := os.MkdirAll(filepath.Join(b.dir, "shares", "drafts", "00000000000000aa", "files"), 0o755); err != nil {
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
	b.h.Tidy()
	if b.drafts() != 2 {
		t.Errorf("%d uploads left, want the fresh one and the unfinished one", b.drafts())
	}
	b.restart()
	if b.drafts() != 1 {
		t.Errorf("%d uploads left after a restart, want the fresh one", b.drafts())
	}
	b.says(b.get("/api/uploads/"+fresh), 200)
}

// TestFailedFix checks that a fix which stops halfway changes nothing.
func TestFailedFix(t *testing.T) {
	b := loggedIn(t)
	up := b.create("a.zip", zipOf(t, file{name: "index.html", text: `<img src="/a.png">`},
		file{name: "index.html.tmp", text: "mine"}, file{name: "sub/b.html", text: `<img src="/a.png">`}, file{name: "a.png"}), `{"name":"A"}`).Upload
	draft := filepath.Join(b.dir, "shares", "drafts", up)
	if err := os.Chmod(filepath.Join(draft, "files", "sub", "b.html"), 0); err != nil {
		t.Fatal(err)
	}
	b.says(b.ask("POST", "uploads/"+up+"/fix", ""), 500, "Nothing was changed")
	b.restart()
	if _, err := os.Stat(filepath.Join(draft, "fixed")); !os.IsNotExist(err) {
		t.Error("the stopped fix left files behind")
	}
	if err := os.Chmod(filepath.Join(draft, "files", "sub", "b.html"), 0o644); err != nil {
		t.Fatal(err)
	}
	if text, _ := os.ReadFile(filepath.Join(draft, "files", "index.html")); string(text) != `<img src="/a.png">` {
		t.Errorf("index.html = %s", text)
	}
	b.says(b.ask("POST", "uploads/"+up+"/fix", ""), 200, `"fixed":true`)
	b.says(b.ask("POST", "uploads/"+up+"/publish", `{}`), 200, `"site"`)
	id := b.sites()[0].ID
	if b.file(id, "index.html") != `<img src="a.png">` || b.file(id, "sub/b.html") != `<img src="../a.png">` || b.file(id, "index.html.tmp") != "mine" {
		t.Error("the files are not what the fix should leave")
	}
}

// TestUploadWithoutFiles is what a crash during publishing can leave.
func TestUploadWithoutFiles(t *testing.T) {
	b := loggedIn(t)
	up := b.create("a.zip", problemZip(t), `{"name":"A"}`).Upload
	if err := os.RemoveAll(filepath.Join(b.dir, "shares", "drafts", up, "files")); err != nil {
		t.Fatal(err)
	}
	b.says(b.get("/api/state"), 200, `"waiting":[]`)
	b.restart()
	if b.drafts() != 0 {
		t.Error("the upload was kept after a restart")
	}
}

func TestUnreadableUploadIsKept(t *testing.T) {
	b := loggedIn(t)
	up := b.create("a.zip", problemZip(t), `{"name":"A"}`).Upload
	name := filepath.Join(b.dir, "admin", "uploads", up+".json")
	if err := os.Chmod(name, 0); err != nil {
		t.Fatal(err)
	}
	b.restart()
	if err := os.Chmod(name, 0o644); err != nil {
		t.Fatal(err)
	}
	b.says(b.get("/api/uploads/"+up), 200)
}

func TestTile(t *testing.T) {
	for name, want := range map[string]string{"portfolio": "P", "  (2026) trip": "2", "\u00e9t\u00e9": "\u00c9", "\u3053\u3093": "\u3053", "!!!": "\u2022", "": "\u2022"} {
		if letter, tone := tile(name, "00112233445566aa"); letter != want || tone < 0 || tone >= tones {
			t.Errorf("%q: %q, %d", name, letter, tone)
		}
	}
}

func TestUndoReplace(t *testing.T) {
	b := loggedIn(t)
	site := b.create("a.zip", withIcon(t, 64), `{"name":"One"}`).Site
	var a siteAnswer
	b.answer(b.form("sites/"+site.ID+"/files", "file", "a.html", []byte("second")), &a)
	if a.Site.Icon.Found != nil || a.Site.Version == site.Version {
		t.Errorf("site = %+v", a.Site)
	}
	b.says(b.ask("POST", "sites/"+site.ID+"/undo", `{"version":"`+site.Version+`"}`), 422, "too late")
	b.answer(b.ask("POST", "sites/"+site.ID+"/undo", `{"version":"`+a.Site.Version+`"}`), &a)
	if b.file(site.ID, "index.html") != "x" || a.Site.Icon.Found == nil || a.Site.Version != site.Version || a.Site.Count != 2 {
		t.Errorf("after the undo: %+v", a.Site)
	}
}

func TestDownload(t *testing.T) {
	b := loggedIn(t)
	id := b.create("a.zip", zipOf(t, file{name: "index.html", text: "home"}, file{name: "pics/caf\u00e9.txt", text: "photo"}), `{"name":"Mum\u2019s \"60th\" / party"}`).Site.ID
	w := b.get("/api/sites/" + id + "/download")
	if got, want := w.Header().Get("Content-Disposition"), `attachment; filename="Mum_s -60th- - party.zip"; filename*=UTF-8''Mum%E2%80%99s%20-60th-%20-%20party.zip`; w.Code != 200 || got != want {
		t.Errorf("%d, %s", w.Code, got)
	}
	// The ZIP can be uploaded again as it is.
	again := b.create("again.zip", w.Body.Bytes(), `{"name":"Again"}`).Site
	if again.Count != 2 || b.file(again.ID, "pics/caf\u00e9.txt") != "photo" {
		t.Errorf("site = %+v", again)
	}
	b.says(b.get("/api/sites/0000000000000000/download"), 404)
}

func TestPreviewAddresses(t *testing.T) {
	b := loggedIn(t)
	site := b.site("One")
	if !strings.HasPrefix(site.Preview, "https://share.example.com/p/site-"+site.ID+".") {
		t.Errorf("preview = %q", site.Preview)
	}
	b.says(b.form("uploads", "file", "a.html", []byte("x")), 200, `"preview":"https://share.example.com/p/draft-`)
}

// TestWaitingReplacementIsOlder covers two tabs: a replacement that waits on the Check page must not
// go over files that were published meanwhile.
func TestWaitingReplacementIsOlder(t *testing.T) {
	b := loggedIn(t)
	id := b.site("One").ID
	var a siteAnswer
	b.answer(b.form("sites/"+id+"/files", "file", "a.zip", problemZip(t)), &a)
	b.says(b.form("sites/"+id+"/files", "file", "a.html", []byte("newer")), 200)
	b.says(b.ask("POST", "uploads/"+a.Upload+"/publish", `{"anyway":true}`), 422, "got new files")
	if got := b.file(id, "index.html"); got != "newer" {
		t.Errorf("index.html = %s", got)
	}
}

func TestNewRound(t *testing.T) {
	b := loggedIn(t)
	site := b.site("A").ID
	before := b.stored(site)
	b.says(b.ask("POST", "sites/"+site+"/new-round", ""), 200, `"site"`)
	if after := b.stored(site); after.Round != before.Round+1 || !bytes.Equal(after.UnlockKey, before.UnlockKey) {
		t.Errorf("round %d, then %d", before.Round, after.Round)
	}
	b.says(b.ask("POST", "sites/0123456789abcdef/new-round", ""), 404)
}
