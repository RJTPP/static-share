package words

import (
	"regexp"
	"testing"
)

func TestT(t *testing.T) {
	for _, tt := range []struct {
		want, key string
		args      []any
	}{
		{"1 file", "app.files", []any{"n", 1}},
		{"12 files", "app.files", []any{"n", 12}},
		{"0 files", "app.files", []any{"n", 0}},
		{"“{n}” uses this link.", "link.taken", []any{"name", "{n}", "n", 3}}, // what is filled in stays as it is
		{"no.such", "no.such", nil},
	} {
		if got := T(tt.key, tt.args...); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.key, got, tt.want)
		}
	}
}

// TestForms checks that both forms of a text have the same gaps, apart from the number.
func TestForms(t *testing.T) {
	gaps := func(s string) map[string]bool {
		all := map[string]bool{}
		for _, m := range regexp.MustCompile(`\{(\w+)\}`).FindAllString(s, -1) {
			all[m] = true
		}
		delete(all, "{n}")
		return all
	}
	for key, f := range all {
		if f.Other == "" {
			t.Errorf("%s is empty", key)
		}
		if f.One == "" {
			continue
		}
		one, other := gaps(f.One), gaps(f.Other)
		for gap := range other {
			if !one[gap] {
				t.Errorf("%s: %s is missing from the form for one", key, gap)
			}
		}
	}
}
