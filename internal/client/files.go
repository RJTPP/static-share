package client

import (
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"
	"syscall"
	"time"

	"golang.org/x/text/unicode/norm"

	"static-share/internal/web"
)

// served is a site, or a draft of one, at an address.
type served struct {
	files   *os.Root
	base    string // its address, such as /s/<token>/
	id      string // for the log
	version string // empty when the files can change
	counted bool   // opening it counts
}

// serveFile sends one file. name is the decoded path after the base.
func (h *Handler) serveFile(w http.ResponseWriter, r *http.Request, from served, name string) {
	files := from.files
	f, found, err := find(files, name)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Error("could not open a file", "site", from.id, "error", web.Cause(err))
		}
		h.missingIn(w, files)
		return
	}
	defer f.Close()
	if found == "" { // a folder without its final slash
		parts := strings.SplitN(r.URL.EscapedPath(), "/", 4)
		redirect(w, r, from.base, parts[len(parts)-1]+"/")
		return
	}

	isPage := strings.HasPrefix(contentType(found), "text/html")
	if from.counted && isPage && fromOutside(r, from.base) {
		h.countOpen(r, from.id)
	}
	head := w.Header()
	web.PrivateHeaders(head)
	head.Set("Content-Type", contentType(found))
	if from.version == "" {
		head.Set("Cache-Control", "no-store")
		if info, err := f.Stat(); err == nil && isPage && info.Size() <= maxFollowed {
			page, err := io.ReadAll(f)
			if err != nil {
				slog.Error("could not read a draft", "site", from.id, "error", web.Cause(err))
			}
			w.Write(append(page, follower...))
			return
		}
	} else {
		head.Set("Cache-Control", "private, no-cache")
		// A version's files never change, so the version identifies the content of each address.
		head.Set("ETag", `"`+from.version+`"`)
	}
	http.ServeContent(w, r, "", time.Time{}, f)
}

// follower is added to the pages of a draft. The preview loads again after each change, and this
// keeps the owner at the same place. It also tells the editor which page is shown.
const (
	maxFollowed = 4 << 20
	follower    = `<script>(() => {
  const key = "at " + location.pathname;
  const go = () => { try { scrollTo(0, sessionStorage.getItem(key) || 0); } catch {} };
  go();
  addEventListener("load", go);
  addEventListener("scroll", () => { try { sessionStorage.setItem(key, scrollY); } catch {} }, { passive: true });
  if (parent !== self) parent.postMessage({ page: location.pathname }, "*");
})()</script>`
)

// missingIn answers for a file that is not in the site, with the site's own 404.html if it has one.
func (h *Handler) missingIn(w http.ResponseWriter, files *os.Root) {
	info, err := files.Stat("404.html")
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		h.missing(w)
		return
	}
	page, err := files.ReadFile("404.html")
	if err != nil {
		h.missing(w)
		return
	}
	web.PrivateHeaders(w.Header())
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", contentType("404.html"))
	w.WriteHeader(http.StatusNotFound)
	w.Write(page)
}

// find opens the file for a path: the file itself, a folder's index.html, or name.html. It
// returns an empty name for a folder that needs a final slash.
func find(files *os.Root, name string) (*os.File, string, error) {
	folder := name == "" || strings.HasSuffix(name, "/")
	name = strings.TrimSuffix(norm.NFC.String(name), "/")
	if name == "" {
		name = "."
	}
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\\x00") {
		return nil, "", fs.ErrNotExist
	}
	if folder {
		name = path.Join(name, "index.html")
	}
	f, err := files.Open(name)
	if errors.Is(err, fs.ErrNotExist) && !folder {
		name += ".html"
		f, err = files.Open(name)
	}
	if err != nil {
		if errors.Is(err, syscall.ENOTDIR) || errors.Is(err, syscall.ENAMETOOLONG) {
			err = fs.ErrNotExist
		}
		return nil, "", err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, "", err
	}
	if info.IsDir() {
		if folder {
			f.Close()
			return nil, "", fs.ErrNotExist
		}
		return f, "", nil
	}
	return f, name, nil
}

// types lists the formats that sites use. Go's own list depends on files that the container does
// not have.
var types = map[string]string{
	".html": "text/html; charset=utf-8", ".htm": "text/html; charset=utf-8",
	".css": "text/css; charset=utf-8",
	".js":  "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8",
	".json": "application/json", ".map": "application/json", ".webmanifest": "application/manifest+json",
	".txt": "text/plain; charset=utf-8", ".csv": "text/csv; charset=utf-8", ".md": "text/plain; charset=utf-8",
	".xml": "application/xml", ".vtt": "text/vtt; charset=utf-8", ".pdf": "application/pdf",
	".wasm": "application/wasm",

	".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp", ".avif": "image/avif", ".ico": "image/x-icon",
	".bmp": "image/bmp", ".heic": "image/heic",

	".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime",
	".ogv": "video/ogg", ".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".aac": "audio/aac",
	".wav": "audio/wav", ".ogg": "audio/ogg", ".oga": "audio/ogg", ".opus": "audio/ogg",
	".flac": "audio/flac",

	".woff2": "font/woff2", ".woff": "font/woff", ".ttf": "font/ttf", ".otf": "font/otf",
	".glb": "model/gltf-binary", ".gltf": "model/gltf+json",
}

func contentType(name string) string {
	if t, ok := types[strings.ToLower(path.Ext(name))]; ok {
		return t
	}
	return "application/octet-stream"
}
