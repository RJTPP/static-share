// Package web holds what the client and the admin share for writing web pages.
package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

//go:embed visitor.css
var visitorCSS string

//go:embed font/plus-jakarta-sans.woff2
var font []byte

// FontPath is where both parts of the app serve their font. No real site uses such an address.
const FontPath = "/_static-share/font.woff2"

// ServeFont sends the font that the app's own pages use.
func ServeFont(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "font/woff2")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Write(font)
}

// VisitorPage is one of the app's own pages that a visitor can see.
type VisitorPage struct{ t *template.Template }

// NewVisitorPage parses the page's body.
func NewVisitorPage(body string) *VisitorPage {
	t := template.Must(template.New("page").Funcs(template.FuncMap{
		"scene": Scene,
		// As a value the stylesheet stays exactly as it is, so it matches the hash in visitorPolicy.
		"css": func() template.CSS { return template.CSS(visitorCSS) },
	}).Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{template "title" .}}</title>
<style>{{css}}</style>
</head>
<body>
<main class="mx-auto grid min-h-dvh max-w-md content-center justify-items-center gap-6 px-5 py-10 text-center">
{{template "body" .}}
</main>
</body>
</html>
`))
	return &VisitorPage{template.Must(t.Parse(body))}
}

var visitorPolicy = func() string {
	sum := sha256.Sum256([]byte(visitorCSS))
	return "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) +
		"'; font-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
}()

// Write sends the page. It is never stored by a browser or a proxy.
func (p *VisitorPage) Write(w http.ResponseWriter, status int, data any) {
	var b bytes.Buffer
	if err := p.t.Execute(&b, data); err != nil {
		slog.Error("could not write a page", "error", err)
		http.Error(w, "Something went wrong.", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	PrivateHeaders(h)
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", visitorPolicy)
	h.Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(b.Bytes())
}

// PrivateHeaders sets the headers that every response to a visitor has.
func PrivateHeaders(h http.Header) {
	h.Set("Referrer-Policy", "same-origin")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("X-Content-Type-Options", "nosniff")
}

// Cause returns an error for the log without the path in it, because a path can hold a site's link.
func Cause(err error) error {
	var p *fs.PathError
	var l *os.LinkError
	switch {
	case errors.As(err, &p):
		return fmt.Errorf("%s: %w", p.Op, p.Err)
	case errors.As(err, &l):
		return fmt.Errorf("%s: %w", l.Op, l.Err)
	}
	return err
}

// Serve runs the server until the process is told to stop, then lets requests finish.
func Serve(s *http.Server) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	go func() { failed <- s.ListenAndServe() }()
	slog.Info("listening", "address", s.Addr)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}
