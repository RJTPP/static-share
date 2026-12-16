package check

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func site(t *testing.T, files map[string]string) *os.Root {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root
}

func fix(t *testing.T, root *os.Root) []Change {
	t.Helper()
	changes, err := Fix(root, func(name string, data []byte) error { return root.WriteFile(name, data, 0o644) })
	if err != nil {
		t.Fatal(err)
	}
	return changes
}

func read(t *testing.T, root *os.Root, name string) string {
	t.Helper()
	b, err := root.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// assets are the files that the pages below link to.
func with(name, text string) map[string]string {
	return map[string]string{
		"a.png": "", "b.png": "", "pics/c d.png": "", "style.css": "", "app.js": "", "about.html": "",
		"pics/index.html": "", "index.html": "", name: text,
	}
}

func TestFix(t *testing.T) {
	tests := []struct{ name, file, before, after string }{
		{"image", "index.html", `<img src="/a.png">`, `<img src="a.png">`},
		{"no quotes", "index.html", `<img src=/a.png alt=x>`, `<img src=a.png alt=x>`},
		{"single quotes and odd spacing", "index.html", "<IMG\n  SRC = '/a.png' >", "<IMG\n  SRC = 'a.png' >"},
		{"nested page", "pics/x/p.html", `<img src="/a.png"><a href="/">`, `<img src="../../a.png"><a href="../../">`},
		{"home", "index.html", `<a href="/">Home</a> <a href="/#top">`, `<a href="./">Home</a> <a href="./#top">`},
		{"page without .html", "index.html", `<a href="/about?x=1#y">`, `<a href="about?x=1#y">`},
		{"folder", "index.html", `<a href="/pics/">`, `<a href="pics/">`},
		{"encoded name stays encoded", "index.html", `<img src="/pics/c%20d.png?a=1&amp;b=2">`, `<img src="pics/c%20d.png?a=1&amp;b=2">`},
		{"srcset", "index.html", `<img srcset="/a.png 1x, /b.png 2x,/a.png 3x">`, `<img srcset="a.png 1x, b.png 2x,a.png 3x">`},
		{"style element", "index.html", `<style>p{background:url(/a.png)}</style>`, `<style>p{background:url(a.png)}</style>`},
		{"style attribute", "index.html", `<p style="background:url('/a.png')">`, `<p style="background:url('a.png')">`},
		{"style with escaped quotes", "index.html", `<p style="background:url(&quot;/a.png&quot;)">`, `<p style="background:url(&quot;a.png&quot;)">`},
		{"stylesheet", "css/x.css", `@import "/style.css"; /* url(/a.png) */ p{background:url( "/a.png" )}`,
			`@import "../style.css"; /* url(/a.png) */ p{background:url( "../a.png" )}`},
		{"base", "index.html", `<base href="/"><img src="/a.png"><img src="b.png">`, `<base href="./"><img src="a.png"><img src="b.png">`},
		{"base in a nested page", "pics/p.html", `<base href="/"><img src="/a.png">`, `<base href="../"><img src="a.png">`},

		{"relative", "index.html", `<img src="a.png"><a href="about.html#x">`, ""},
		{"other websites", "index.html", `<a href="//cdn.example/a.png"><a href="https://a.example/a.png"><a href="mailto:a@a.example">`, ""},
		{"not in the site", "index.html", `<img src="/missing.png">`, ""},
		{"inside a script", "index.html", `<script>load("/a.png")</script>`, ""},
		{"inside a comment", "index.html", `<!-- <img src="/a.png"> -->`, ""},
		{"plain text", "index.html", `<p>src="/a.png"</p>`, ""},
		{"base on another website", "index.html", `<base href="https://a.example/"><img src="/a.png">`, ""},
		{"attribute that is not a link", "index.html", `<img alt="/a.png" data-src="/a.png">`, ""},
		{"script file", "x.js", `load("/a.png")`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Text around the link must come through untouched, including odd bytes.
			const around = "\r\n\xffあ <b>x</b>\t"
			if strings.HasSuffix(tt.file, ".html") {
				tt.before += around
				if tt.after != "" {
					tt.after += around
				}
			}
			root := site(t, with(tt.file, tt.before))
			changes := fix(t, root)
			if tt.after == "" {
				tt.after = tt.before
				if len(changes) != 0 {
					t.Errorf("reported changes: %v", changes)
				}
			} else if len(changes) == 0 {
				t.Error("reported no changes")
			}
			if got := read(t, root, tt.file); got != tt.after {
				t.Errorf("got  %q\nwant %q", got, tt.after)
			}
			if again := fix(t, root); len(again) != 0 {
				t.Errorf("a second fix changed more: %v", again)
			}
		})
	}
}

func TestIntegrity(t *testing.T) {
	const sheet = `p{background:url(/a.png)}`
	root := site(t, map[string]string{
		"a.png": "", "safe.css": sheet, "locked.css": sheet,
		"index.html": `<link rel=stylesheet href="/safe.css"><link rel="alternate stylesheet" href="/locked.css" integrity="sha384-x">`,
	})
	fix(t, root)
	if read(t, root, "locked.css") != sheet {
		t.Error("a stylesheet with an integrity value was changed")
	}
	if read(t, root, "safe.css") == sheet {
		t.Error("the other stylesheet was not fixed")
	}
	r, err := Run(root)
	if err != nil || len(r.Problems) != 1 || r.Problems[0].File != "locked.css" || r.Fixable() != 0 {
		t.Errorf("report = %+v, %v", r, err)
	}
}

// TestUnreadPage has a page that is too large to read. It could protect any stylesheet.
func TestUnreadPage(t *testing.T) {
	defer func(old int64) { maxFile = old }(maxFile)
	maxFile = 100
	const sheet = `p{background:url(/a.png)}`
	root := site(t, map[string]string{
		"a.png": "", "x.css": sheet, "index.html": `<img src="/a.png">`, "big.html": strings.Repeat("x", 101),
	})
	fix(t, root)
	if read(t, root, "x.css") != sheet {
		t.Error("the stylesheet was changed")
	}
	if read(t, root, "index.html") != `<img src="a.png">` {
		t.Error("the page was not fixed")
	}
}

func TestRun(t *testing.T) {
	root := site(t, map[string]string{
		"index.html": "<!doctype html>\n<img src=\"/a.png\">\n<img src=\"/a.png\">\n<img src=\"gone.png\">\n" +
			"<script>play('/song.mp3', '/api/x', \"/a.png\")</script>",
		"a.png": "", "song.mp3": "",
		"app.js": "fetch(`/song.mp3`);x='/nothing'",
	})
	r, err := Run(root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range r.Problems {
		got = append(got, fmt.Sprintf("%s %s:%d %s %v", p.Kind, p.File, p.Line, p.Link, p.Fixable))
	}
	want := []string{
		"root index.html:2 /a.png true", "missing index.html:4 gone.png false",
		"script index.html:5 /song.mp3 false", "script index.html:5 /a.png false",
		"script app.js:1 /song.mp3 false",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if !slices.Equal(r.Files, []string{"a.png", "app.js", "index.html", "song.mp3"}) {
		t.Errorf("files = %v", r.Files)
	}
}

func TestBrokenInput(t *testing.T) {
	for _, text := range []string{
		"<", "<img", "<img src", "<img src=", "<img src='/a.png", "<img src=/", "<a href='%zz'>", "<img srcset=','>",
		"<style>@import", "<style>p{background:url(", "<p style='url(&quot;'>", "<base href=''><img src=/a.png>", "\x00\xff<\xfe",
	} {
		root := site(t, map[string]string{"index.html": text, "a.png": "", "x.css": text, "x.js": text})
		if _, err := Run(root); err != nil {
			t.Errorf("%q: %v", text, err)
		}
		fix(t, root)
	}
}

// TestLargeInput has files that once took minutes to check.
func TestLargeInput(t *testing.T) {
	var links strings.Builder
	for i := range 100_000 {
		fmt.Fprintf(&links, "<a href=gone%d>", i)
	}
	root := site(t, map[string]string{
		"srcset.html": `<img srcset="` + strings.Repeat("/gone.png 1x,", 100_000) + `">`,
		"attrs.html":  "<img" + strings.Repeat(" src=/gone.png", 100_000) + ">",
		"links.html":  links.String(),
		"late.html":   links.String() + `<img src="/a.png">`,
		"a.png":       "",
	})
	start := time.Now()
	r, err := Run(root)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("the check took %s", took)
	}
	if len(r.Problems) != maxListed+1 || r.More < 190_000 || r.Fixable() != 1 {
		t.Errorf("listed %d, more %d, fixable %d", len(r.Problems), r.More, r.Fixable())
	}
	if text := r.ForAI(); len(text) > 20_000 || !strings.Contains(text, "more like these") {
		t.Errorf("the text for AI has %d bytes", len(text))
	}
}
