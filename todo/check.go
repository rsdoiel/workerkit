package todo

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rsdoiel/workerkit/todo/github"
)

/** SectionReport is what Check found under one GitHub or Project heading.
 *
 * Fields:
 *   Line    (int)    — the heading's line in TODO.md.
 *   Heading (string) — the heading text, without "## ".
 *   Repo    (string) — the repository a GitHub heading names; for a plain
 *                      "## GitHub" the origin remote's; empty for a Project heading.
 *   Linked, New, Local (int) — items with "issue" and a number, with "issue #?",
 *                      and checkbox items with no reference.
 */
type SectionReport struct {
	Line               int
	Heading            string
	Repo               string
	Linked, New, Local int
}

/** Report is the result of Check.
 *
 * Fields:
 *   Sections ([]SectionReport) — one per GitHub or Project heading, in file order.
 *   Notes    ([]string)        — valid things that were probably not meant.
 *   Linked, New, Local (int)   — the totals over Sections.
 */
type Report struct {
	Sections           []SectionReport
	Notes              []string
	Linked, New, Local int
}

/** Check reads the TODO.md in dir and reports what is tied to GitHub, without
 * calling gh and without writing anything. It applies the same checks as
 * todo sync does before it sends anything, so a file Check accepts is one sync
 * can read. A file with no GitHub linkage is fine.
 *
 * Parameters:
 *   dir    (string) — the directory holding TODO.md.
 *   origin (func)   — reads the host and OWNER/REPO of the origin remote for a
 *                     plain "## GitHub" heading; github.Origin when nil.
 *
 * Returns:
 *   *Report — what was found.
 *   error   — ErrMissing when TODO.md is missing; a *ParseError (wrapped) when
 *             it is malformed; github.ErrNoRemote when a plain "## GitHub" has
 *             no origin.
 *
 * Example:
 *   r, err := todo.Check(".", nil)
 *   fmt.Print(r)
 */
func Check(dir string, origin func(dir string) (host, repo string, err error)) (*Report, error) {
	src, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMissing, err)
	}
	doc, err := Parse(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", FileName, err)
	}
	s := &Syncer{Dir: dir, Origin: origin}
	if s.Origin == nil {
		s.Origin = github.Origin
	}
	repos, _, err := s.resolve(doc)
	if err != nil {
		return nil, err
	}
	r := &Report{}
	for _, sec := range doc.Sections() {
		if sec.Source.Kind != SourceGitHub && sec.Source.Kind != SourceProject {
			if w := strings.Fields(sec.Heading); len(w) > 0 && w[0] != "GitHub" && w[0] != "Project" &&
				(strings.EqualFold(w[0], "github") || strings.EqualFold(w[0], "project")) {
				r.Notes = append(r.Notes, fmt.Sprintf("line %d: \"## %s\" is not read as a GitHub or Project heading (the words are GitHub and Project)", sec.Line, sec.Heading))
			}
			continue
		}
		sr := SectionReport{Line: sec.Line, Heading: sec.Heading, Repo: repos[sec]}
		for _, it := range sec.Items {
			switch {
			case it.Ref == nil:
				sr.Local++
			case it.Ref.New:
				sr.New++
			default:
				sr.Linked++
			}
		}
		if len(sec.Items) == 0 {
			r.Notes = append(r.Notes, fmt.Sprintf("line %d: \"## %s\" has no items", sec.Line, sec.Heading))
		}
		r.Sections = append(r.Sections, sr)
		r.Linked += sr.Linked
		r.New += sr.New
		r.Local += sr.Local
	}
	return r, nil
}

// String is the report as `todo check` prints it: a line per heading, the
// notes, and the linkage line.
func (r *Report) String() string {
	var b strings.Builder
	for _, sr := range r.Sections {
		name := sr.Heading
		if sr.Heading == "GitHub" {
			name = "GitHub (" + sr.Repo + ")"
		}
		fmt.Fprintf(&b, "line %d  ## %s  %d linked, %d new, %d local\n", sr.Line, name, sr.Linked, sr.New, sr.Local)
	}
	for _, n := range r.Notes {
		fmt.Fprintf(&b, "note: %s\n", n)
	}
	if r.Linked+r.New == 0 {
		b.WriteString("linkage: none, sync would send nothing\n")
	} else {
		fmt.Fprintf(&b, "linkage: %d linked, %d new; %d local items under those headings\n", r.Linked, r.New, r.Local)
	}
	return b.String()
}
