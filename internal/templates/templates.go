// Package templates holds the templates that come with the app. A template turns the owner's answers
// into a site. The browser does that, so the preview and the published site cannot differ.
package templates

import (
	"embed"
	"encoding/json"
	"io/fs"
	"path"
	"strings"
)

//go:embed builtin shared samples
var files embed.FS

// Template is one template with all its text files.
type Template struct {
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	About  string          `json:"about"`
	Kind   string          `json:"kind"`   // personal, work or own
	Uses   []string        `json:"uses"`   // shared parts: viewer, count
	Styles [][2]string     `json:"styles"` // the designs: a short name for the page, and one for people
	Groups json.RawMessage `json:"groups"` // the questions

	Page  string            `json:"page"`  // index.html
	CSS   string            `json:"css"`   // style.css
	JS    string            `json:"js"`    // page.js
	Extra map[string]string `json:"extra"` // other text files that get answers, such as a calendar entry
}

// Part is something that several templates use.
type Part struct {
	CSS string `json:"css"`
	JS  string `json:"js"`
}

// order is how the templates appear.
var order = []string{"event", "birthday", "trip", "album", "portfolio", "project", "links"}

// Builtin returns the templates that come with the app.
var Builtin = func() []Template {
	all := make([]Template, len(order))
	for i, id := range order {
		dir := path.Join("builtin", id)
		t := Template{ID: id, Extra: map[string]string{}}
		if err := json.Unmarshal([]byte(read(dir, "template.json")), &t); err != nil {
			panic("templates: " + id + ": " + err.Error())
		}
		entries, _ := fs.ReadDir(files, dir)
		for _, e := range entries {
			switch name := e.Name(); name {
			case "template.json":
			case "index.html":
				t.Page = read(dir, name)
			case "style.css":
				t.CSS = read(dir, name)
			case "page.js":
				t.JS = read(dir, name)
			default:
				t.Extra[name] = read(dir, name)
			}
		}
		all[i] = t
	}
	return all
}()

// Shared returns the parts by name. Every template uses base.
var Shared = func() map[string]Part {
	all := map[string]Part{}
	entries, _ := fs.ReadDir(files, "shared")
	for _, e := range entries {
		name, ext, _ := strings.Cut(e.Name(), ".")
		p := all[name]
		if ext == "css" {
			p.CSS = read("shared", e.Name())
		} else {
			p.JS = read("shared", e.Name())
		}
		all[name] = p
	}
	return all
}()

// Samples holds the drawings that the app shows as examples. They are never part of a site.
var Samples = func() fs.FS {
	sub, err := fs.Sub(files, "samples")
	if err != nil {
		panic(err)
	}
	return sub
}()

func read(dir, name string) string {
	b, err := files.ReadFile(path.Join(dir, name))
	if err != nil {
		panic(err)
	}
	return string(b)
}
