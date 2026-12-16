package admin

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"static-share/internal/templates"
	"static-share/internal/words"
)

// keep is for what never changes under its address.
const keep = "public, max-age=31536000, immutable"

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
	h.Write([]byte(framePolicy + frameHTML))
	return hex.EncodeToString(h.Sum(nil))[:12]
}()

// wordsModule is the words file as a module, so it loads together with the others.
const wordsModule = "texts.js"

// shellPage names every module, so the browser asks for all of them at once. Without that it finds
// them one after the other, each time it has read the one before.
var shellPage = func() []byte {
	b, err := assets.ReadFile("app/index.html")
	if err != nil {
		panic(err)
	}
	var modules strings.Builder
	for _, name := range append(moduleNames(), wordsModule) {
		modules.WriteString(`<link rel="modulepreload" href="{{static}}/` + name + "\">\n")
	}
	b = bytes.Replace(b, []byte("{{modules}}\n"), []byte(modules.String()), 1)
	return bytes.ReplaceAll(b, []byte("{{static}}"), []byte("/static/"+assetVersion))
}()

// moduleNames lists the modules. theme.js is not one of them: it runs before the page is drawn.
func moduleNames() []string {
	var names []string
	fs.WalkDir(assets, "app", func(name string, _ fs.DirEntry, err error) error {
		if err == nil && path.Ext(name) == ".js" && name != "app/theme.js" {
			names = append(names, strings.TrimPrefix(name, "app/"))
		}
		return err
	})
	return names
}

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
		w.Header().Set("Cache-Control", keep)
	}
	if file, ok := texts()[name]; ok {
		file.serve(w, r)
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

// text is one of the app's files that gets much smaller when it is packed.
type text struct {
	kind          string
	plain, packed []byte
}

// texts holds them by name. They are packed once, when the first one is asked for.
var texts = sync.OnceValue(func() map[string]text {
	const script = "text/javascript; charset=utf-8"
	all := map[string]text{
		wordsModule:         pack(script, slices.Concat([]byte("export default "), words.File())),
		"template-help.txt": pack("text/plain; charset=utf-8", words.ForAI),
	}
	for _, name := range append(moduleNames(), "theme.js", "app.css") {
		b, err := assets.ReadFile("app/" + name)
		if err != nil {
			panic(err)
		}
		kind := script
		if name == "app.css" {
			kind = "text/css; charset=utf-8"
		}
		all[name] = pack(kind, b)
	}
	return all
})

func pack(kind string, plain []byte) text {
	var b bytes.Buffer
	z, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
	z.Write(plain)
	z.Close()
	return text{kind, plain, b.Bytes()}
}

func (f text) serve(w http.ResponseWriter, r *http.Request) {
	head := w.Header()
	head.Set("Content-Type", f.kind)
	head.Set("Vary", "Accept-Encoding")
	body := f.plain
	if takesGzip(r) {
		head.Set("Content-Encoding", "gzip")
		body = f.packed
	}
	head.Set("Content-Length", strconv.Itoa(len(body)))
	w.Write(body)
}

// takesGzip reads "gzip, br;q=0.5". A quality of 0 means no.
func takesGzip(r *http.Request) bool {
	for one := range strings.SplitSeq(r.Header.Get("Accept-Encoding"), ",") {
		name, quality, _ := strings.Cut(strings.TrimSpace(one), ";")
		if strings.TrimSpace(name) != "gzip" {
			continue
		}
		q, err := strconv.ParseFloat(strings.TrimPrefix(strings.TrimSpace(quality), "q="), 64)
		return err != nil || q > 0
	}
	return false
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
// cookies, can load nothing, and knows only what the app sends it. Each preview is one such page, so
// the browser keeps it: the app asks for the version that it has itself.
func framePage(w http.ResponseWriter, r *http.Request) {
	head := w.Header()
	head.Set("Content-Security-Policy", framePolicy)
	head.Set("Content-Type", "text/html; charset=utf-8")
	if r.URL.Query().Get("v") == assetVersion {
		head.Set("Cache-Control", keep)
	}
	w.Write([]byte(frameHTML))
}

const framePolicy = "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; " +
	"img-src data: blob:; font-src data:; media-src data: blob:; base-uri 'none'; form-action 'none'; frame-ancestors 'self'"

const frameHTML = `<!doctype html><html lang="en"><head><meta name="viewport" content="width=device-width, initial-scale=1">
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
</script></body></html>`
