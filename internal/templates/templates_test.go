package templates

import (
	"encoding/json"
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

type question struct {
	Key, Label, Type, Item string
	Sample                 any
	Cols                   []struct{ Key, Type string }
	Options                [][2]string
	If                     string
}

var kinds = map[string]bool{"text": true, "long": true, "date": true, "time": true, "list": true, "choice": true, "photo": true,
	"place": true, "phone": true, "url": true, "email": true, "rows": true}

// TestBuiltin checks that every template is complete and that its parts fit together.
func TestBuiltin(t *testing.T) {
	designs := 0
	for _, one := range Builtin {
		if one.Name == "" || one.About == "" || one.Page == "" || one.CSS == "" || one.Kind != "personal" && one.Kind != "work" {
			t.Errorf("%s is not complete", one.ID)
		}
		for _, name := range one.Uses {
			if _, ok := Shared[name]; !ok {
				t.Errorf("%s uses %q, which does not exist", one.ID, name)
			}
		}
		for _, s := range one.Styles {
			designs++
			if !strings.Contains(one.CSS, "."+s[0]+" ") {
				t.Errorf("%s: no styles for the design %q", one.ID, s[0])
			}
		}
		var groups []struct {
			Name      string
			Questions []question
		}
		if err := json.Unmarshal(one.Groups, &groups); err != nil {
			t.Fatalf("%s: %v", one.ID, err)
		}
		all := one.Page
		for _, text := range one.Extra {
			all += text
		}
		keys := map[string]bool{}
		for _, g := range groups {
			for _, q := range g.Questions {
				if g.Name == "" || q.Key == "" || !kinds[q.Type] || q.Type != "rows" && q.Label == "" || q.Sample == nil && q.Type != "photo" {
					t.Errorf("%s: the question %+v is not complete", one.ID, q)
				}
				if keys[q.Key] || q.If != "" && !keys[q.If] {
					t.Errorf("%s: %s is there twice, or depends on a later question", one.ID, q.Key)
				}
				keys[q.Key] = true
				for _, c := range q.Cols {
					if !kinds[c.Type] || !regexp.MustCompile(`\{\{#?`+c.Key+`\b`).MatchString(all) {
						t.Errorf("%s: %s.%s is not on the page", one.ID, q.Key, c.Key)
					}
				}
				sample, _ := json.Marshal(q.Sample)
				for _, m := range regexp.MustCompile(`samples/[a-z]+\.svg`).FindAllString(string(sample), -1) {
					if _, err := fs.Stat(Samples, strings.TrimPrefix(m, "samples/")); err != nil {
						t.Errorf("%s: no picture %s", one.ID, m)
					}
				}
			}
		}
		if opened, closed := strings.Count(all, "{{#")+strings.Count(all, "{{^"), strings.Count(all, "{{/"); opened != closed {
			t.Errorf("%s: %d parts are opened and %d closed", one.ID, opened, closed)
		}
		if strings.Contains(one.Page, "samples/") {
			t.Errorf("%s: an example picture is part of the page", one.ID)
		}
	}
	if len(Builtin) != 7 || designs != 16 {
		t.Errorf("%d templates with %d designs", len(Builtin), designs)
	}
}

// TestSamplesAreDrawings checks that the examples hold nothing but shapes.
func TestSamplesAreDrawings(t *testing.T) {
	err := fs.WalkDir(Samples, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(Samples, name)
		if text := strings.ToLower(string(b)); strings.Contains(text, "<script") || strings.Contains(text, "<image") || strings.Contains(text, "href") {
			t.Errorf("%s holds more than shapes", name)
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
}
