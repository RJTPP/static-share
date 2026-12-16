// Package words holds every word that the app shows. The owner's pages, the visitor's pages and the
// server's messages use the same file, so another language is one more file with the same keys.
package words

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

//go:embed en.json
var file []byte

// ForAI is the text that explains templates to an AI assistant. The owner copies it.
//
//go:embed en.ai.txt
var ForAI []byte

// File returns the words as JSON, for the browser.
func File() []byte { return file }

// all maps "section.name" to the text. A text that depends on a number has two forms.
var all = func() map[string]forms {
	var sections map[string]map[string]forms
	if err := json.Unmarshal(file, &sections); err != nil {
		panic("words: " + err.Error())
	}
	m := map[string]forms{}
	for section, texts := range sections {
		for name, f := range texts {
			m[section+"."+name] = f
		}
	}
	return m
}()

type forms struct{ One, Other string }

func (f *forms) UnmarshalJSON(b []byte) error {
	if b[0] == '"' {
		return json.Unmarshal(b, &f.Other)
	}
	type plain forms
	return json.Unmarshal(b, (*plain)(f))
}

// Has reports whether there is a text with this key.
func Has(key string) bool { _, ok := all[key]; return ok }

// Keys returns all keys.
func Keys() []string { return slices.Sorted(maps.Keys(all)) }

// T returns a text. The arguments are names and values: T("upload.tooLarge", "mb", 95) fills in
// {mb}. The value of n chooses between the form for one and the form for many.
func T(key string, args ...any) string {
	f, ok := all[key]
	if !ok {
		return key
	}
	text := f.Other
	for i := 0; i+1 < len(args); i += 2 {
		if args[i] == "n" && fmt.Sprint(args[i+1]) == "1" && f.One != "" {
			text = f.One
		}
	}
	pairs := make([]string, 0, len(args))
	for i := 0; i+1 < len(args); i += 2 {
		pairs = append(pairs, "{"+fmt.Sprint(args[i])+"}", fmt.Sprint(args[i+1]))
	}
	return strings.NewReplacer(pairs...).Replace(text)
}
