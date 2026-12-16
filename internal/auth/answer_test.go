package auth

import "testing"

func TestCleanAnswer(t *testing.T) {
	same := [][2]string{
		{"  Central   Park ", "central park"},
		{"CAFÉ", "café"},                // an accent as a separate character
		{"Ｐａｒｋ", "park"},                 // full-width letters
		{"Straße", "STRASSE"},            // one letter that becomes two
		{"นํา", "นำ"},                    // one vowel typed in two ways
		{"central park", "central　park"}, // unusual spaces
		{"パーク", "パーク"},                  // a mark as a separate character
	}
	for _, s := range same {
		if a, b := CleanAnswer(s[0]), CleanAnswer(s[1]); a != b {
			t.Errorf("%q and %q differ: %q, %q", s[0], s[1], a, b)
		}
	}
	for _, s := range [][2]string{{"centralpark", "central park"}, {"cafe", "café"}, {"", "x"}} {
		if CleanAnswer(s[0]) == CleanAnswer(s[1]) {
			t.Errorf("%q and %q should differ", s[0], s[1])
		}
	}
}
