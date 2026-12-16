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

	"static-share/internal/templates"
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
	h.Write(words.ForAI)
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
	if name == "template-help.txt" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write(words.ForAI)
		return
	}
	if sample, ok := strings.CutPrefix(name, "samples/"); ok {
		http.ServeFileFS(w, r, templates.Samples, sample)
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

// framePage shows a template with the owner's answers while they type. A template can hold any
// script, and answers can be anything, so this page is locked down: it belongs to no origin, has no
// cookies, can load nothing, and knows only what the app sends it.
func framePage(w http.ResponseWriter) {
	head := w.Header()
	head.Set("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; "+
		"img-src data: blob:; font-src data:; media-src data: blob:; base-uri 'none'; form-action 'none'; frame-ancestors 'self'")
	head.Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(`<!doctype html><html lang="en"><head><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Preview</title><style id="css"></style>
<style>html { scrollbar-width: none } .still * { animation-duration: 0s !important; animation-delay: 0s !important }</style></head><body><script>
{
  const pictures = new Map();
  let shown = "";
  addEventListener("message", ({ source, data }) => {
    if (source !== parent || typeof data.page !== "string") return;
    for (const [name, blob] of data.pictures) pictures.set(name, URL.createObjectURL(blob));
    const page = new DOMParser().parseFromString(data.page, "text/html");
    for (const image of page.querySelectorAll("img[src]")) {
      const own = pictures.get(image.getAttribute("src"));
      if (own) image.src = own;
      image.removeAttribute("loading"); // they are here already
    }
    const css = document.getElementById("css");
    if (css.textContent !== data.css) css.textContent = data.css;
    // Only the body changes while typing, so it does not flash or jump, and its parts do not move in
    // again. Another design starts from the top.
    const look = data.id + " " + page.body.className;
    document.documentElement.lang = page.documentElement.lang;
    document.body.className = page.body.className + (look === shown ? " still" : "");
    document.body.innerHTML = page.body.innerHTML;
    if (look !== shown) scrollTo(0, 0);
    shown = look;
    const script = document.createElement("script");
    script.textContent = data.js;
    document.body.append(script);
  });
  // Nothing here may send a message or open a page, so the app says what a link would do.
  document.addEventListener("click", (e) => {
    const link = e.target.closest("a[href]");
    if (!link) return;
    e.preventDefault();
    parent.postMessage({ link: link.getAttribute("href") }, "*");
  });
  parent.postMessage({ frame: "ready" }, "*");
}
</script></body></html>`))
}
