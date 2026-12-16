package icon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func picture(w, h int, solid bool) image.Image {
	p := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if solid || (x > w/4 && x < 3*w/4 && y > h/4 && y < 3*h/4) {
				p.Set(x, y, color.NRGBA{200, 50, 90, 255})
			}
		}
	}
	return p
}

func pngOf(w, h int, solid bool) []byte {
	var b bytes.Buffer
	png.Encode(&b, picture(w, h, solid))
	return b.Bytes()
}

func jpegOf(w, h int) []byte {
	var b bytes.Buffer
	jpeg.Encode(&b, picture(w, h, true), nil)
	return b.Bytes()
}

type entry struct {
	side int
	data []byte
}

func icoOf(entries ...entry) []byte {
	b := []byte{0, 0, 1, 0, byte(len(entries)), 0}
	at := len(b) + 16*len(entries)
	for _, e := range entries {
		head := make([]byte, 16)
		head[0], head[1] = byte(e.side), byte(e.side)
		binary.LittleEndian.PutUint32(head[8:], uint32(len(e.data)))
		binary.LittleEndian.PutUint32(head[12:], uint32(at))
		b, at = append(b, head...), at+len(e.data)
	}
	for _, e := range entries {
		b = append(b, e.data...)
	}
	return b
}

// chunk is one part of a WebP file.
func chunk(kind string, body ...byte) []byte {
	b := binary.LittleEndian.AppendUint32([]byte(kind), uint32(len(body)))
	return append(b, body...)
}

func webp(chunks ...[]byte) []byte {
	body := append([]byte("WEBP"), bytes.Join(chunks, nil)...)
	return append(binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body))), body...)
}

// bitmap is the content of an old .ico file.
func bitmap(side int) []byte {
	b := make([]byte, 40+side*side*4)
	b[0], b[14] = 40, 32
	return b
}

func TestRead(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32">`
	tests := []struct {
		name string
		data []byte
		kind string
		fill bool
		err  error
	}{
		{"photo", jpegOf(60, 90), "image/jpeg", true, nil},
		{"solid PNG", pngOf(64, 64, true), "image/png", true, nil},
		{"logo PNG", pngOf(64, 64, false), "image/png", false, nil},
		{"small PNG", pngOf(47, 64, true), "", false, ErrSmall},
		{"broken PNG", pngOf(64, 64, true)[:60], "", false, ErrFormat},
		{"huge file", make([]byte, MaxBytes+1), "", false, ErrLarge},
		{"WebP photo", webp(chunk("VP8 ", 0, 0, 0, 0x9d, 1, 0x2a, 100, 0, 100, 0, 0, 0)), "image/webp", true, nil},
		{"WebP with see-through parts", webp(chunk("VP8X", 0x10, 0, 0, 0, 99, 0, 0, 99, 0, 0), chunk("VP8L", 1, 2)), "image/webp", false, nil},
		{"small WebP", webp(chunk("VP8X", 0, 0, 0, 0, 9, 0, 0, 9, 0, 0), chunk("VP8 ", 1, 2)), "", false, ErrSmall},
		{"huge WebP", webp(chunk("VP8X", 0, 0, 0, 0, 255, 255, 255, 255, 255, 255), chunk("VP8 ", 1, 2)), "", false, ErrLarge},
		{"ICO with a PNG", icoOf(entry{16, []byte("bmp")}, entry{64, pngOf(64, 64, false)}), "image/png", false, nil},
		{"ICO with a bitmap", icoOf(entry{16, bitmap(16)}, entry{48, bitmap(48)}), "image/x-icon", false, nil},
		{"ICO with a broken bitmap", icoOf(entry{48, bitmap(40)}), "", false, ErrFormat},
		{"WebP without a picture", webp(chunk("VP8X", 0, 0, 0, 0, 99, 0, 0, 99, 0, 0)), "", false, ErrFormat},
		{"WebP cut short", webp(chunk("VP8 ", 0, 0, 0, 0x9d, 1, 0x2a, 100, 0, 100, 0, 0, 0))[:31], "", false, ErrFormat},
		{"SVG cut short", []byte(svg + `<path d="M0 0"/>`), "", false, ErrFormat},
		{"SVG that browsers do not draw", []byte(`<svg viewBox="0 0 1 1"></svg>`), "", false, ErrFormat},
		{"SVG with its own entities", []byte(`<!DOCTYPE svg [ <!ENTITY a "b"> <!ENTITY ns "http://www.w3.org/2000/svg"> ]><svg xmlns="&ns;" width="9" height="9"></svg>`), "image/svg+xml", false, nil},
		{"small ICO", icoOf(entry{16, []byte("bmp")}, entry{32, []byte("bmp")}), "", false, ErrSmall},
		{"ICO that lies about its size", icoOf(entry{64, bitmap(64)})[:24], "", false, ErrFormat},
		{"SVG logo", []byte(svg + `<path d="M0 0"/></svg>`), "image/svg+xml", false, nil},
		{"SVG with a background", []byte(`<?xml version="1.0"?><!-- x -->` + "\n" + svg + `<title>T</title><rect width="32" height="100%"/></svg>`), "image/svg+xml", true, nil},
		{"SVG with a rounded background", []byte(svg + `<rect width="32" height="32" rx="8"/></svg>`), "image/svg+xml", false, nil},
		{"web page", []byte(`<!doctype html><html><svg></svg>`), "", false, ErrFormat},
		{"text", []byte("hello <svg>"), "", false, ErrFormat},
		{"empty", nil, "", false, ErrFormat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Read(tt.data)
			if !errors.Is(err, tt.err) {
				t.Fatalf("error = %v, want %v", err, tt.err)
			}
			if err == nil && (got.Type != tt.kind || got.Fill != tt.fill) {
				t.Errorf("got %s, fill %v", got.Type, got.Fill)
			}
		})
	}
}

func TestSVGGetsASize(t *testing.T) {
	got, err := Read([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><path/></svg>`))
	if err != nil || string(got.Data) != `<svg width="512" height="512" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><path/></svg>` {
		t.Errorf("got %s, %v", got.Data, err)
	}
	const sized = `<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"></svg>`
	if got, err := Read([]byte(sized)); err != nil || string(got.Data) != sized {
		t.Errorf("got %s, %v", got.Data, err)
	}
}

func TestReadUpload(t *testing.T) {
	for name, data := range map[string][]byte{"GIF": []byte("GIF89a"), "ICO": icoOf(entry{64, pngOf(64, 64, true)})} {
		if _, err := ReadUpload(data); !errors.Is(err, ErrFormat) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := ReadUpload(pngOf(64, 64, true)); err != nil {
		t.Error(err)
	}
}

func TestFind(t *testing.T) {
	good, logo, small := string(pngOf(64, 64, true)), string(pngOf(64, 64, false)), string(pngOf(16, 16, true))
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"/>`
	tests := []struct {
		name  string
		files map[string]string
		want  string
		fill  bool
	}{
		{"nothing", map[string]string{"index.html": "x"}, "", false},
		{"usual name", map[string]string{"index.html": "x", "favicon.svg": svg}, "favicon.svg", false},
		{"home screen icon first", map[string]string{"apple-touch-icon.png": logo, "favicon.svg": svg}, "apple-touch-icon.png", false},
		{"named by the page", map[string]string{"index.html": `<link rel="shortcut icon" href="/img/my%20logo.png?v=2">`, "img/my logo.png": logo, "favicon.svg": svg}, "img/my logo.png", false},
		{"largest one", map[string]string{"index.html": `<link rel=icon sizes=64x64 href=a.png><link rel=icon sizes=512x512 href=b.png>`, "a.png": good, "b.png": good}, "b.png", true},
		{"base address", map[string]string{"index.html": `<base href="assets/"><link rel=icon href=brand.png>`, "brand.png": logo, "assets/brand.png": good}, "assets/brand.png", true},
		{"base on another website", map[string]string{"index.html": `<base href="https://a.example/"><link rel=icon href=brand.png>`, "brand.png": logo}, "", false},
		{"damaged, so the next", map[string]string{"favicon.svg": "<svg", "favicon.png": good}, "favicon.png", true},
		{"too small, so the next", map[string]string{"index.html": `<link rel=icon href=a.png>`, "a.png": small, "favicon.png": good}, "favicon.png", true},
		{"only a small one", map[string]string{"favicon.png": small}, "", false},
		{"missing or elsewhere", map[string]string{"index.html": `<link rel=icon href=gone.png><link rel=icon href="https://a.example/x.png"><link rel=icon href="../../up.png"><link rel=icon href="data:,">`}, "", false},
		{"not an icon", map[string]string{"index.html": `<link rel=stylesheet href=a.png>`, "a.png": good}, "", false},
		{"page instead of an icon", map[string]string{"favicon.ico": "<html>"}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, text := range tt.files {
				full := filepath.Join(dir, name)
				os.MkdirAll(filepath.Dir(full), 0o755)
				if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			got, name := Find(root)
			if name != tt.want || (got != nil) != (tt.want != "") {
				t.Fatalf("got %q, want %q", name, tt.want)
			}
			if got != nil && got.Fill != tt.fill {
				t.Errorf("fill = %v", got.Fill)
			}
		})
	}
}

func FuzzRead(f *testing.F) {
	for _, s := range [][]byte{pngOf(64, 64, false), icoOf(entry{64, []byte("x")}), webp(chunk("VP8L", 0x2f, 1, 2, 3, 4, 5, 6, 7, 8, 9)), []byte(`<svg><rect width=1>`)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if got, err := Read(data); err == nil && !strings.HasPrefix(got.Type, "image/") {
			t.Errorf("type = %q", got.Type)
		}
	})
}
