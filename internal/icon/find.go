package icon

import (
	"bytes"
	"cmp"
	"io"
	"net/url"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/text/unicode/norm"
)

// usual lists the names that sites commonly give their icon.
var usual = []string{
	"apple-touch-icon.png", "apple-touch-icon-precomposed.png", "favicon.svg", "icon.svg", "icon-512.png",
	"icon-192.png", "favicon.png", "icon.png", "favicon.ico",
}

// Find returns the site's own icon and its file name. It returns nil when there is none that can
// be used. Home screen icons come first, because they are large and made for a tile.
func Find(site *os.Root) (*Icon, string) {
	for _, name := range append(named(site), usual...) {
		info, err := site.Stat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() > MaxBytes {
			continue
		}
		data, err := site.ReadFile(name)
		if err != nil {
			continue
		}
		found, err := Read(data)
		if err != nil {
			continue
		}
		return found, name
	}
	return nil, ""
}

// named returns the icons that the main page names, the best first.
func named(site *os.Root) []string {
	f, err := site.Open("index.html")
	if err != nil {
		return nil
	}
	defer f.Close()
	page, err := io.ReadAll(io.LimitReader(f, 1<<20)) // the head is at the start
	if err != nil {
		return nil
	}

	type candidate struct {
		name string
		rank int
	}
	var all []candidate
	base := &url.URL{Scheme: "site", Host: "site", Path: "/index.html"}
	hasBase := false
	z := html.NewTokenizer(bytes.NewReader(page))
	for {
		kind := z.Next()
		if kind == html.ErrorToken || len(all) == 20 {
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		t := z.Token()
		if t.Data == "base" && !hasBase {
			if u, err := base.Parse(attribute(t, "href")); err == nil && attribute(t, "href") != "" {
				base, hasBase = u, true
			}
		}
		if t.Data != "link" {
			continue
		}
		rel := strings.Fields(strings.ToLower(attribute(t, "rel")))
		apple := slices.Contains(rel, "apple-touch-icon") || slices.Contains(rel, "apple-touch-icon-precomposed")
		if !apple && !slices.Contains(rel, "icon") {
			continue
		}
		name, ok := inSite(base, attribute(t, "href"))
		if !ok {
			continue
		}
		rank := side(attribute(t, "sizes"))
		switch {
		case apple:
			rank += 200_000
		case strings.EqualFold(path.Ext(name), ".svg"):
			rank += 100_000
		}
		all = append(all, candidate{name, rank})
	}
	slices.SortStableFunc(all, func(a, b candidate) int { return cmp.Compare(b.rank, a.rank) })
	names := make([]string, len(all))
	for i, c := range all {
		names[i] = c.name
	}
	return names
}

// inSite turns an address on the main page into a file name in the site. base is where the page's
// relative addresses start.
func inSite(base *url.URL, address string) (string, bool) {
	u, err := base.Parse(address)
	if err != nil || address == "" || u.Scheme != "site" || u.Host != "site" {
		return "", false
	}
	return path.Clean("/" + norm.NFC.String(u.Path))[1:], true
}

// side reads the first number of a value such as "192x192".
func side(sizes string) int {
	first, _, _ := strings.Cut(strings.ToLower(sizes), "x")
	n, _ := strconv.Atoi(first)
	return min(max(n, 0), 10_000)
}
