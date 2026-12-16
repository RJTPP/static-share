package admin

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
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

// userError is a problem with the owner's input. Its text is shown to them.
type userError string

func (e userError) Error() string { return string(e) }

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
			return userError("This ZIP file is damaged or incomplete. Make it again and try once more.")
		}
		return unzip(archive, into, maxUnpacked, maxFiles)
	}
	switch strings.ToLower(path.Ext(fileName)) {
	case ".html", ".htm":
		if info.Size() == 0 {
			return userError("This file is empty.")
		}
		_, err := save(into, "index.html", f, maxUnpacked)
		return err
	case ".zip":
		return userError("This ZIP file is damaged, empty or not really a ZIP file. Make it again and try once more.")
	}
	return userError("Choose a ZIP file or a single HTML file.")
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
			return userError(fmt.Sprintf("The ZIP contains a shortcut or special file (%s). Replace it with the real file.", name))
		}
		if mode.IsDir() || clutter(name) {
			continue
		}
		if f.Flags&1 != 0 {
			return userError("This ZIP file has a password. Make one without a password; you can ask visitors for one in the site's settings instead.")
		}
		if entries = append(entries, entry{name, f}); len(entries) > maxCount {
			return userError(fmt.Sprintf("The ZIP has more than %d files.", maxCount))
		}
		for dir := path.Dir(name); dir != "." && !folders[dir]; dir = path.Dir(dir) {
			if folders[dir] = true; len(folders) > maxCount {
				return userError(fmt.Sprintf("The ZIP has more than %d folders.", maxCount))
			}
		}
	}
	if len(entries) == 0 {
		return userError("The ZIP has no files in it.")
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
			return userError(fmt.Sprintf("The ZIP has two files named %s.", e.name))
		}
		seen[e.name] = true
		r, err := e.file.Open()
		if errors.Is(err, zip.ErrAlgorithm) {
			return userError("This ZIP file uses a compression type that is not supported. Make a standard ZIP file.")
		}
		if err != nil {
			return userError("This ZIP file is damaged or incomplete. Make it again and try once more.")
		}
		n, err := save(into, e.name, r, left)
		r.Close()
		if err != nil {
			return err
		}
		left -= n
	}
	if !seen["index.html"] {
		return userError("There is no index.html at the top of the ZIP. Name your main page index.html and put it outside any folder.")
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
		return "", userError("The ZIP has folders inside folders too many times, or a very long file name. Make it simpler and try again.")
	}
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\\x00") {
		return "", userError(fmt.Sprintf("The ZIP contains a file name that is not allowed (%q).", f.Name))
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
		return 0, userError(fmt.Sprintf("The file name %s is too long or clashes with another one.", name))
	}
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, io.LimitReader(readErrors{r}, limit+1))
	err = errors.Join(err, f.Close())
	var bad damaged
	switch {
	case errors.As(err, &bad):
		return n, userError("This ZIP file is damaged or incomplete. Make it again and try once more.")
	case err != nil:
		return n, err
	case n > limit:
		return n, userError(fmt.Sprintf("The files are larger than %d MB once unpacked.", maxUnpacked>>20))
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
