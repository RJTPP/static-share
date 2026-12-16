package admin

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"static-share/internal/words"
)

// The browser app: one page, its modules, its styles and its icons.
//
//go:embed app
var assets embed.FS

// assetVersion changes with the files, so browsers can keep them until then. It is a part of the
// path, so that the modules find each other.
var assetVersion = func() string {
	h := sha256.New()
	fs.WalkDir(assets, "app", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := assets.ReadFile(name)
			h.Write(b)
		}
		return err
	})
	h.Write(words.File())
	return hex.EncodeToString(h.Sum(nil))[:12]
}()

var shellPage = func() []byte {
	b, err := assets.ReadFile("app/index.html")
	if err != nil {
		panic(err)
	}
	return bytes.ReplaceAll(b, []byte("{{static}}"), []byte("/static/"+assetVersion))
}()

// shell is the page at every address that is not something else. The app in it reads the address.
func shell(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed.", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(shellPage)
}

// static serves /static/<version>/<file>. An old version still gets the current file, but the
// browser does not keep it.
func static(w http.ResponseWriter, r *http.Request) {
	version, name, _ := strings.Cut(strings.TrimPrefix(path.Clean(r.URL.Path), "/static/"), "/")
	if version == assetVersion {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	if name == "words.json" {
		w.Header().Set("Content-Type", "application/json")
		w.Write(words.File())
		return
	}
	if name == "" || name == "index.html" || path.Ext(name) == "" {
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}
	if path.Ext(name) == ".webmanifest" { // Go does not know this type
		w.Header().Set("Content-Type", "application/manifest+json")
	}
	http.ServeFileFS(w, r, assets, "app/"+name)
}

// reachPage tests whether an address answers, from the owner's browser. The owner's pages may not
// ask other addresses, so this happens in a page of its own that can do nothing else: the browser
// gives it an origin that belongs to nobody.
func reachPage(w http.ResponseWriter) {
	head := w.Header()
	head.Set("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'; connect-src http: https:; frame-ancestors 'self'")
	head.Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(`<!doctype html><script>
addEventListener("message", async (e) => {
  if (e.source !== parent) return;
  const get = (mode) => fetch(e.data.url + "/healthz", { mode, cache: "no-store", credentials: "omit", signal: AbortSignal.timeout(8000) });
  let found = "no";
  try {
    found = (await (await get("cors")).text()).startsWith("static-share") ? "yes" : "other";
  } catch {
    try { await get("no-cors"); found = "other"; } catch {}
  }
  parent.postMessage({ reach: e.data.url, found }, "*");
});
parent.postMessage({ reach: "ready" }, "*");
</script>`))
}
