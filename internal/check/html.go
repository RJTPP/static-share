package check

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
	"golang.org/x/net/html"
)

// linkAttributes lists the attributes that make a browser load or open something.
var linkAttributes = map[string]string{
	"a": "href", "area": "href", "link": "href imagesrcset", "img": "src srcset", "source": "src srcset",
	"script": "src", "iframe": "src", "audio": "src", "video": "src poster", "track": "src",
	"embed": "src", "object": "data", "input": "src", "image": "href xlink:href", "use": "href xlink:href",
	"body": "background",
}

// html finds the links in a page, including its inline styles and scripts.
func (f *file) html() {
	f.findBase()
	raw := "" // the element whose text comes next: style or script
	f.tokens(func(at int, kind html.TokenType, name string, text []byte) {
		if kind == html.TextToken {
			switch raw {
			case "style":
				f.css(at, text, "<style> ", true)
			case "script":
				f.script(at, text)
			}
			return
		}
		raw = ""
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			return
		}
		if kind == html.StartTagToken && (name == "style" || name == "script") {
			raw = name
		}
		f.tag(at, name, text)
	})
}

func (f *file) tag(at int, name string, text []byte) {
	attributes := attributes(text)
	snippet := shorten(string(text))
	value := func(want string) string {
		for _, a := range attributes {
			if a.name == want {
				return html.UnescapeString(string(text[a.start:a.end]))
			}
		}
		return ""
	}
	if name == "link" {
		if target, ok := f.target(strings.TrimSpace(value("href"))); ok && value("integrity") != "" {
			f.protected[target] = true
		}
		rel := strings.ToLower(value("rel"))
		if !strings.Contains(rel, "stylesheet") && (strings.Contains(rel, "canonical") || strings.Contains(rel, "alternate") || strings.Contains(rel, "preconnect")) {
			return
		}
	}
	for _, a := range attributes {
		raw := string(text[a.start:a.end])
		switch {
		case a.name == "style":
			f.css(at+a.start, []byte(quotes.ReplaceAllStringFunc(raw, func(q string) string {
				// Spaces keep every position the same; CSS ignores them here.
				return strings.Repeat(" ", len(q)-1) + `"`
			})), "style: ", true)
		case !strings.Contains(" "+linkAttributes[name]+" ", " "+a.name+" "):
		case strings.HasSuffix(a.name, "srcset"):
			for _, c := range candidates(raw) {
				f.link(raw[c[0]:c[1]], at+a.start+c[0], snippet, true)
			}
		default:
			// Escapes such as &amp; stay as they are, because only the first / can change.
			f.link(html.UnescapeString(raw), at+a.start, snippet, strings.HasPrefix(strings.TrimSpace(raw), "/"))
		}
	}
}

// quotes are the ways to write a quote mark inside an attribute.
var quotes = regexp.MustCompile(`&quot;|&#34;|&#39;|&apos;`)

// findBase handles <base href>, which changes where the page's relative links start.
func (f *file) findBase() {
	found := false
	f.tokens(func(at int, kind html.TokenType, name string, text []byte) {
		if found || name != "base" || kind == html.EndTagToken {
			return
		}
		for _, a := range attributes(text) {
			if a.name != "href" {
				continue
			}
			found = true
			raw := string(text[a.start:a.end])
			target, ok := f.target(strings.TrimSpace(raw))
			if !ok {
				f.away = raw != "" && raw[0] != '#' && raw[0] != '?'
				return
			}
			folder := "."
			if i := strings.LastIndex(target, "/"); i >= 0 {
				folder = target[:i]
			}
			if strings.HasPrefix(raw, "/") && f.folders[folder] {
				f.links = append(f.links, link{
					kind: Root, text: raw, slash: at + a.start, up: climb(f.base, raw[1:]),
					snippet: shorten(string(text)), fixable: true,
				})
			}
			f.base = folder
			return
		}
	})
}

// tokens reads the page piece by piece. at is where each piece starts.
func (f *file) tokens(visit func(at int, kind html.TokenType, name string, text []byte)) {
	z := html.NewTokenizer(bytes.NewReader(f.text))
	at := 0
	for {
		kind := z.Next()
		text := bytes.Clone(z.Raw())
		if kind == html.ErrorToken {
			return
		}
		name, _ := z.TagName()
		visit(at, kind, strings.ToLower(string(name)), text)
		at += len(text)
	}
}

type attribute struct {
	name       string
	start, end int // the value's place in the tag
}

// attributes finds the attribute values in a start tag, following the HTML standard.
func attributes(tag []byte) []attribute {
	space := func(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }
	var all []attribute
	i, n := 1, len(tag)
	if n > 0 && tag[n-1] == '>' {
		n--
	}
	for i < n && !space(tag[i]) && tag[i] != '/' {
		i++
	}
	for i < n {
		for i < n && (space(tag[i]) || tag[i] == '/') {
			i++
		}
		start := i
		for i < n && !space(tag[i]) && tag[i] != '/' && (tag[i] != '=' || i == start) {
			i++
		}
		a := attribute{name: strings.ToLower(string(tag[start:i]))}
		for i < n && space(tag[i]) {
			i++
		}
		if i >= n || tag[i] != '=' {
			continue
		}
		i++
		for i < n && space(tag[i]) {
			i++
		}
		if i < n && (tag[i] == '"' || tag[i] == '\'') {
			quote := tag[i]
			i++
			a.start = i
			for i < n && tag[i] != quote {
				i++
			}
			a.end = i
			i++
		} else {
			a.start = i
			for i < n && !space(tag[i]) {
				i++
			}
			a.end = i
		}
		all = append(all, a)
	}
	return all
}

// candidates finds the addresses in a srcset value.
func candidates(s string) [][2]int {
	var all [][2]int
	for i := 0; i < len(s); {
		for i < len(s) && strings.IndexByte(" \t\r\n\f,", s[i]) >= 0 {
			i++
		}
		start := i
		for i < len(s) && strings.IndexByte(" \t\r\n\f", s[i]) < 0 {
			i++
		}
		end := i
		if strings.HasSuffix(s[start:end], ",") {
			end = start + len(strings.TrimRight(s[start:end], ","))
		} else if next := strings.IndexByte(s[i:], ','); next >= 0 {
			i += next
		} else {
			i = len(s)
		}
		if end > start {
			all = append(all, [2]int{start, end})
		}
	}
	return all
}

// css finds url(...) and @import in a stylesheet or an inline style.
func (f *file) css(at int, text []byte, where string, canFix bool) {
	l := css.NewLexer(parse.NewInputBytes(bytes.Clone(text)))
	importing := false
	for {
		kind, token := l.Next()
		if kind == css.ErrorToken {
			return
		}
		switch kind {
		case css.AtKeywordToken:
			importing = strings.EqualFold(string(token), "@import")
		case css.SemicolonToken, css.LeftBraceToken:
			importing = false
		case css.URLToken:
			f.cssLink(string(token), 4, 1, at, where, canFix)
		case css.StringToken:
			if importing {
				f.cssLink(string(token), 0, 0, at, where, canFix)
			}
		}
		at += len(token)
	}
}

// cssLink takes the address out of url("...") or "...".
func (f *file) cssLink(token string, before, after, at int, where string, canFix bool) {
	if len(token) < before+after {
		return
	}
	inner := token[before : len(token)-after]
	trimmed := strings.TrimLeft(inner, " \t\r\n\f")
	at += before + len(inner) - len(trimmed)
	address := strings.TrimRight(trimmed, " \t\r\n\f")
	if len(address) > 1 && (address[0] == '"' || address[0] == '\'') && address[len(address)-1] == address[0] {
		address = address[1 : len(address)-1]
		at++
	}
	f.link(address, at, where+token[:min(len(token), 1000)], canFix)
}

// scriptPaths matches text in quotes that starts with one slash.
var scriptPaths = regexp.MustCompile("[\"'`](/[^/\"'`\\s\\\\][^\"'`\\s\\\\]{0,300})[\"'`]")

// script finds the paths of the site's files in JavaScript.
func (f *file) script(at int, text []byte) {
	for _, m := range scriptPaths.FindAllSubmatchIndex(text, -1) {
		address := string(text[m[2]:m[3]])
		if target, ok := f.target(address); ok && f.files[target] {
			f.links = append(f.links, link{
				kind: Script, text: address, slash: at + m[2],
				snippet: shorten(string(text[max(0, m[0]-40):min(len(text), m[1]+20)])),
			})
		}
	}
}
