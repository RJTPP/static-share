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
		if a, b := CleanAnswer(s[0], false), CleanAnswer(s[1], false); a != b {
			t.Errorf("%q and %q differ: %q, %q", s[0], s[1], a, b)
		}
	}
	for _, s := range [][2]string{{"centralpark", "central park"}, {"cafe", "café"}, {"", "x"}} {
		if CleanAnswer(s[0], false) == CleanAnswer(s[1], false) {
			t.Errorf("%q and %q should differ", s[0], s[1])
		}
	}
}

func TestCleanExactAnswer(t *testing.T) {
	same := [][2]string{
		{"  Pine  Cone ", "Pine Cone"},
		{"Cafe\u0301", "Caf\u00e9"},     // an accent as a separate character
		{"Ｐｉｎｅ", "Pine"},                // full-width letters
		{"น\u0e4dา", "นำ"},              // one vowel typed in two ways
		{"Pine\u3000Cone", "Pine Cone"}, // unusual spaces
	}
	for _, s := range same {
		if a, b := CleanAnswer(s[0], true), CleanAnswer(s[1], true); a != b {
			t.Errorf("%q and %q differ: %q, %q", s[0], s[1], a, b)
		}
	}
	for _, s := range [][2]string{{"pine", "Pine"}, {"ÉTÉ", "été"}, {"Straße", "STRASSE"}, {"ΣΑΣ", "σας"}} {
		if CleanAnswer(s[0], true) == CleanAnswer(s[1], true) {
			t.Errorf("%q and %q should differ", s[0], s[1])
		}
	}
}
