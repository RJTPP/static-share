package admin

import (
	"archive/zip"
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type file struct {
	name, text string
	mode       fs.FileMode
	flags      uint16
}

func zipOf(t *testing.T, files ...file) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.name, Method: zip.Deflate, Flags: f.flags}
		h.SetMode(0o644 | f.mode)
		w, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(f.text)); err != nil && !strings.HasSuffix(f.name, "/") {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// unpacked returns the files that an upload leaves behind.
func unpacked(t *testing.T, fileName string, data []byte) (map[string]string, error) {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.WriteFile("upload", data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := unpack(root, "upload", fileName, "files"); err != nil {
		return nil, err
	}
	got := map[string]string{}
	err = fs.WalkDir(root.FS(), "files", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := root.ReadFile(name)
		got[strings.TrimPrefix(name, "files/")] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if extra, _ := filepath.Glob(filepath.Join(dir, "*")); len(extra) != 2 {
		t.Errorf("files outside the folder: %v", extra)
	}
	return got, nil
}

func TestUnpackAccepts(t *testing.T) {
	index := file{name: "index.html", text: "home"}
	tests := []struct {
		name     string
		fileName string
		data     []byte
		want     map[string]string
	}{
		{"HTML file", "My Site.HTML", []byte("<p>hi"), map[string]string{"index.html": "<p>hi"}},
		{"ZIP", "x.zip", zipOf(t, index, file{name: "a/b.css", text: "css"}), map[string]string{"index.html": "home", "a/b.css": "css"}},
		{"one folder around it all", "x.zip", zipOf(t, file{name: "site/"}, file{name: "site/index.html", text: "home"}, file{name: "site/a.css"}, file{name: "__MACOSX/site/._a.css"}),
			map[string]string{"index.html": "home", "a.css": ""}},
		{"names starting with ./", "x.zip", zipOf(t, file{name: "./index.html", text: "home"}), map[string]string{"index.html": "home"}},
		{"hidden files and clutter", "x.zip", zipOf(t, index, file{name: ".env"}, file{name: ".git/config"}, file{name: "a/.DS_Store"}, file{name: "Thumbs.db"}),
			map[string]string{"index.html": "home"}},
		{"accent as a separate character", "x.zip", zipOf(t, index, file{name: "café.txt"}), map[string]string{"index.html": "home", "café.txt": ""}},
		{"old character set", "x.zip", zipOf(t, index, file{name: "caf\x82.txt"}), map[string]string{"index.html": "home", "café.txt": ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := unpacked(t, tt.fileName, tt.data)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tt.want) {
				t.Errorf("got %q", got)
			}
			for name, text := range tt.want {
				if v, ok := got[name]; !ok || v != text {
					t.Errorf("%s = %q (%v), want %q", name, v, ok, text)
				}
			}
		})
	}
}

func TestUnpackRefuses(t *testing.T) {
	index := file{name: "index.html", text: strings.Repeat("home ", 100)}
	good := zipOf(t, index)
	broken := bytes.Clone(good)
	for i := 40; i < 60; i++ {
		broken[i] ^= 0xff
	}
	tests := []struct {
		name, fileName string
		data           []byte
	}{
		{"other file type", "site.pdf", []byte("%PDF")},
		{"empty HTML file", "a.html", nil},
		{"not really a ZIP", "a.zip", []byte("hello")},
		{"cut short", "a.zip", good[:len(good)-30]},
		{"damaged content", "a.zip", broken},
		{"no files", "a.zip", zipOf(t)},
		{"only clutter", "a.zip", zipOf(t, file{name: ".DS_Store"})},
		{"no index.html", "a.zip", zipOf(t, file{name: "site.html"})},
		{"index.html too deep", "a.zip", zipOf(t, file{name: "a/index.html"}, file{name: "b/x.css"})},
		{"parent folder", "a.zip", zipOf(t, index, file{name: "../x.txt"})},
		{"parent folder inside", "a.zip", zipOf(t, index, file{name: "a/../../x.txt"})},
		{"absolute path", "a.zip", zipOf(t, index, file{name: "/etc/x"})},
		{"backslashes", "a.zip", zipOf(t, index, file{name: `..\x.txt`})},
		{"null byte", "a.zip", zipOf(t, index, file{name: "a\x00.txt"})},
		{"symbolic link", "a.zip", zipOf(t, index, file{name: "link", text: "/etc/passwd", mode: fs.ModeSymlink})},
		{"password", "a.zip", zipOf(t, file{name: "index.html", text: "x", flags: 1})},
		{"same name twice", "a.zip", zipOf(t, index, index)},
		{"same name after joining the accent", "a.zip", zipOf(t, index, file{name: "é"}, file{name: "é"})},
		{"file used as a folder", "a.zip", zipOf(t, index, file{name: "a"}, file{name: "a/b"})},
		{"too many levels", "a.zip", zipOf(t, index, file{name: strings.Repeat("a/", 20) + "x"})},
		{"very long path", "a.zip", zipOf(t, index, file{name: strings.Repeat(strings.Repeat("a", 200)+"/", 6) + "x"})},
		{"very long name", "a.zip", zipOf(t, index, file{name: strings.Repeat("a", 300)})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := unpacked(t, tt.fileName, tt.data)
			var own userError
			if !errors.As(err, &own) {
				t.Errorf("error = %v, want a message for the owner", err)
			}
		})
	}
}

func TestUnzipLimits(t *testing.T) {
	run := func(maxBytes int64, maxCount int, files ...file) error {
		data := zipOf(t, files...)
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		return unzip(z, root, maxBytes, maxCount)
	}
	ten := strings.Repeat("x", 10)
	if err := run(20, 2, file{name: "index.html", text: ten}, file{name: "a", text: ten}); err != nil {
		t.Errorf("at the limits: %v", err)
	}
	if run(19, 2, file{name: "index.html", text: ten}, file{name: "a", text: ten}) == nil {
		t.Error("too many bytes were accepted")
	}
	if run(99, 3, file{name: "index.html"}, file{name: "a/b/c/d/x"}) == nil {
		t.Error("too many folders were accepted")
	}
	if run(99, 1, file{name: "index.html"}, file{name: "a"}) == nil {
		t.Error("too many files were accepted")
	}
}
