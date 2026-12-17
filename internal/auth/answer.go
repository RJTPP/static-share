package auth

import (
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// CleanAnswer makes answers that mean the same look the same: it ignores extra spaces and the
// different ways to type the same letter. Capitals count only when the answer has to be exact.
func CleanAnswer(s string, exact bool) string {
	s = norm.NFKC.String(strings.ToValidUTF8(s, ""))
	if !exact {
		s = cases.Fold().String(s)
	}
	return strings.Join(strings.Fields(norm.NFKC.String(s)), " ")
}
