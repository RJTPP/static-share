package auth

import (
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// CleanAnswer makes answers that mean the same look the same: it ignores capitals, extra spaces
// and the different ways to type the same letter.
func CleanAnswer(s string) string {
	s = cases.Fold().String(norm.NFKC.String(strings.ToValidUTF8(s, "")))
	return strings.Join(strings.Fields(norm.NFKC.String(s)), " ")
}
