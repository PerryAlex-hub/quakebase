package report

import (
	"fmt"
	"io"
	"strings"
)

const markdownLimit = 20000

func (r Report) WriteMarkdown(w io.Writer, name string) {
	name = strings.ReplaceAll(name, "`", "")
	problems := r.Problems()
	switch len(problems) {
	case 0:
		fmt.Fprintf(w, "### ✅ `%s` passed\n\n", name)
	case 1:
		fmt.Fprintf(w, "### ❌ `%s` has 1 problem\n\n", name)
	default:
		fmt.Fprintf(w, "### ❌ `%s` has %d problems\n\n", name, len(problems))
	}
	if len(problems) > 0 {
		fmt.Fprintf(w, "%s\n\n", codeBlock("- "+strings.Join(problems, "\n- ")))
	}

	var full strings.Builder
	r.Write(&full)
	fmt.Fprintf(w, "<details>\n<summary>Full report</summary>\n\n%s\n\n</details>\n\n", codeBlock(full.String()))
	fmt.Fprintln(w, "Measured on a temporary database. Treat the times as estimates.")
}

func codeBlock(text string) string {
	if len(text) > markdownLimit {
		text = strings.ToValidUTF8(text[:markdownLimit], "") + "\n(cut short, see the job log)"
	}
	// The fence must be longer than any backticks inside, or the text could break out of it.
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	return fence + "text\n" + strings.Trim(text, "\n") + "\n" + fence
}
