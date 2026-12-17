package admin

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"static-share/internal/templates"
	"static-share/internal/words"
)

const (
	cardInfo = `{"name":"Recipe","about":"One dish","uses":[],"styles":[["card","Card"]],"groups":[{"name":"Basics","questions":[{"key":"title","label":"Dish","type":"text","sample":"Soup"},{"key":"photo","label":"Photo","type":"photo","sample":"pics/a.png"}]}]}`
	cardPage = `<body class="{{style}}"><h1>{{title}}</h1>{{#photo}}<img src="{{photo}}">{{/photo}}`
)

func cardZip(t *testing.T, info string, more ...file) []byte {
	return zipOf(t, append([]file{{name: "template.json", text: info}, {name: "index.html", text: cardPage}, {name: "style.css", text: ".card{}"}, {name: "pics/a.png", text: "picture"}}, more...)...)
}

type templateAnswer struct {
	templates.Template
	Pictures []string
}

func (b *browser) own() []templateAnswer {
	b.t.Helper()
	var a struct{ Templates []templateAnswer }
	b.answer(b.get("/api/templates"), &a)
	var own []templateAnswer
	for _, one := range a.Templates {
		if one.Kind == "own" {
			own = append(own, one)
		}
	}
	return own
}

func (b *browser) addTemplate(data []byte) string {
	b.t.Helper()
	var a struct{ ID string }
	b.answer(b.form("templates/upload", "file", "card.zip", data), &a)
	return a.ID
}

// templateFolders counts what is on the disk, hidden folders too.
func (b *browser) templateFolders() int {
	entries, _ := os.ReadDir(filepath.Join(b.dir, "admin", "templates"))
	return len(entries)
}

func TestOwnTemplate(t *testing.T) {
	b := loggedIn(t)
	id := b.addTemplate(cardZip(t, cardInfo, file{name: "page.js", text: "// js"}, file{name: "note.txt", text: "{{title}}"}))
	own := b.own()
	if len(own) != 1 || own[0].ID != id || own[0].Name != "Recipe" || own[0].Page != cardPage || own[0].JS != "// js" || own[0].Extra["note.txt"] != "{{title}}" ||
		len(own[0].Extra) != 1 || len(own[0].Pictures) != 1 || own[0].Pictures[0] != "pics/a.png" {
		t.Fatalf("own = %+v", own)
	}
	b.says(b.get("/api/templates/"+id+"/pictures/pics/a.png"), 200, "picture")
	for _, path := range []string{"template.json", "index.html", "pics/b.png", "..%2F..%2Fowner.json", "pics"} {
		b.says(b.get("/api/templates/"+id+"/pictures/"+path), 404)
	}

	// Two templates can have the same name. The newest comes first.
	second := b.addTemplate(cardZip(t, cardInfo))
	if own := b.own(); len(own) != 2 || own[0].ID != second {
		t.Errorf("own = %+v", own)
	}

	// The editor changes the texts. The pictures and the place in the list stay.
	b.says(b.ask("PUT", "templates/"+id, `{"name":" My recipes ","page":"<h1>{{title}}</h1>","css":".card{color:red}","js":"// js","styles":[["card","Card"]],"groups":[{"name":"B","questions":[{"key":"title","type":"text"}]}]}`), 200, id)
	b.restart()
	own = b.own()
	if own[1].Name != "My recipes" || own[1].CSS != ".card{color:red}" || own[1].JS != "// js" || len(own[1].Pictures) != 1 || own[1].Extra["note.txt"] == "" {
		t.Errorf("after the change: %+v", own[1])
	}

	// What is downloaded can be uploaded again.
	w := b.get("/api/templates/" + id + "/download")
	if w.Header().Get("Content-Disposition") != `attachment; filename="My recipes.zip"; filename*=UTF-8''My%20recipes.zip` {
		t.Errorf("name = %s", w.Header().Get("Content-Disposition"))
	}
	again := b.addTemplate(w.Body.Bytes())
	if own := b.own(); own[0].ID != again || own[0].Page != "<h1>{{title}}</h1>" || len(own[0].Pictures) != 1 {
		t.Errorf("again = %+v", own[0])
	}

	b.says(b.ask("DELETE", "templates/"+id, ""), 200)
	b.says(b.ask("DELETE", "templates/"+id, ""), 404)
	b.says(b.ask("PUT", "templates/"+id, `{"name":"x","page":"x","styles":[["a","A"]],"groups":[{"name":"B","questions":[{"key":"t","type":"text"}]}]}`), 404)
	if len(b.own()) != 2 || b.templateFolders() != 2 {
		t.Errorf("%d templates, %d folders", len(b.own()), b.templateFolders())
	}
}

func TestNewVersionOfTemplate(t *testing.T) {
	b := loggedIn(t)
	id := b.addTemplate(cardZip(t, cardInfo))
	var a struct {
		From     string
		Template templateAnswer
	}
	b.answer(b.form("templates/upload?pending", "file", "new.zip", zipOf(t, file{name: "template.json", text: strings.Replace(cardInfo, "pics/a.png", "b.png", 1)},
		file{name: "index.html", text: "new"}, file{name: "b.png", text: "other"})), &a)
	if own := b.own(); len(own) != 1 || own[0].Page != cardPage || a.Template.Page != "new" {
		t.Errorf("it is used before it is saved: %+v", own)
	}
	body, _ := json.Marshal(map[string]any{"name": "Two", "page": "newer", "styles": a.Template.Styles, "groups": a.Template.Groups, "from": a.From})
	b.says(b.ask("PUT", "templates/"+id, string(body)), 200)
	own := b.own()
	if len(own) != 1 || own[0].Page != "newer" || len(own[0].Pictures) != 1 || own[0].Pictures[0] != "b.png" || b.templateFolders() != 1 {
		t.Errorf("own = %+v, %d folders", own, b.templateFolders())
	}
	b.says(b.ask("PUT", "templates/"+id, string(body)), 404) // it was used up
	b.form("templates/upload?pending", "file", "new.zip", cardZip(t, cardInfo))
	b.restart()
	if b.templateFolders() != 1 {
		t.Error("a new version that nobody saved is still there")
	}
}

func TestCopyBuiltin(t *testing.T) {
	b := loggedIn(t)
	for _, one := range templates.Builtin {
		var a struct{ ID string }
		b.answer(b.ask("POST", "templates/"+one.ID+"/copy", `{"name":"`+one.Name+` copy"}`), &a)
		got := b.own()[0]
		if got.ID != a.ID || got.Name != one.Name+" copy" || got.Page != one.Page || got.CSS != one.CSS || got.JS != one.JS || len(got.Extra) != len(one.Extra) || len(got.Uses) != len(one.Uses) {
			t.Errorf("the copy of %s differs", one.ID)
		}
		b.says(b.get("/api/templates/"+one.ID+"/download"), 200)
		b.says(b.ask("PUT", "templates/"+one.ID, `{"name":"x","page":"x","styles":[["a","A"]],"groups":[{"name":"B","questions":[{"key":"t","type":"text"}]}]}`), 404)
		b.says(b.ask("DELETE", "templates/"+one.ID, ""), 404)
	}
	b.says(b.ask("POST", "templates/nothing/copy", `{}`), 404)
	id := b.own()[0].ID
	b.says(b.ask("POST", "templates/"+id+"/copy", `{"name":"Second"}`), 200)
	if own := b.own(); len(own) != 8 || own[0].Name != "Second" {
		t.Errorf("%d templates", len(own))
	}
}

func TestBadTemplates(t *testing.T) {
	b := loggedIn(t)
	for want, data := range map[string][]byte{
		"no template.json":      zipOf(t, file{name: "index.html", text: "x"}),
		"no index.html":         zipOf(t, file{name: "template.json", text: cardInfo}),
		"template.json has":     cardZip(t, "{"),
		"Type a name":           cardZip(t, strings.Replace(cardInfo, `"Recipe"`, `" "`, 1)),
		"isn’t a kind":          cardZip(t, strings.Replace(cardInfo, `"type":"photo"`, `"type":"film"`, 1)),
		"has no key":            cardZip(t, strings.Replace(cardInfo, `"key":"title"`, `"key":""`, 1)),
		"at least one design":   cardZip(t, strings.Replace(cardInfo, `[["card","Card"]]`, `[]`, 1)),
		"short name":            cardZip(t, strings.Replace(cardInfo, `"card"`, `"Bad Name"`, 1)),
		"not a part":            cardZip(t, strings.Replace(cardInfo, `"uses":[]`, `"uses":["x"]`, 1)),
		"group of questions":    cardZip(t, strings.Replace(cardInfo, `"groups":[{`, `"groups":[],"x":[{`, 1)),
		"added can’t be part":   cardZip(t, cardInfo, file{name: "added", text: "x"}),
		"damaged or incomplete": []byte("PK\x03\x04 broken"),
		// A name that a browser could read as another address, and texts that would keep it busy.
		"settings can’t be part":  cardZip(t, cardInfo, file{name: "%2e%2e/%2e%2e/settings", text: "{}"}),
		"photo}} is never closed": zipOf(t, file{name: "template.json", text: cardInfo}, file{name: "index.html", text: strings.Repeat("{{#photo}}", 9)}),
		"isn’t open":              cardZip(t, cardInfo, file{name: "a.txt", text: "{{/title}}"}),
		"don’t fit the page":      cardZip(t, cardInfo, file{name: "a.txt", text: "{{#a}}{{#b}}{{#c}}{{#d}}{{#e}}{{#f}}{{#g}}{{#h}}{{#i}}{{#j}}{{#k}}"}),
		"list of columns":         cardZip(t, strings.Replace(cardInfo, `"questions":[{`, `"questions":[{"key":"r","type":"rows","item":"x","cols":[{"key":"a","type":"photo"}],"sample":[null]},{`, 1)),
	} {
		b.says(b.form("templates/upload", "file", "a.zip", data), 422, want)
	}
	b.says(b.form("templates/upload", "file", "a.html", []byte("x")), 422, "Choose a ZIP file")
	b.says(b.form("templates/upload", "file", "a.zip", bytes.Repeat([]byte("x"), 3<<20)), 422, "too large")
	b.says(b.ask("POST", "templates", `{"name":"A","page":" ","styles":[["a","A"]],"groups":[{"name":"B","questions":[{"key":"t","type":"text"}]}]}`), 422, "empty")
	b.says(b.ask("POST", "templates", `{"name":"A","page":"`+strings.Repeat("x", maxTemplateText+1)+`"}`), 422, "too long")
	b.says(b.ask("POST", "templates", `{"name":"A","page":"x","from":"../../owner","styles":[["a","A"]],"groups":[{"name":"B","questions":[{"key":"t","type":"text"}]}]}`), 404)
	if len(b.own()) != 0 || b.templateFolders() != 0 {
		t.Errorf("%d templates, %d folders", len(b.own()), b.templateFolders())
	}
}

// TestDamagedTemplate checks that one broken folder does not hide the others.
func TestDamagedTemplate(t *testing.T) {
	b := loggedIn(t)
	bad, good := b.addTemplate(cardZip(t, cardInfo)), b.addTemplate(cardZip(t, cardInfo))
	if err := os.WriteFile(filepath.Join(b.dir, "admin", "templates", bad, "template.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if own := b.own(); len(own) != 1 || own[0].ID != good {
		t.Errorf("own = %+v", own)
	}
	b.says(b.ask("DELETE", "templates/"+bad, ""), 200)
}

// TestDownloadIsComplete checks the ZIP of a template that comes with the app.
func TestDownloadIsComplete(t *testing.T) {
	b := loggedIn(t)
	data := b.get("/api/templates/event/download").Body.Bytes()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range r.File {
		names[f.Name] = true
	}
	for _, want := range []string{"template.json", "index.html", "style.css", "page.js", "event.ics"} {
		if !names[want] {
			t.Errorf("%s is missing", want)
		}
	}
	b.addTemplate(data)
}

const smallSave = `{"name":"New","page":"new","styles":[["a","A"]],"groups":[{"name":"B","questions":[{"key":"t","type":"text"}]}]}`

// TestStoppedSave checks that a template is there after a change that failed or stopped halfway.
func TestStoppedSave(t *testing.T) {
	b := loggedIn(t)
	id := b.addTemplate(cardZip(t, cardInfo))
	dir := filepath.Join(b.dir, "admin", "templates")
	// Stopped between taking the old one away and putting the new one in its place.
	if err := os.Rename(filepath.Join(dir, id), filepath.Join(dir, backupTemplate+id)); err != nil {
		t.Fatal(err)
	}
	b.restart()
	if own := b.own(); len(own) != 1 || own[0].ID != id || own[0].Name != "Recipe" {
		t.Fatalf("after a stop: %+v", own)
	}
	// Stopped after that: the new one counts.
	if err := os.CopyFS(filepath.Join(dir, backupTemplate+id), os.DirFS(filepath.Join(dir, id))); err != nil {
		t.Fatal(err)
	}
	b.says(b.ask("PUT", "templates/"+id, smallSave), 200)
	b.restart()
	if own := b.own(); len(own) != 1 || own[0].Name != "New" || b.templateFolders() != 1 {
		t.Errorf("after a later stop: %+v, %d folders", own, b.templateFolders())
	}
}

// TestLargeTemplate checks that what can be uploaded can also be changed.
func TestLargeTemplate(t *testing.T) {
	b := loggedIn(t)
	long := strings.Repeat("x\n", 450<<10)
	id := b.addTemplate(cardZip(t, cardInfo, file{name: "page.js", text: long}, file{name: "more.txt", text: long}))
	body, _ := json.Marshal(map[string]any{"name": "Large", "page": long, "css": long[:len(long)-100], "styles": [][2]string{{"a", "A"}}, "groups": json.RawMessage(`[{"name":"B","questions":[{"key":"t","type":"text"}]}]`)})
	b.says(b.ask("PUT", "templates/"+id, string(body)), 200)
	b.says(b.form("templates/upload", "file", "a.zip", cardZip(t, cardInfo, file{name: "page.js", text: long}, file{name: "more.txt", text: long}, file{name: "third.txt", text: long})), 422, "too long")
}

// TestHelpExamples puts every example from the help of the editor into one template, so the help
// cannot show something that does not work.
func TestHelpExamples(t *testing.T) {
	file, err := assets.ReadFile("app/snippets.js")
	if err != nil {
		t.Fatal(err)
	}
	_, text, _ := strings.Cut(string(file), "\nexport default")
	var help map[string]map[string]string
	if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimSpace(text), ";")), &help); err != nil {
		t.Fatal(err)
	}
	for part, examples := range help {
		for name := range examples {
			if !words.Has("help."+name) || !words.Has("help."+part) {
				t.Errorf("no words for %s in %s", name, part)
			}
		}
	}
	for kind := range questionTypes {
		if !words.Has("kinds." + kind) {
			t.Errorf("the help does not explain %s", kind)
		}
	}

	q := help["questions"]
	groups := `[{"name":"All","questions":[` + strings.Join([]string{q["question"], q["choice"], q["parts"], q["asked"],
		`{"key":"photo","type":"photo"},{"key":"text","type":"long"},{"key":"steps","type":"list"}`}, ",") + `]},` + q["group"] + `]`
	var page, css strings.Builder
	for _, code := range help["page"] {
		page.WriteString(code)
	}
	for _, code := range help["style"] {
		css.WriteString(code)
	}
	body := func(page string) string {
		p, _ := json.Marshal(page)
		c, _ := json.Marshal(css.String())
		return fmt.Sprintf(`{"name":"Help","page":%s,"css":%s,%s,"groups":%s}`, p, c, q["designs"], groups)
	}
	b := loggedIn(t)
	b.says(b.ask("POST", "templates", body(page.String())), 200)
	if strings.Count(css.String(), "{") != strings.Count(css.String(), "}") {
		t.Error("a style is not closed")
	}

	// Every name in the page is the key of a question, or belongs to the list around it.
	known := map[string]bool{"line": true}
	for _, m := range regexp.MustCompile(`"key": ?"(\w+)"`).FindAllStringSubmatch(groups, -1) {
		known[m[1]] = true
	}
	for _, m := range regexp.MustCompile(`\{\{[#^/]?(\w+)`).FindAllStringSubmatch(page.String(), -1) {
		if !known[m[1]] {
			t.Errorf("no question for %s", m[1])
		}
	}
}
