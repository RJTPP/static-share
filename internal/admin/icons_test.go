package admin

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pngFile(side int) []byte {
	p := image.NewGray(image.Rect(0, 0, side, side))
	var b bytes.Buffer
	png.Encode(&b, p)
	return b.Bytes()
}

func (b *browser) icon(id, choice string, data []byte) *httptest.ResponseRecorder {
	b.t.Helper()
	name := ""
	if data != nil {
		name = "x"
	}
	return b.form("sites/"+id+"/icon", "image", name, data, "choice", choice)
}

// icons returns the site's icons as the browser gets them.
func (b *browser) icons(id string) iconJSON {
	b.t.Helper()
	return b.h.siteJSON(b.stored(id)).Icon
}

func (b *browser) iconFiles(id string) int {
	entries, _ := os.ReadDir(filepath.Join(b.dir, "admin", "icons", id))
	return len(entries)
}

func withIcon(t *testing.T, side int) []byte {
	return zipOf(t, file{name: "index.html", text: "x"}, file{name: "favicon.png", text: string(pngFile(side))})
}

func TestIcon(t *testing.T) {
	b := loggedIn(t)
	id := b.create("a.zip", withIcon(t, 64), `{"name":"One"}`).Site.ID
	first := b.icons(id)
	if first.Choice != "site" || first.Found == nil || first.Own != nil {
		t.Fatalf("icons = %+v", first)
	}
	w := b.get(first.Found.URL)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), pngFile(64)) {
		t.Errorf("icon: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	if policy := w.Header().Get("Content-Security-Policy"); !strings.Contains(policy, "sandbox") || strings.Contains(policy, "script-src") {
		t.Errorf("policy = %q", policy)
	}

	// New files bring a new icon.
	b.says(b.form("sites/"+id+"/files", "file", "a.zip", withIcon(t, 80)), 200)
	second := b.icons(id)
	if second.Found == nil || second.Found.URL == first.Found.URL {
		t.Errorf("after new files: %+v", second)
	}
	b.says(b.get(first.Found.URL), 404)

	// The owner's image wins, and stays when the files change.
	b.says(b.icon(id, "own", nil), 422, "Choose an image first")
	b.says(b.icon(id, "own", []byte("hello")), 422, "cannot be used as an icon")
	b.says(b.icon(id, "own", pngFile(20)), 422, "too small")
	b.says(b.icon(id, "own", make([]byte, 5<<20)), 422, "too large")
	drawing := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><script>alert(1)</script></svg>`)
	b.says(b.icon(id, "letter", drawing), 422)
	b.says(b.icon(id, "own", drawing), 200, `"choice":"own"`)
	own := b.icons(id).Own
	if b.get(own.URL).Header().Get("Content-Type") != "image/svg+xml" {
		t.Errorf("own image: %+v", own)
	}
	b.says(b.form("sites/"+id+"/files", "file", "a.html", []byte("no icon")), 200)
	if got := b.icons(id); got.Choice != "own" || got.Own == nil || got.Own.URL != own.URL || got.Found != nil {
		t.Errorf("the owner's image was lost: %+v", got)
	}
	b.says(b.icon(id, "letter", nil), 200, `"choice":"letter"`)
	b.says(b.icon(id, "own", nil), 200)
	if got := b.icons(id).Own; got == nil || got.URL != own.URL {
		t.Error("the earlier image was not kept")
	}
	b.says(b.icon(id, "nothing", nil), 422)
	if n := b.iconFiles(id); n != 2 { // icon.json and the image
		t.Errorf("%d files are kept", n)
	}

	good := b.cookie
	b.cookie = nil
	b.says(b.get(own.URL), 401)
	b.cookie = good
	b.says(b.get("/api/sites/"+id+"/icons/icon.json"), 404)
	b.says(b.ask("DELETE", "sites/"+id, ""), 200)
	if b.iconFiles(id) != 0 {
		t.Error("the icon outlived its site")
	}
}

// TestIconsOfOlderSites covers a data folder from before there were icons.
func TestIconsOfOlderSites(t *testing.T) {
	b := loggedIn(t)
	id := b.create("a.zip", withIcon(t, 64), `{"name":"One"}`).Site.ID
	icons := filepath.Join(b.dir, "admin", "icons")
	if err := errors.Join(os.RemoveAll(icons), os.MkdirAll(filepath.Join(icons, "00000000000000aa"), 0o700)); err != nil {
		t.Fatal(err)
	}
	b.restart()
	if b.icons(id).Found == nil {
		t.Error("the icon was not looked for")
	}
	if b.iconFiles("00000000000000aa") != 0 {
		t.Error("the icon of a missing site was kept")
	}
}

// TestIconAfterInterruption covers what a crash or a damaged file can leave.
func TestIconAfterInterruption(t *testing.T) {
	b := loggedIn(t)
	id := b.create("a.zip", withIcon(t, 64), `{"name":"One"}`).Site.ID
	dir := filepath.Join(b.dir, "admin", "icons", id)
	b.says(b.icon(id, "own", pngFile(100)), 200)
	before := b.h.icons.get(id)

	// New files went live, but the app stopped before it looked for their icon.
	old, err := os.ReadFile(filepath.Join(dir, "icon.json"))
	if err != nil {
		t.Fatal(err)
	}
	b.says(b.form("sites/"+id+"/files", "file", "a.zip", withIcon(t, 80)), 200)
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
	b.says(b.form("sites/"+id+"/files", "file", "a.html", []byte("x")), 200)
	b.restart()
	b.says(b.get("/api/state"), 200)
	if _, err := os.Stat(filepath.Join(dir, before.Own.Sum)); err != nil {
		t.Errorf("the owner's image is gone: %v", err)
	}
}

func TestIconOfDeletedSite(t *testing.T) {
	b := loggedIn(t)
	id := b.site("One").ID
	b.says(b.ask("DELETE", "sites/"+id, ""), 200)
	b.h.icons.find(id) // as if a slow request came late
	if _, err := os.Stat(filepath.Join(b.dir, "admin", "icons", id)); !os.IsNotExist(err) {
		t.Errorf("the folder is back: %v", err)
	}
}

// TestSavingKeepsLooking saves the choice of a site without an icon as it is. New files with an
// icon must still bring it.
func TestSavingKeepsLooking(t *testing.T) {
	b := loggedIn(t)
	id := b.site("One").ID
	b.says(b.icon(id, "site", nil), 200, `"found":null`)
	b.says(b.form("sites/"+id+"/files", "file", "a.zip", withIcon(t, 64)), 200)
	if b.icons(id).Found == nil {
		t.Error("the new icon was not found")
	}
}

func TestQRCodes(t *testing.T) {
	b := loggedIn(t)
	id := b.site("One").ID
	var codes struct{ Plain, Marked qrCode }
	b.answer(b.get("/api/sites/"+id+"/qr"), &codes)
	if codes.Plain.Size == 0 || codes.Plain.MarkSize != 0 || codes.Marked.MarkSize == 0 || codes.Plain.Path == "" {
		t.Errorf("codes = %+v", codes)
	}
	b.says(b.get("/api/sites/0000000000000000/qr"), 404)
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
