package admin

import (
	"compress/gzip"
	"io"
	"io/fs"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"static-share/internal/words"
)

func TestHeadersAndStatic(t *testing.T) {
	b := newBrowser(t)
	for _, path := range []string{"/", "/settings", "/sites/x"} { // every page is the same shell
		w := b.get(path)
		policy := w.Header().Get("Content-Security-Policy")
		if w.Code != 200 || !strings.Contains(policy, "frame-ancestors 'none'") || strings.Contains(policy, "unsafe") {
			t.Errorf("%s: %d, policy %q", path, w.Code, policy)
		}
		files := regexp.MustCompile(`"(/static/[^"]+)"`).FindAllStringSubmatch(w.Body.String(), -1)
		if len(files) < 5 {
			t.Errorf("%s names %d files", path, len(files))
		}
		for _, m := range files {
			if w := b.get(m[1]); w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
				t.Errorf("%s: %d %q", m[1], w.Code, w.Header().Get("Cache-Control"))
			}
		}
	}
	if w := b.get("/static/older/app.css"); w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("an old version: %d %q", w.Code, w.Header().Get("Cache-Control"))
	}
	for _, path := range []string{"/static/", "/static/x/", "/static/x/pages", "/static/x/index.html", "/static/x/../../admin.go"} {
		if w := b.get(path); w.Code == 200 && !strings.Contains(w.Body.String(), `id="root"`) {
			t.Errorf("%s can be read", path)
		}
	}
	if w := b.get("/healthz"); w.Code != 200 {
		t.Errorf("health: %d", w.Code)
	}
}

// TestFirstLoad checks what makes the first load quick: the page names every module, and browsers
// get the app's texts packed.
func TestFirstLoad(t *testing.T) {
	b := newBrowser(t)
	page := b.get("/").Body.String()
	if strings.Contains(page, "{{") {
		t.Error("the page has an unfilled place")
	}
	ask := func(path, accept string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Accept-Encoding", accept)
		w := httptest.NewRecorder()
		b.h.ServeHTTP(w, r)
		return w
	}
	base := "/static/" + assetVersion + "/"
	names := []string{"theme.js", "app.css", "template-help.txt", "texts.js"}
	for name := range source(t) {
		name = strings.TrimPrefix(name, "app/")
		if name != "theme.js" {
			names = append(names, name)
			if !strings.Contains(page, `<link rel="modulepreload" href="`+base+name+`">`) {
				t.Errorf("the page does not name %s", name)
			}
		}
	}
	for _, name := range names {
		plain, packed := ask(base+name, "br, gzip;q=0"), ask(base+name, "br, gzip")
		if plain.Code != 200 || plain.Header().Get("Content-Encoding") != "" || packed.Header().Get("Content-Encoding") != "gzip" {
			t.Errorf("%s: %d, %v, %v", name, plain.Code, plain.Header(), packed.Header())
			continue
		}
		z, err := gzip.NewReader(packed.Body)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := io.ReadAll(z); err != nil || string(got) != plain.Body.String() {
			t.Errorf("%s is not the same when it is packed: %v", name, err)
		}
		if plain.Header().Get("Vary") != "Accept-Encoding" || plain.Header().Get("Content-Type") != packed.Header().Get("Content-Type") {
			t.Errorf("%s: %v", name, plain.Header())
		}
	}
	if w := ask(base+"texts.js", ""); w.Body.String() != "export default "+string(words.File()) {
		t.Error("the words are not a module")
	}
}

// TestModulesAreUsed finds modules that nothing imports. The page would load them for nothing.
func TestModulesAreUsed(t *testing.T) {
	var all strings.Builder
	for _, text := range source(t) {
		all.WriteString(text)
	}
	for _, name := range moduleNames() {
		if name != "main.js" && !strings.Contains(all.String(), "/"+path.Base(name)+`"`) {
			t.Errorf("nothing imports %s", name)
		}
	}
}

// TestReachPage checks that the page which asks other addresses can do nothing else.
func TestReachPage(t *testing.T) {
	policy := newBrowser(t).get("/reach").Header().Get("Content-Security-Policy")
	if !strings.HasPrefix(policy, "sandbox allow-scripts; default-src 'none'") || strings.Contains(policy, "same-origin") || !strings.Contains(policy, "frame-ancestors 'self'") {
		t.Errorf("policy = %q", policy)
	}
}

// source returns the text of all modules of the browser app.
func source(t *testing.T) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := fs.WalkDir(assets, "app", func(name string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(name, ".js") {
			b, _ := assets.ReadFile(name)
			all[name] = string(b)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// TestWordsExist checks that every text the browser app asks for is in the words file.
func TestWordsExist(t *testing.T) {
	for name, text := range source(t) {
		for _, m := range regexp.MustCompile(`"([a-z]+\.[a-zA-Z]+)"`).FindAllStringSubmatch(text, -1) {
			if !words.Has(m[1]) && !regexp.MustCompile(`\.(js|json|svg|html|css|zip)$`).MatchString(m[1]) {
				t.Errorf("%s: no words for %q", name, m[1])
			}
		}
	}
}

// TestWordsAreUsed finds texts that nothing shows any more.
func TestWordsAreUsed(t *testing.T) {
	all := strings.Builder{}
	for _, text := range source(t) {
		all.WriteString(text)
	}
	for _, dir := range []string{".", "../client", "../web"} {
		names, _ := filepath.Glob(dir + "/*.go")
		for _, name := range names {
			b, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			all.Write(b)
		}
	}
	// Some keys are put together, such as `gate.${value}`.
	made := map[string]bool{}
	for _, m := range regexp.MustCompile("`([a-z]+)\\.\\$\\{").FindAllStringSubmatch(all.String(), -1) {
		made[m[1]] = true
	}
	for _, key := range words.Keys() {
		section, _, _ := strings.Cut(key, ".")
		if !strings.Contains(all.String(), `"`+key+`"`) && !made[section] {
			t.Errorf("nothing uses %s", key)
		}
	}
}

// TestNoInlineStyles checks for what the policy would block, and for text that skips the escaping.
func TestNoInlineStyles(t *testing.T) {
	for name, text := range source(t) {
		if strings.Contains(text, ` style="`) {
			t.Errorf("%s has a style attribute; use data-css", name)
		}
		if name != "app/html.js" && regexp.MustCompile(`\.innerHTML\b`).MatchString(text) {
			t.Errorf("%s sets innerHTML; use fill", name)
		}
	}
}
