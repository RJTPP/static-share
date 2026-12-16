package check

import (
	"fmt"
	"strings"
)

const (
	maxProblems = 20
	maxFiles    = 100
)

// ForAI describes the problems in plain text that the owner can paste into any AI assistant. It
// says what the assistant cannot know, and holds nothing about how the site is shared.
func (r *Report) ForAI() string {
	var b strings.Builder
	b.WriteString(`I'm sharing a small website as a ZIP file. It is served from a subfolder,
like https://example.com/s/abc/, not from the top of the domain.
The app that shares it found these problems:

`)
	for i, p := range r.Problems {
		if i == maxProblems {
			fmt.Fprintf(&b, "...and %d more like these.\n", len(r.Problems)-i+r.More)
			break
		}
		fmt.Fprintf(&b, "%d. %s, line %d: ", i+1, p.File, p.Line)
		switch p.Kind {
		case Missing:
			fmt.Fprintf(&b, "uses %q, but that file is not in the ZIP.\n", p.Link)
		case Script:
			fmt.Fprintf(&b, "this script contains %q. Paths starting with \"/\" do not work in a subfolder.\n", p.Link)
		default:
			fmt.Fprintf(&b, "uses %q. Paths starting with \"/\" do not work in a subfolder.\n", p.Link)
		}
		fmt.Fprintf(&b, "   %s\n", p.Snippet)
	}
	files := r.Files
	more := ""
	if len(files) > maxFiles {
		more = fmt.Sprintf(" and %d more", len(files)-maxFiles)
		files = files[:maxFiles]
	}
	fmt.Fprintf(&b, "\nFiles in the ZIP: %s%s\n", strings.Join(files, ", "), more)
	b.WriteString(`
Please help me fix this. I may not be technical, so go step by step.
If you need a file, tell me which one to send. If this was made with a
build tool such as Vite, tell me which setting to change. I need to end
up with a new ZIP that has index.html at the top.
`)
	return b.String()
}
