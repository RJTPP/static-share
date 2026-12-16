package admin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const madeText = `{"template":{"id":"event"},"answers":{"title":"Party"},"style":"dusk"}`

// makeSite publishes a site the way the browser does it for a template.
func (b *browser) makeSite(site, page, made string) siteJSON {
	b.t.Helper()
	var d draftAnswer
	b.answer(b.ask("POST", "drafts", `{"site":"`+site+`","empty":true}`), &d)
	if len(d.Files) != 0 {
		b.t.Errorf("the draft starts with %v", d.Files)
	}
	draft := "drafts/" + d.ID
	b.says(b.put(draft+"/files/index.html", page), 200)
	b.says(b.put(draft+"/files/photos/a.jpg", "photo"), 200)
	b.says(b.put(draft+"/made", made), 200)
	var a siteAnswer
	b.answer(b.ask("POST", draft+"/publish", `{"anyway":true,"replace":true,"name":"Party"}`), &a)
	return a.Site
}

func (b *browser) madeFiles(id string) int {
	entries, _ := os.ReadDir(filepath.Join(b.dir, "admin", "made", id))
	return len(entries)
}

func TestMadeFromTemplate(t *testing.T) {
	b := loggedIn(t)
	site := b.makeSite("", "one", madeText)
	if !site.Template || b.drafts() != 0 {
		t.Errorf("site = %+v, %d drafts left", site, b.drafts())
	}
	path := "/api/sites/" + site.ID
	b.says(b.get(path+"/made"), 200, madeText)
	b.says(b.get(path+"/files/photos/a.jpg"), 200, "photo")
	b.says(b.get(path+"/files/photos/..%2F..%2Fsite.json"), 404)
	b.says(b.get(path+"/files/photos"), 404) // a folder
	if policy := b.get(path + "/files/index.html").Header().Get("Content-Security-Policy"); policy != "default-src 'none'; sandbox" {
		t.Errorf("policy = %q", policy)
	}

	// New answers belong to the new files, and an undo brings back both.
	second := b.makeSite(site.ID, "two", strings.Replace(madeText, "Party", "Dinner", 1))
	b.says(b.get(path+"/made"), 200, "Dinner")
	b.restart()
	b.says(b.ask("POST", "sites/"+site.ID+"/undo", `{"version":"`+second.Version+`"}`), 200, `"template":true`)
	b.says(b.get(path+"/made"), 200, "Party")

	// Other files make it an ordinary site, and an undo a site with answers again.
	var a siteAnswer
	b.answer(b.form("sites/"+site.ID+"/files", "file", "a.html", []byte("x")), &a)
	if a.Site.Template {
		t.Error("the new files are not from the template")
	}
	b.says(b.get(path+"/made"), 404)
	b.says(b.ask("POST", "sites/"+site.ID+"/undo", `{"version":"`+a.Site.Version+`"}`), 200, `"template":true`)
	b.says(b.form("sites/"+site.ID+"/files", "file", "a.html", []byte("x")), 200)
	b.says(b.form("sites/"+site.ID+"/files", "file", "a.html", []byte("y")), 200)
	if n := b.madeFiles(site.ID); n != 0 {
		t.Errorf("the answers of %d old versions are kept", n)
	}

	b.makeSite(site.ID, "three", madeText)
	b.says(b.ask("DELETE", "sites/"+site.ID, ""), 200)
	if b.madeFiles(site.ID) != 0 {
		t.Error("the answers outlived their site")
	}
}

func TestMadeLimits(t *testing.T) {
	b := loggedIn(t)
	draft := b.draft("")
	b.says(b.put(draft+"/made", "nonsense"), 422)
	b.says(b.put(draft+"/made", "{"+strings.Repeat(" ", maxMade)+"}"), 422, "too long")
	b.says(b.put(draft+"/made", madeText), 200)
	b.restart() // the draft and its answers are still there
	b.says(b.ask("DELETE", draft, ""), 200)
	if b.drafts() != 0 {
		t.Error("something was left behind")
	}
}

func TestListTemplates(t *testing.T) {
	b := loggedIn(t)
	b.says(b.get("/api/templates"), 200, `"shared":{"base"`, `"id":"event"`, `"id":"links"`, `"event.ics"`)
	if w := b.get("/static/x/samples/boat.svg"); w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "svg") {
		t.Errorf("example picture: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
}

// TestFramePage checks that a template is shown where it can reach nothing.
func TestFramePage(t *testing.T) {
	policy := newBrowser(t).get("/frame").Header().Get("Content-Security-Policy")
	if !strings.HasPrefix(policy, "sandbox allow-scripts; default-src 'none'") || strings.Contains(policy, "same-origin") ||
		strings.Contains(policy, "connect-src") || strings.Contains(policy, "http") || !strings.Contains(policy, "frame-ancestors 'self'") {
		t.Errorf("policy = %q", policy)
	}
	for version, want := range map[string]string{assetVersion: keep, "older": "no-store", "": "no-store"} {
		if got := newBrowser(t).get("/frame?v=" + version).Header().Get("Cache-Control"); got != want {
			t.Errorf("version %q: %q", version, got)
		}
	}
}

// TestMadeIsSavedFirst checks that a site from a template does not go live without its answers.
func TestMadeIsSavedFirst(t *testing.T) {
	b := loggedIn(t)
	site := b.makeSite("", "one", madeText)
	dir := filepath.Join(b.dir, "admin", "made", site.ID)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	var d draftAnswer
	b.answer(b.ask("POST", "drafts", `{"site":"`+site.ID+`","empty":true}`), &d)
	draft := "drafts/" + d.ID
	b.says(b.put(draft+"/files/index.html", "two"), 200)
	b.says(b.put(draft+"/made", strings.Replace(madeText, "Party", "Dinner", 1)), 200)
	b.says(b.ask("POST", draft+"/publish", `{"anyway":true}`), 500)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if b.file(site.ID, "index.html") != "one" {
		t.Error("the files went live without their answers")
	}
	b.says(b.ask("POST", draft+"/publish", `{"anyway":true}`), 200) // nothing was lost, so it works now
	b.says(b.get("/api/sites/"+site.ID+"/made"), 200, "Dinner")
}

// TestMadeFromOlderVersion checks that old answers do not replace newer files without a question.
func TestMadeFromOlderVersion(t *testing.T) {
	b := loggedIn(t)
	site := b.makeSite("", "one", madeText)
	b.makeSite(site.ID, "two", madeText) // in another tab
	var d draftAnswer
	b.answer(b.ask("POST", "drafts", `{"site":"`+site.ID+`","empty":true,"version":"`+site.Version+`"}`), &d)
	draft := "drafts/" + d.ID
	b.says(b.put(draft+"/files/index.html", "three"), 200)
	b.says(b.put(draft+"/made", madeText), 200)
	b.says(b.ask("POST", draft+"/publish", `{"anyway":true}`), 200, `"kind":"newer"`)
	if b.file(site.ID, "index.html") != "two" {
		t.Error("newer files were replaced")
	}
	b.says(b.ask("POST", draft+"/publish", `{"anyway":true,"replace":true}`), 200, `"site":`)
}
