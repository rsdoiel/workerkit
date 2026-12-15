package todo

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

/** SourceKind says where the items under a heading come from. */
type SourceKind int

const (
	// SourceLocal items are notes; they are never synchronized.
	SourceLocal SourceKind = iota
	// SourceGitHub items belong to a GitHub repository (`## GitHub [OWNER/REPO]`).
	SourceGitHub
	// SourceProject items belong to a GitHub Project (`## Project OWNER/N [@ASSIGNEE]`).
	SourceProject
)

/** Source is what a second level heading names. It is comparable.
 *
 * Fields:
 *   Kind   (SourceKind) — local, GitHub or Project.
 *   Repo   (string)     — "OWNER/REPO" for `## GitHub OWNER/REPO`; empty for a
 *                         plain `## GitHub` (the origin remote decides).
 *   Owner  (string)     — the owner for `## Project OWNER/N`.
 *   Number (int)        — the project number for `## Project OWNER/N`.
 *   Assignee (string)   — the optional `@LOGIN` or `@me` after the project, as written; empty for none.
 */
type Source struct {
	Kind     SourceKind
	Repo     string
	Owner    string
	Number   int
	Assignee string
}

/** Ref is the issue an item is synchronized with.
 *
 * Fields:
 *   Repo   (string) — "OWNER/REPO" when the item names one (`issue OWNER/REPO#N`),
 *                     else empty (the heading's repository).
 *   Number (int)    — the issue number; zero when New.
 *   New    (bool)   — `issue #?`: the issue does not exist on GitHub yet.
 */
type Ref struct {
	Repo   string
	Number int
	New    bool
}

// String writes the reference as it appears after "issue ": "#7", "a/b#7", "#?".
func (r Ref) String() string {
	if r.New {
		return r.Repo + "#?"
	}
	return r.Repo + "#" + strconv.Itoa(r.Number)
}

/** ParseError is a TODO.md that cannot be read, such as a `## GitHub` or
 * `## Project` heading that does not parse. Callers classify it as data (65).
 *
 * Fields:
 *   Line (int)    — the 1-based line number.
 *   Msg  (string) — what is wrong.
 */
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

/** Item is a checkbox list entry.
 *
 * Fields:
 *   Checked  (bool)    — `- [x]` rather than `- [ ]`.
 *   Ref      (*Ref)    — the issue reference; nil for a local item, or one with no reference.
 *   Title    (string)  — the text on the first line, after the reference.
 *   Body     ([]string) — the continuation lines before any child item, dedented.
 *   Children ([]*Item) — child items, read only: changing one does not change the file.
 *   Line     (int)     — the 1-based line the item starts on when parsed; 0 for an item added since.
 */
type Item struct {
	Checked  bool
	Ref      *Ref
	Title    string
	Body     []string
	Children []*Item
	Line     int

	lines      []string // raw lines with their terminators
	indent     int
	childStart int // index in lines of the first child line
	withRef    bool
	eol        string
	seg        *segment
}

/** Section is a second level heading and the items that follow it. The first
 * Section of every Doc is the preamble: no heading, always local.
 *
 * Fields:
 *   Heading (string)  — the heading text, without "## " and closing hashes.
 *   Source  (Source)  — what the heading names.
 *   Items   ([]*Item) — the top level items under the heading, in order.
 */
type Section struct {
	Heading string
	Line    int // the heading's line in the file; 0 for the preamble
	Source  Source
	Items   []*Item

	doc *Doc
	seg *segment
}

type segment struct {
	lines []string
	item  *Item
	sec   *Section
}

/** Doc is a parsed TODO.md. Bytes returns exactly the bytes parsed until an
 * item is changed, and then differs only in the changed items.
 */
type Doc struct {
	segs     []*segment
	sections []*Section
	eol      string
}

var (
	itemRe     = regexp.MustCompile(`^( *)- \[([ xX])\](?: (.*))?$`)
	refRe      = regexp.MustCompile(`^issue ([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)?#(\d+|\?)(?: (.*))?$`)
	repoRe     = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	ownerRe    = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	assigneeRe = regexp.MustCompile(`^@(?:me|[A-Za-z0-9][A-Za-z0-9-]*)$`)
	closingRe  = regexp.MustCompile(`\s+#+$`)
)

func splitLines(s string) []string {
	var out []string
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			out = append(out, s)
			break
		}
		out = append(out, s[:i+1])
		s = s[i+1:]
	}
	return out
}

func content(line string) string {
	line = strings.TrimSuffix(line, "\n")
	return strings.TrimSuffix(line, "\r")
}

func terminator(line string) string { return line[len(content(line)):] }

func isBlank(line string) bool { return strings.TrimSpace(content(line)) == "" }

func indentOf(line string) int {
	n := 0
	for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
		n++
	}
	return n
}

func isFence(line string) bool {
	return strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~")
}

func parseHeading(text string, line int) (Source, error) {
	text = strings.TrimSpace(text)
	if loc := closingRe.FindStringIndex(text); loc != nil {
		text = strings.TrimSpace(text[:loc[0]])
	}
	f := strings.Fields(text)
	if len(f) == 0 {
		return Source{}, nil
	}
	switch f[0] {
	case "GitHub":
		if len(f) == 1 {
			return Source{Kind: SourceGitHub}, nil
		}
		if len(f) == 2 && repoRe.MatchString(f[1]) {
			return Source{Kind: SourceGitHub, Repo: f[1]}, nil
		}
		return Source{}, &ParseError{line, fmt.Sprintf("heading %q: want \"GitHub\" or \"GitHub OWNER/REPO\"", text)}
	case "Project":
		if len(f) == 2 || len(f) == 3 {
			owner, num, ok := strings.Cut(f[1], "/")
			if n, err := strconv.Atoi(num); ok && err == nil && n > 0 && ownerRe.MatchString(owner) {
				src := Source{Kind: SourceProject, Owner: owner, Number: n}
				if len(f) == 3 {
					if !assigneeRe.MatchString(f[2]) {
						return Source{}, &ParseError{line, fmt.Sprintf("heading %q: the assignee is @LOGIN or @me", text)}
					}
					src.Assignee = f[2]
				}
				return src, nil
			}
		}
		return Source{}, &ParseError{line, fmt.Sprintf("heading %q: want \"Project OWNER/N\" or \"Project OWNER/N @ASSIGNEE\"", text)}
	}
	return Source{}, nil
}

// itemExtent returns the index of the last line of the item whose head is
// lines[start]: the last non-blank line indented deeper than the head, with
// no break by a line at the head's indent or less.
func itemExtent(lines []string, start, indent int) int {
	last := start
	for j := start + 1; j < len(lines); j++ {
		if isBlank(lines[j]) {
			continue
		}
		if indentOf(lines[j]) <= indent {
			break
		}
		last = j
	}
	return last
}

func newItem(lines []string, withRef bool, eol string) *Item {
	it := &Item{lines: lines, withRef: withRef, eol: eol}
	it.parse()
	return it
}

// parse fills the fields from lines.
func (it *Item) parse() {
	head := content(it.lines[0])
	m := itemRe.FindStringSubmatch(head)
	it.indent = len(m[1])
	it.Checked = m[2] != " "
	rest := m[3]
	it.Ref, it.Title = nil, rest
	if it.withRef {
		if r := refRe.FindStringSubmatch(rest); r != nil {
			ref := Ref{Repo: r[1]}
			if r[2] == "?" {
				ref.New = true
			} else {
				ref.Number, _ = strconv.Atoi(r[2])
			}
			it.Ref, it.Title = &ref, r[3]
		}
	}
	it.childStart = len(it.lines)
	inFence := false
	for k := 1; k < len(it.lines); k++ {
		if it.withRef {
			if isFenceText(content(it.lines[k])) {
				inFence = !inFence
			}
			if inFence {
				continue
			}
		}
		cm := itemRe.FindStringSubmatch(content(it.lines[k]))
		// A synchronized item's body lines are written at ten columns when
		// they look like markup, so only a checkbox line shallower than that
		// is a child; deeper ones are GitHub's text.
		if cm != nil && len(cm[1]) > it.indent && (!it.withRef || len(cm[1]) < it.indent+10) {
			it.childStart = k
			break
		}
	}
	it.Body = nil
	for _, l := range it.lines[1:it.childStart] {
		it.Body = append(it.Body, dedent(content(l), it.indent+6))
	}
	if it.withRef {
		it.Body = unescapeBody(it.Body)
	}
	it.Children = parseChildren(it.lines[it.childStart:], it.eol)
}

func dedent(s string, n int) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	if strings.HasPrefix(s, "\t") {
		return s[1:]
	}
	i := 0
	for i < n && i < len(s) && s[i] == ' ' {
		i++
	}
	return s[i:]
}

func parseChildren(lines []string, eol string) []*Item {
	var out []*Item
	base := -1
	for i := 0; i < len(lines); {
		m := itemRe.FindStringSubmatch(content(lines[i]))
		if m == nil || (base >= 0 && len(m[1]) != base) {
			i++
			continue
		}
		if base < 0 {
			base = len(m[1])
		}
		end := itemExtent(lines, i, base)
		out = append(out, newItem(append([]string(nil), lines[i:end+1]...), false, eol))
		i = end + 1
	}
	return out
}

/** Parse reads a TODO.md. The first Section is always the preamble.
 *
 * Parameters:
 *   src ([]byte) — the file's bytes; may be empty.
 *
 * Returns:
 *   *Doc  — the parsed document.
 *   error — a *ParseError for a `## GitHub` or `## Project` heading that does not parse.
 *
 * Example:
 *   d, err := todo.Parse(data)
 *   for _, s := range d.Sections() { fmt.Println(s.Heading, len(s.Items)) }
 */
func Parse(src []byte) (*Doc, error) {
	lines := splitLines(string(src))
	d := &Doc{eol: "\n"}
	for _, l := range lines {
		if t := terminator(l); t != "" {
			d.eol = t
			break
		}
	}
	cur := &Section{doc: d}
	d.sections = append(d.sections, cur)
	var raw []string
	flush := func() {
		if len(raw) > 0 {
			d.segs = append(d.segs, &segment{lines: raw})
			raw = nil
		}
	}
	inFence := false
	for i := 0; i < len(lines); {
		l := lines[i]
		c := content(l)
		if isFence(c) {
			inFence = !inFence
			raw = append(raw, l)
			i++
			continue
		}
		if inFence {
			raw = append(raw, l)
			i++
			continue
		}
		if c == "##" || strings.HasPrefix(c, "## ") || strings.HasPrefix(c, "##\t") {
			text := strings.TrimSpace(c[2:])
			src, err := parseHeading(text, i+1)
			if err != nil {
				return nil, err
			}
			flush()
			if loc := closingRe.FindStringIndex(text); loc != nil {
				text = strings.TrimSpace(text[:loc[0]])
			}
			cur = &Section{Heading: text, Line: i + 1, Source: src, doc: d}
			cur.seg = &segment{lines: []string{l}, sec: cur}
			d.segs = append(d.segs, cur.seg)
			d.sections = append(d.sections, cur)
			i++
			continue
		}
		if m := itemRe.FindStringSubmatch(c); m != nil && m[1] == "" {
			end := itemExtent(lines, i, 0)
			flush()
			it := newItem(append([]string(nil), lines[i:end+1]...), cur.Source.Kind != SourceLocal, d.eol)
			it.Line = i + 1
			it.seg = &segment{lines: it.lines, item: it}
			d.segs = append(d.segs, it.seg)
			cur.Items = append(cur.Items, it)
			i = end + 1
			continue
		}
		raw = append(raw, l)
		i++
	}
	flush()
	return d, nil
}

/** Bytes renders the document.
 *
 * Returns:
 *   []byte — the bytes of the file; identical to what was parsed when nothing changed.
 *
 * Example:
 *   os.WriteFile("TODO.md", d.Bytes(), 0o644)
 */
func (d *Doc) Bytes() []byte {
	var b strings.Builder
	for _, s := range d.segs {
		for _, l := range s.lines {
			b.WriteString(l)
		}
	}
	return []byte(b.String())
}

/** Sections returns the preamble and then each second level heading's section, in file order.
 *
 * Returns:
 *   []*Section — never empty.
 *
 * Example:
 *   gh := d.Sections()[1]
 */
func (d *Doc) Sections() []*Section { return d.sections }

/** AddSection appends a second level heading at the end of the file, set off
 * by a blank line, and returns its empty Section.
 *
 * Parameters:
 *   heading (string) — the heading text without "## ", such as "GitHub".
 *
 * Returns:
 *   *Section — the new last Section; nil if the heading does not parse.
 *
 * Example:
 *   s := d.AddSection("GitHub")
 *   s.Append(todo.Ref{Number: 1}, "First", nil)
 */
func (d *Doc) AddSection(heading string) *Section {
	src, err := parseHeading(heading, 0)
	if err != nil {
		return nil
	}
	if n := len(d.segs); n > 0 {
		last := d.segs[n-1]
		terminate(last, d.eol)
		if !isBlank(last.lines[len(last.lines)-1]) {
			d.segs = append(d.segs, &segment{lines: []string{d.eol}})
		}
	}
	sec := &Section{Heading: heading, Source: src, doc: d}
	sec.seg = &segment{lines: []string{"## " + heading + d.eol}, sec: sec}
	d.segs = append(d.segs, sec.seg)
	d.sections = append(d.sections, sec)
	return sec
}

func (d *Doc) indexOf(s *segment) int {
	for i, x := range d.segs {
		if x == s {
			return i
		}
	}
	return -1
}

// bodyLines renders body lines at the continuation indent, with the escape
// for lines that look like markup (escapeBody) applied for synchronized items.
func (it *Item) bodyLines(body []string) []string {
	if it.withRef {
		body = escapeBody(body)
	}
	var out []string
	for _, b := range body {
		if strings.TrimSpace(b) == "" {
			out = append(out, it.eol)
		} else {
			out = append(out, strings.Repeat(" ", it.indent+6)+b+it.eol)
		}
	}
	return out
}

func (it *Item) headLine() string {
	var b strings.Builder
	b.WriteString(strings.Repeat(" ", it.indent))
	b.WriteString("- [")
	if it.Checked {
		b.WriteString("x")
	} else {
		b.WriteString(" ")
	}
	b.WriteString("]")
	text := it.Title
	if it.Ref != nil {
		text = "issue " + it.Ref.String()
		if it.Title != "" {
			text += " " + it.Title
		}
	}
	if text != "" {
		b.WriteString(" " + text)
	}
	return b.String() + it.eol
}

/** SetChecked checks or unchecks the item, changing only `[ ]` or `[x]`.
 *
 * Parameters:
 *   checked (bool) — true for `- [x]`.
 *
 * Example:
 *   item.SetChecked(true)
 */
func (it *Item) SetChecked(checked bool) {
	c := " "
	if checked {
		c = "x"
	}
	l := it.lines[0]
	p := it.indent + 3
	it.lines[0] = l[:p] + c + l[p+1:]
	it.Checked = checked
}

/** SetRef replaces the item's issue reference, such as `#?` with the number
 * GitHub assigned. Only the first line changes.
 *
 * Parameters:
 *   ref (Ref) — the new reference.
 *
 * Example:
 *   item.SetRef(todo.Ref{Number: 42})
 */
func (it *Item) SetRef(ref Ref) {
	it.Ref = &ref
	it.lines[0] = it.headLine()
}

/** SetTitleBody replaces the item's title and body. The checkbox, the
 * reference and any child items are kept.
 *
 * Parameters:
 *   title (string)   — the new title.
 *   body  ([]string) — the new body lines; nil for none.
 *
 * Example:
 *   item.SetTitleBody("Prototype the cli", []string{"Both a DSL and a TUI."})
 */
func (it *Item) SetTitleBody(title string, body []string) {
	it.Title = FormatTitle(title)
	lines := []string{it.headLine()}
	lines = append(lines, it.bodyLines(body)...)
	lines = append(lines, it.lines[it.childStart:]...)
	it.lines = lines
	it.childStart = 1 + len(body)
	it.seg.lines = it.lines
	it.Body = append([]string(nil), body...)
}

/** Append adds an unchecked synchronized item after the last item of the
 * section (or just under the heading when it has none).
 *
 * Parameters:
 *   ref   (Ref)      — the issue the item stands for.
 *   title (string)   — the issue title.
 *   body  ([]string) — the issue body lines.
 *
 * Returns:
 *   *Item — the new item, also appended to s.Items.
 *
 * Example:
 *   s.Append(todo.Ref{Number: 2}, "Second", nil)
 */
func (s *Section) Append(ref Ref, title string, body []string) *Item {
	d := s.doc
	eol := d.eol
	it := &Item{Checked: false, Ref: &ref, indent: 0, eol: eol, withRef: true}
	it.Title = FormatTitle(title)
	lines := append([]string{it.headLine()}, it.bodyLines(body)...)
	item := newItem(lines, true, eol)
	seg := &segment{lines: item.lines, item: item}
	item.seg = seg

	// Where it goes: after the last item, or under the heading.
	var at int
	var pre, post []*segment
	if n := len(s.Items); n > 0 {
		at = d.indexOf(s.Items[n-1].seg) + 1
		terminate(d.segs[at-1], eol)
	} else {
		at = 0
		if s.seg != nil {
			at = d.indexOf(s.seg) + 1
			terminate(s.seg, eol)
		}
		// A blank line between the heading and the item.
		if at < len(d.segs) && d.segs[at].item == nil && d.segs[at].sec == nil && isBlank(d.segs[at].lines[0]) {
			first := d.segs[at]
			if len(first.lines) > 1 {
				rest := &segment{lines: first.lines[1:]}
				first.lines = first.lines[:1]
				d.segs = append(d.segs[:at+1], append([]*segment{rest}, d.segs[at+1:]...)...)
			}
			at++
		} else if s.seg != nil {
			pre = append(pre, &segment{lines: []string{eol}})
		}
	}
	// A blank line after the item when text follows it directly, so the text
	// is not a lazy continuation of the item.
	if at < len(d.segs) {
		next := d.segs[at]
		if next.item != nil || next.sec != nil || !isBlank(next.lines[0]) {
			if len(s.Items) == 0 || next.sec == nil {
				post = append(post, &segment{lines: []string{eol}})
			}
		}
	}
	ins := append(append(pre, seg), post...)
	d.segs = append(d.segs[:at], append(ins, d.segs[at:]...)...)
	s.Items = append(s.Items, item)
	return item
}

// terminate makes sure the segment's last line ends with eol.
func terminate(s *segment, eol string) {
	if n := len(s.lines); n > 0 && terminator(s.lines[n-1]) == "" {
		s.lines[n-1] += eol
	}
}
