package todo

import (
	"regexp"
	"strings"
)

var (
	newlinesRe   = regexp.MustCompile(`\s*[\r\n]+\s*`)
	titleMarkRes = []*regexp.Regexp{
		regexp.MustCompile(`^#{1,6}(?: +|$)`),
		regexp.MustCompile(`^>[ \t]*`),
		regexp.MustCompile(`^[-+*](?: +|$)`),
		regexp.MustCompile(`^\d{1,9}\.(?: +|$)`),
		regexp.MustCompile(`^\[[ xX]\](?: +|$)`),
	}
	numberedRe = regexp.MustCompile(`^\d+\.`)
)

/** FormatTitle returns a GitHub issue title as it is written in TODO.md: one
 * line, with leading text that CommonMark reads as block markup removed. The
 * markers are `#` to `######`, `>`, `-`, `+`, `*`, a number and `.`, and `[ ]`
 * or `[x]`, each with the spaces after it, repeated until none is left.
 * A marker not followed by a space (`-foo`, `#42`, `1.5`) is not markup and
 * stays. Sync compares titles after this, so an unchanged issue is not
 * reported as changed on every run.
 *
 * Parameters:
 *   title (string) — the title as GitHub has it.
 *
 * Returns:
 *   string — the one-line title.
 *
 * Example:
 *   todo.FormatTitle("# Fix the build") // "Fix the build"
 */
func FormatTitle(title string) string {
	title = strings.TrimSpace(newlinesRe.ReplaceAllString(strings.TrimSpace(title), " "))
	for changed := true; changed; {
		changed = false
		for _, re := range titleMarkRes {
			if loc := re.FindStringIndex(title); loc != nil {
				title = strings.TrimSpace(title[loc[1]:])
				changed = true
			}
		}
	}
	return title
}

/** FormatBody splits a GitHub issue body into lines: line endings removed,
 * whitespace-only lines emptied, and blank lines at the start and end dropped.
 *
 * Parameters:
 *   body (string) — the body as GitHub has it.
 *
 * Returns:
 *   []string — the lines; nil for an empty body.
 *
 * Example:
 *   lines := todo.FormatBody("intro\r\n\r\n- [ ] task\r\n")
 */
func FormatBody(body string) []string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(strings.ReplaceAll(body, "\r", "\n"), "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			lines[i] = ""
		}
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return nil
	}
	return lines
}

// looksLikeMarkup reports whether a body line starts, after any indent, with
// a character CommonMark could read as a heading, quote or list marker.
func looksLikeMarkup(line string) bool {
	t := strings.TrimLeft(line, " ")
	if t == "" {
		return false
	}
	switch t[0] {
	case '#', '>', '-', '+', '*':
		return true
	}
	return numberedRe.MatchString(t)
}

func isFenceText(line string) bool { return isFence(strings.TrimLeft(line, " ")) }

// escapeBody returns the lines as they are written after the six column
// indent: a line that looks like markup, outside a fenced block, gets four
// more columns so it stays a plain continuation of the item.
func escapeBody(body []string) []string {
	out := make([]string, len(body))
	inFence := false
	for i, l := range body {
		switch {
		case strings.TrimSpace(l) == "":
			out[i] = ""
		case isFenceText(l):
			inFence = !inFence
			out[i] = l
		case !inFence && looksLikeMarkup(l):
			out[i] = "    " + l
		default:
			out[i] = l
		}
	}
	return out
}

// unescapeBody undoes escapeBody for lines read from a file, after the six
// column indent has been removed. A markup-looking line outside a fence was
// always written with four extra columns, so they are taken off.
func unescapeBody(body []string) []string {
	out := make([]string, len(body))
	inFence := false
	for i, l := range body {
		switch {
		case isFenceText(l):
			inFence = !inFence
			out[i] = l
		case !inFence && strings.HasPrefix(l, "    ") && looksLikeMarkup(l):
			out[i] = l[4:]
		default:
			out[i] = l
		}
	}
	return out
}

/** SameAs reports whether the item already holds this issue title and body,
 * comparing after FormatTitle and FormatBody, so sync can tell an unchanged
 * issue from a changed one.
 *
 * Parameters:
 *   title (string) — the issue title as GitHub has it.
 *   body  (string) — the issue body as GitHub has it.
 *
 * Returns:
 *   bool — true when the item's title and body match.
 *
 * Example:
 *   if !item.SameAs(issue.Title, issue.Body) { item.SetTitleBody(...) }
 */
func (it *Item) SameAs(title, body string) bool {
	if it.Title != FormatTitle(title) {
		return false
	}
	want := FormatBody(body)
	if len(want) != len(it.Body) {
		return false
	}
	for i := range want {
		if want[i] != it.Body[i] {
			return false
		}
	}
	return true
}
