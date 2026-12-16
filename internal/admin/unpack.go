package admin

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/unicode/norm"
)

// Limits on what an upload may hold once it is unpacked.
const (
	maxUnpacked = 300 << 20
	maxFiles    = 2000 // and as many folders
	maxPath     = 1000 // bytes
	maxDepth    = 20
)

var zipStart = []byte("PK\x03\x04")

// unpack puts the uploaded file into dir, a new folder inside root. fileName is the name on the
// owner's computer.
func unpack(root *os.Root, upload, fileName, dir string) error {
	f, err := root.Open(upload)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if err := root.Mkdir(dir, 0o755); err != nil {
		return err
	}
	into, err := root.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer into.Close()

	start := make([]byte, len(zipStart))
	if _, err := f.ReadAt(start, 0); err == nil && bytes.Equal(start, zipStart) {
		archive, err := zip.NewReader(f, info.Size())
		if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
			return problem("zip.damaged")
		}
		return unzip(archive, into, maxUnpacked, maxFiles)
	}
	switch strings.ToLower(path.Ext(fileName)) {
	case ".html", ".htm":
		if info.Size() == 0 {
			return problem("upload.empty")
		}
		_, err := save(into, "index.html", f, maxUnpacked)
		return err
	case ".zip":
		return problem("zip.damaged")
	}
	return problem("upload.wrongType")
}

func unzip(archive *zip.Reader, into *os.Root, maxBytes int64, maxCount int) error {
	type entry struct {
		name string
		file *zip.File
	}
	var entries []entry
	folders := map[string]bool{}
	for _, f := range archive.File {
		name, err := entryName(f)
		if err != nil {
			return err
		}
		mode := f.Mode()
		if !mode.IsRegular() && !mode.IsDir() {
			return problem("zip.shortcut", "file", name)
		}
		if mode.IsDir() || clutter(name) {
			continue
		}
		if f.Flags&1 != 0 {
			return problem("zip.password")
		}
		if entries = append(entries, entry{name, f}); len(entries) > maxCount {
			return problem("zip.files", "n", maxCount)
		}
		for dir := path.Dir(name); dir != "." && !folders[dir]; dir = path.Dir(dir) {
			if folders[dir] = true; len(folders) > maxCount {
				return problem("zip.folders", "n", maxCount)
			}
		}
	}
	if len(entries) == 0 {
		return problem("zip.empty")
	}

	// Zipping a folder puts everything inside it. Use that folder as the top.
	top, _, inFolder := strings.Cut(entries[0].name, "/")
	for _, e := range entries {
		inFolder = inFolder && strings.HasPrefix(e.name, top+"/")
	}
	seen := map[string]bool{}
	left := maxBytes
	for _, e := range entries {
		if inFolder {
			e.name = strings.TrimPrefix(e.name, top+"/")
		}
		if seen[e.name] {
			return problem("zip.twice", "file", e.name)
		}
		seen[e.name] = true
		r, err := e.file.Open()
		if errors.Is(err, zip.ErrAlgorithm) {
			return problem("zip.compression")
		}
		if err != nil {
			return problem("zip.damaged")
		}
		n, err := save(into, e.name, r, left)
		r.Close()
		if err != nil {
			return err
		}
		left -= n
	}
	if !seen["index.html"] {
		return problem("zip.noIndex")
	}
	return nil
}

// entryName returns the file's path in the site, or an error for one that is not safe.
func entryName(f *zip.File) (string, error) {
	name := f.Name
	if !utf8.ValidString(name) { // older tools use the original ZIP character set
		if s, err := charmap.CodePage437.NewDecoder().String(name); err == nil {
			name = s
		}
	}
	name = norm.NFC.String(strings.TrimPrefix(strings.TrimSuffix(name, "/"), "./"))
	if len(name) > maxPath || strings.Count(name, "/") >= maxDepth {
		return "", problem("zip.deep")
	}
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\\x00") {
		return "", problem("zip.badName", "file", strconv.Quote(f.Name))
	}
	return name, nil
}

// clutter reports whether the file is hidden or was added by the computer that made the ZIP.
func clutter(name string) bool {
	for part := range strings.SplitSeq(name, "/") {
		if strings.HasPrefix(part, ".") || part == "__MACOSX" {
			return true
		}
	}
	base := strings.ToLower(path.Base(name))
	return base == "thumbs.db" || base == "desktop.ini"
}

// save writes one file and stops at the limit. It counts what it really writes, because a ZIP can
// lie about its sizes.
func save(into *os.Root, name string, r io.Reader, limit int64) (int64, error) {
	badName := func(err error) bool {
		return errors.Is(err, fs.ErrExist) || errors.Is(err, syscall.ENOTDIR) || errors.Is(err, syscall.EISDIR) ||
			errors.Is(err, syscall.ENAMETOOLONG)
	}
	err := into.MkdirAll(path.Dir(name), 0o755)
	var f *os.File
	if err == nil {
		f, err = into.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	}
	if badName(err) {
		return 0, problem("zip.clash", "file", name)
	}
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, io.LimitReader(readErrors{r}, limit+1))
	err = errors.Join(err, f.Close())
	var bad damaged
	switch {
	case errors.As(err, &bad):
		return n, problem("zip.damaged")
	case err != nil:
		return n, err
	case n > limit:
		return n, problem("zip.large", "mb", maxUnpacked>>20)
	}
	return n, nil
}

// readErrors marks errors from reading the ZIP, to tell them from a full disk.
type readErrors struct{ r io.Reader }

type damaged struct{ error }

func (r readErrors) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if err != nil && err != io.EOF {
		err = damaged{err}
	}
	return n, err
}
