// Package check looks for links in a site that may not work once it is shared, and fixes the
// common ones. A site is served from a folder, so a link that starts with / misses it.
package check

import (
	"bytes"
	"cmp"
	"io/fs"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Kind says what is wrong with a link.
type Kind string

const (
	// Root is a link in HTML or CSS that starts with / and names a file in the site.
	Root Kind = "root"
	// Script is the same in JavaScript, where it cannot be fixed safely.
	Script Kind = "script"
	// Missing is a link to a file that is not in the site.
	Missing Kind = "missing"
)

// Problem is one link that may not work.
type Problem struct {
	Kind    Kind   `json:"kind"`
	File    string `json:"file"`
	Line    int    `json:"line"`
	Link    string `json:"link"`
	Snippet string `json:"snippet"`
	Fixable bool   `json:"fixable"`
}

// Report is the result of checking a site.
type Report struct {
	Problems []Problem `json:"problems"`
	Files    []string  `json:"files"`
	More     int       `json:"more,omitempty"` // problems that were found but not listed
}

// Fixable counts the problems that Fix can solve.
func (r *Report) Fixable() int {
	n := 0
	for _, p := range r.Problems {
		if p.Fixable {
			n++
		}
	}
	return n
}

// Change is one link that Fix changed.
type Change struct {
	File string `json:"file"`
	Line int    `json:"line"`
	From string `json:"from"`
	To   string `json:"to"`
}

// maxListed is how many problems of each sort a report lists.
const maxListed = 300

// maxFile is the largest file that is read. Real pages and scripts are far smaller.
var maxFile int64 = 16 << 20

// Run checks all files in the site.
func Run(root *os.Root) (*Report, error) {
	s, err := newScan(root)
	if err != nil {
		return nil, err
	}
	err = s.each(func(string, []byte, []link) error { return nil })
	if err != nil {
		return nil, err
	}
	return s.report(), nil
}

// Fix changes links that start with / into relative ones, where their file is in the site.
// Nothing else in the files changes. It can stop halfway, so give it a copy of the files.
func Fix(root *os.Root, write func(name string, data []byte) error) ([]Change, error) {
	s, err := newScan(root)
	if err != nil {
		return nil, err
	}
	var changes []Change
	err = s.each(func(file string, text []byte, links []link) error {
		var out bytes.Buffer
		done := 0
		for _, l := range links {
			if !l.fixable {
				continue
			}
			out.Write(text[done:l.slash])
			out.WriteString(l.up)
			done = l.slash + 1
			changes = append(changes, Change{file, l.line, l.text, l.up + l.text[1:]})
		}
		if done == 0 {
			return nil
		}
		out.Write(text[done:])
		return write(file, out.Bytes())
	})
	return changes, err
}

// link is a link as it stands in a file.
type link struct {
	kind    Kind
	text    string // the address, as written
	slash   int    // where its first / is in the file
	up      string // what replaces that / in a fix
	line    int
	snippet string
	fixable bool
}

type scan struct {
	root      *os.Root
	files     map[string]bool // every file
	folders   map[string]bool
	names     []string
	protected map[string]bool // stylesheets with an integrity value, which a change would break
	unsure    bool            // a page was not read, so any stylesheet could be protected
	problems  []Problem
	seen      map[Problem]bool // without line and snippet
	listed    map[Problem]int  // how many of each sort, with only kind and fixable set
	more      int
}

func newScan(root *os.Root) (*scan, error) {
	s := &scan{root: root, files: map[string]bool{}, folders: map[string]bool{".": true}, protected: map[string]bool{},
		seen: map[Problem]bool{}, listed: map[Problem]int{}}
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			s.folders[name] = true
			return nil
		}
		s.files[name] = true
		s.names = append(s.names, name)
		return nil
	})
	slices.Sort(s.names)
	return s, err
}

// each finds the links in every page, stylesheet and script. Pages come first, because they say
// which stylesheets are protected.
func (s *scan) each(visit func(file string, text []byte, links []link) error) error {
	order := slices.Clone(s.names)
	slices.SortStableFunc(order, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })
	for _, name := range order {
		if rank(name) > 2 {
			break
		}
		info, err := s.root.Stat(name)
		if err != nil {
			return err
		}
		if info.Size() > maxFile {
			s.unsure = s.unsure || rank(name) == 0
			continue
		}
		text, err := s.root.ReadFile(name)
		if err != nil {
			return err
		}
		f := &file{scan: s, name: name, text: text, base: path.Dir(name)}
		switch rank(name) {
		case 0:
			f.html()
		case 1:
			f.css(0, text, "", !s.protected[name] && !s.unsure)
		case 2:
			f.script(0, text)
		}
		slices.SortFunc(f.links, func(a, b link) int { return cmp.Compare(a.slash, b.slash) })
		f.finish()
		for _, l := range f.links {
			s.add(name, l)
		}
		if err := visit(name, text, f.links); err != nil {
			return err
		}
	}
	return nil
}

func rank(name string) int {
	switch strings.ToLower(path.Ext(name)) {
	case ".html", ".htm":
		return 0
	case ".css":
		return 1
	case ".js", ".mjs":
		return 2
	}
	return 3
}

// add records a problem once per file and address.
func (s *scan) add(file string, l link) {
	key, sort := Problem{Kind: l.kind, File: file, Link: l.text, Fixable: l.fixable}, Problem{Kind: l.kind, Fixable: l.fixable}
	if s.seen[key] {
		return
	}
	s.seen[key] = true
	if s.listed[sort] >= maxListed {
		s.more++
		return
	}
	s.listed[sort]++
	s.problems = append(s.problems, Problem{l.kind, file, l.line, l.text, l.snippet, l.fixable})
}

func (s *scan) report() *Report { return &Report{Problems: s.problems, Files: s.names, More: s.more} }

// exists reports whether the client would find a file for this path inside the site.
func (s *scan) exists(name string) bool {
	if name == "" || strings.HasSuffix(name, "/") || s.folders[name] {
		return s.files[path.Join(name, "index.html")]
	}
	return s.files[name] || s.files[name+".html"]
}

// file collects the links in one file.
type file struct {
	*scan
	name  string
	text  []byte
	base  string // the folder that relative links start from
	away  bool   // relative and root links lead to another website
	links []link
}

// link looks at one address. at is where it starts in the file.
func (f *file) link(address string, at int, snippet string, canFix bool) {
	trimmed := strings.TrimLeft(address, " \t\r\n\f")
	at += len(address) - len(trimmed)
	address = strings.TrimRight(trimmed, " \t\r\n\f")
	target, ok := f.target(address)
	if !ok || f.away {
		return
	}
	l := link{text: address, slash: at}
	switch {
	case !f.exists(target):
		l.kind = Missing
	case address[0] == '/':
		l.kind, l.fixable, l.up = Root, canFix, climb(f.base, address[1:])
	default:
		return
	}
	l.snippet = shorten(snippet)
	f.links = append(f.links, l)
}

// target returns the path inside the site that an address means. ok is false for an address that
// leads elsewhere.
func (f *file) target(address string) (name string, ok bool) {
	if address == "" || strings.HasPrefix(address, "//") || strings.ContainsAny(address[:1], "#?{") ||
		strings.ContainsAny(address, "\\<>") {
		return "", false
	}
	raw, _, _ := strings.Cut(address, "#")
	raw, _, _ = strings.Cut(raw, "?")
	if first, _, _ := strings.Cut(raw, "/"); strings.Contains(first, ":") {
		return "", false // https:, data:, mailto:
	}
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		decoded = raw
	}
	decoded = norm.NFC.String(decoded)
	folder := strings.HasSuffix(decoded, "/") || path.Base(decoded) == "." || path.Base(decoded) == ".."
	if strings.HasPrefix(decoded, "/") {
		name = path.Clean(decoded)[1:]
	} else {
		name = path.Join(f.base, decoded)
	}
	if name == "." {
		name = ""
	}
	if folder && name != "" {
		name += "/"
	}
	return name, true
}

// climb returns what replaces the leading / of a root link in a file whose links start from base.
func climb(base, rest string) string {
	if base != "." && base != "" {
		return strings.Repeat("../", strings.Count(base, "/")+1)
	}
	first, _, _ := strings.Cut(rest, "/")
	if first == "" || first[0] == '?' || first[0] == '#' || strings.Contains(first, ":") {
		return "./"
	}
	return ""
}

// finish adds line numbers. The links are in order.
func (f *file) finish() {
	line, done := 1, 0
	for i := range f.links {
		line += bytes.Count(f.text[done:f.links[i].slash], []byte("\n"))
		done = f.links[i].slash
		f.links[i].line = line
	}
}

func shorten(s string) string {
	s = s[:min(len(s), 1000)] // enough for what is shown, and quick for a huge tag
	s = strings.ToValidUTF8(strings.Join(strings.Fields(s), " "), "")
	if r := []rune(s); len(r) > 160 {
		return string(r[:160]) + "…"
	}
	return s
}
