package todo

import (
	"errors"
	"os"
	"strings"
	"testing"
)

const sample = "# Action Items\n\n- [x] Draft a README.md.\n- [ ] Revise it.\n\n## GitHub\n\n- [ ] issue #1 Prototype the todo cli\n      The prototype should have both.\n"

func mustParse(t *testing.T, src string) *Doc {
	t.Helper()
	d, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return d
}

func TestRoundTripIsByteIdentical(t *testing.T) {
	real, err := os.ReadFile("../TODO.md")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"repository TODO.md":    string(real),
		"empty":                 "",
		"no headings":           "- [ ] a\n- [x] b\n",
		"only prose":            "hello\n\nworld\n",
		"several GitHub":        "## GitHub a/b\n\n- [ ] issue #1 x\n\n## GitHub c/d\n\n- [ ] issue #1 y\n",
		"blank lines galore":    "\n\n## GitHub\n\n\n- [ ] issue #1 x\n\n\n\n- [ ] issue #2 y\n\n\n",
		"children":              "## GitHub\n- [ ] issue #1 p\n      body\n      - [ ] child\n            more\n      - [x] child 2\n- [ ] issue #2 q\n",
		"CRLF":                  "## GitHub\r\n\r\n- [ ] issue #1 x\r\n      body\r\n",
		"no trailing newline":   "## GitHub\n- [ ] issue #1 x\n      body",
		"fence at column 0":     "```\n## GitHub\n- [ ] not an item\n```\n",
		"mixed line endings":    "- [ ] a\r\n- [ ] b\n",
		"tab continuation":      "- [ ] a\n\tbody\n",
		"body with blank lines": "## GitHub\n- [ ] issue #1 x\n      one\n\n      two\n\n- [ ] issue #2 y\n",
		"heading levels":        "# One\n## GitHub\n### Sub\n- [ ] issue #1 x\n#### deeper\n",
		"closing hashes":        "## GitHub ##\n",
		"item with no title":    "- [ ]\n- [ ] \n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			d := mustParse(t, src)
			if got := string(d.Bytes()); got != src {
				t.Errorf("round trip changed the file\n got %q\nwant %q", got, src)
			}
		})
	}
}

func TestStructureOfSample(t *testing.T) {
	d := mustParse(t, sample)
	secs := d.Sections()
	if len(secs) != 2 {
		t.Fatalf("sections = %d, want 2 (preamble, GitHub)", len(secs))
	}
	pre, gh := secs[0], secs[1]
	if pre.Heading != "" || pre.Source.Kind != SourceLocal {
		t.Errorf("preamble = %+v", pre)
	}
	if len(pre.Items) != 2 || !pre.Items[0].Checked || pre.Items[1].Checked {
		t.Fatalf("preamble items = %+v", pre.Items)
	}
	if pre.Items[0].Title != "Draft a README.md." || pre.Items[0].Ref != nil {
		t.Errorf("local item = %+v", pre.Items[0])
	}
	if gh.Heading != "GitHub" || gh.Source.Kind != SourceGitHub || gh.Source.Repo != "" {
		t.Errorf("heading = %+v", gh)
	}
	it := gh.Items[0]
	if it.Ref == nil || it.Ref.Number != 1 || it.Ref.Repo != "" || it.Ref.New {
		t.Errorf("ref = %+v", it.Ref)
	}
	if it.Title != "Prototype the todo cli" {
		t.Errorf("title = %q", it.Title)
	}
	if len(it.Body) != 1 || it.Body[0] != "The prototype should have both." {
		t.Errorf("body = %q", it.Body)
	}
}

func TestHeadingSources(t *testing.T) {
	tests := []struct {
		line string
		want Source
	}{
		{"## GitHub", Source{Kind: SourceGitHub}},
		{"## GitHub rsdoiel/todo", Source{Kind: SourceGitHub, Repo: "rsdoiel/todo"}},
		{"##   GitHub   rsdoiel/todo  ", Source{Kind: SourceGitHub, Repo: "rsdoiel/todo"}},
		{"## GitHub a-b/c_d.e", Source{Kind: SourceGitHub, Repo: "a-b/c_d.e"}},
		{"## Project caltechlibrary/6", Source{Kind: SourceProject, Owner: "caltechlibrary", Number: 6}},
		{"## Project caltechlibrary/6 @rsdoiel", Source{Kind: SourceProject, Owner: "caltechlibrary", Number: 6, Assignee: "@rsdoiel"}},
		{"## Project rsdoiel/1 @me", Source{Kind: SourceProject, Owner: "rsdoiel", Number: 1, Assignee: "@me"}},
		{"##   Project   a-b.c_d/12   @x-y  ", Source{Kind: SourceProject, Owner: "a-b.c_d", Number: 12, Assignee: "@x-y"}},
		{"## Notes", Source{Kind: SourceLocal}},
		{"## Github", Source{Kind: SourceLocal}},
		{"##", Source{Kind: SourceLocal}},
		{"## GitHubby", Source{Kind: SourceLocal}},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			d := mustParse(t, tt.line+"\n- [ ] x\n")
			secs := d.Sections()
			got := secs[len(secs)-1].Source
			if got != tt.want {
				t.Errorf("source = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestMalformedHeadingsAreDataErrorsWithLineNumber(t *testing.T) {
	tests := []struct {
		src  string
		line int
	}{
		{"## GitHub foo\n", 1},
		{"## GitHub a/b/c\n", 1},
		{"## GitHub a/\n", 1},
		{"## GitHub a/b extra\n", 1},
		{"## Project\n", 1},
		{"## Project owner\n", 1},
		{"## Project owner/\n", 1},
		{"## Project owner/x\n", 1},
		{"## Project owner/0\n", 1},
		{"## Project owner/-3\n", 1},
		{"## Project /6\n", 1},
		{"## Project a/b/6\n", 1},
		{"## Project owner/6 extra\n", 1},
		{"## Project owner/6 @\n", 1},
		{"## Project owner/6 @a @b\n", 1},
		{"## Project owner/6 @bad_name\n", 1},
		{"## Project owner #6\n", 1},
		{"## Project owner #6 @me\n", 1},
		{"- [ ] a\n\n## Project o/x\n", 3},
	}
	for _, tt := range tests {
		t.Run(strings.TrimSpace(tt.src), func(t *testing.T) {
			_, err := Parse([]byte(tt.src))
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("err = %v, want *ParseError", err)
			}
			if pe.Line != tt.line {
				t.Errorf("line = %d, want %d", pe.Line, tt.line)
			}
			if !strings.Contains(pe.Error(), "line ") {
				t.Errorf("message %q lacks the line number", pe.Error())
			}
		})
	}
}

func TestIssueReferences(t *testing.T) {
	src := "## GitHub a/b\n" +
		"- [ ] issue #7 bare\n" +
		"- [ ] issue c/d#8 named\n" +
		"- [ ] issue #? new\n" +
		"- [ ] issue #12\n" +
		"- [ ] issue #12abc not a ref\n" +
		"- [ ] plain note\n" +
		"- [ ] issues are fun\n"
	items := mustParse(t, src).Sections()[1].Items
	if len(items) != 7 {
		t.Fatalf("items = %d, want 7", len(items))
	}
	type want struct {
		ref   *Ref
		title string
	}
	wants := []want{
		{&Ref{Number: 7}, "bare"},
		{&Ref{Repo: "c/d", Number: 8}, "named"},
		{&Ref{New: true}, "new"},
		{&Ref{Number: 12}, ""},
		{nil, "issue #12abc not a ref"},
		{nil, "plain note"},
		{nil, "issues are fun"},
	}
	for i, w := range wants {
		got := items[i]
		if (got.Ref == nil) != (w.ref == nil) || (w.ref != nil && *got.Ref != *w.ref) {
			t.Errorf("item %d ref = %+v, want %+v", i, got.Ref, w.ref)
		}
		if got.Title != w.title {
			t.Errorf("item %d title = %q, want %q", i, got.Title, w.title)
		}
	}
}

func TestIssueTextUnderLocalHeadingIsNotARef(t *testing.T) {
	d := mustParse(t, "## Notes\n- [ ] issue #3 just words\n")
	it := d.Sections()[1].Items[0]
	if it.Ref != nil || it.Title != "issue #3 just words" {
		t.Errorf("item = %+v", it)
	}
}

func TestItemsEndAtSiblingHeadingOrEOF(t *testing.T) {
	src := "## GitHub\n- [ ] issue #1 a\n      body a\n- [ ] issue #2 b\n\nprose\n\n## Other\n- [ ] c\n"
	d := mustParse(t, src)
	secs := d.Sections()
	if len(secs[1].Items) != 2 {
		t.Fatalf("GitHub items = %d", len(secs[1].Items))
	}
	if got := secs[1].Items[1].Body; len(got) != 0 {
		t.Errorf("prose swallowed into item: %q", got)
	}
	if len(secs[2].Items) != 1 {
		t.Errorf("Other items = %d", len(secs[2].Items))
	}
}

func TestBodyAndChildren(t *testing.T) {
	src := "## GitHub\n- [ ] issue #1 p\n      one\n\n      two\n      - [ ] child\n            deep\n      - [x] child 2\n- [ ] issue #2 q\n"
	secs := mustParse(t, src).Sections()
	p := secs[1].Items[0]
	if got := strings.Join(p.Body, "|"); got != "one||two" {
		t.Errorf("body = %q", got)
	}
	if len(p.Children) != 2 {
		t.Fatalf("children = %d, want 2", len(p.Children))
	}
	if p.Children[0].Title != "child" || p.Children[0].Checked || !p.Children[1].Checked {
		t.Errorf("children = %+v %+v", p.Children[0], p.Children[1])
	}
	if len(secs[1].Items) != 2 {
		t.Errorf("top-level items = %d, want 2", len(secs[1].Items))
	}
}

func TestSetCheckedTouchesOnlyTheCheckbox(t *testing.T) {
	src := "## GitHub\r\n- [ ] issue #1 a\r\n      body\r\n- [ ] issue #2 b\r\n"
	d := mustParse(t, src)
	d.Sections()[1].Items[0].SetChecked(true)
	want := "## GitHub\r\n- [x] issue #1 a\r\n      body\r\n- [ ] issue #2 b\r\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	d.Sections()[1].Items[0].SetChecked(false)
	if got := string(d.Bytes()); got != src {
		t.Errorf("uncheck did not restore: %q", got)
	}
}

func TestSetRefReplacesQuestionMark(t *testing.T) {
	d := mustParse(t, "## GitHub a/b\n- [ ] issue #? New thing\n      details\n")
	it := d.Sections()[1].Items[0]
	it.SetRef(Ref{Number: 42})
	want := "## GitHub a/b\n- [ ] issue #42 New thing\n      details\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if it.Ref == nil || it.Ref.Number != 42 || it.Ref.New {
		t.Errorf("ref = %+v", it.Ref)
	}
}

func TestSetTitleBodyReplacesOnlyThatItemAndKeepsChildren(t *testing.T) {
	src := "## GitHub a/b\n\n- [ ] issue #1 old\n      old body\n      more\n      - [ ] keep me\n- [ ] issue #2 other\n      other body\n"
	d := mustParse(t, src)
	it := d.Sections()[1].Items[0]
	it.SetTitleBody("new title", []string{"new body"})
	want := "## GitHub a/b\n\n- [ ] issue #1 new title\n      new body\n      - [ ] keep me\n- [ ] issue #2 other\n      other body\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if it.Title != "new title" || strings.Join(it.Body, "|") != "new body" {
		t.Errorf("fields = %q %q", it.Title, it.Body)
	}
	if len(it.Children) != 1 {
		t.Errorf("children = %d", len(it.Children))
	}
}

func TestSetTitleBodyKeepsCheckboxAndRefAndLineEndings(t *testing.T) {
	d := mustParse(t, "## GitHub a/b\r\n- [x] issue c/d#9 old\r\n      b\r\n")
	d.Sections()[1].Items[0].SetTitleBody("t", nil)
	want := "## GitHub a/b\r\n- [x] issue c/d#9 t\r\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestAppendAddsAfterLastItemOfSection(t *testing.T) {
	src := "## GitHub a/b\n\n- [ ] issue #1 a\n      body\n\nprose\n\n## Other\n- [ ] c\n"
	d := mustParse(t, src)
	d.Sections()[1].Append(Ref{Number: 2}, "b", []string{"line"})
	want := "## GitHub a/b\n\n- [ ] issue #1 a\n      body\n- [ ] issue #2 b\n      line\n\nprose\n\n## Other\n- [ ] c\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if n := len(d.Sections()[1].Items); n != 2 {
		t.Errorf("items = %d, want 2", n)
	}
}

func TestAppendToEmptySectionAndToFileWithoutFinalNewline(t *testing.T) {
	d := mustParse(t, "## GitHub a/b")
	d.Sections()[1].Append(Ref{Number: 1}, "x", nil)
	want := "## GitHub a/b\n\n- [ ] issue #1 x\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}

	d = mustParse(t, "## GitHub a/b\n- [ ] issue #1 x")
	d.Sections()[1].Append(Ref{Number: 2}, "y", nil)
	want = "## GitHub a/b\n- [ ] issue #1 x\n- [ ] issue #2 y\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestAppendUsesFileLineEnding(t *testing.T) {
	d := mustParse(t, "## GitHub a/b\r\n- [ ] issue #1 x\r\n")
	d.Sections()[1].Append(Ref{Number: 2}, "y", []string{"b"})
	want := "## GitHub a/b\r\n- [ ] issue #1 x\r\n- [ ] issue #2 y\r\n      b\r\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestReparseAfterEditIsStable(t *testing.T) {
	d := mustParse(t, sample)
	d.Sections()[1].Append(Ref{Number: 2}, "second", []string{"b1", "b2"})
	d.Sections()[1].Items[0].SetChecked(true)
	again := mustParse(t, string(d.Bytes()))
	if string(again.Bytes()) != string(d.Bytes()) {
		t.Fatal("re-parse changed the bytes")
	}
	items := again.Sections()[1].Items
	if len(items) != 2 || items[1].Title != "second" || strings.Join(items[1].Body, "|") != "b1|b2" || !items[0].Checked {
		t.Errorf("items after re-parse = %+v", items)
	}
}

func TestAppendBeforeProseKeepsProseOutOfTheItem(t *testing.T) {
	d := mustParse(t, "## GitHub a/b\nprose right under the heading\n")
	d.Sections()[1].Append(Ref{Number: 1}, "x", nil)
	want := "## GitHub a/b\n\n- [ ] issue #1 x\n\nprose right under the heading\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	again := mustParse(t, string(d.Bytes()))
	if it := again.Sections()[1].Items[0]; len(it.Body) != 0 {
		t.Errorf("prose became body: %q", it.Body)
	}
}

func TestEditThenAppendKeepsBothEdits(t *testing.T) {
	d := mustParse(t, "## GitHub a/b\n- [ ] issue #1 old\n      b\n")
	s := d.Sections()[1]
	s.Items[0].SetTitleBody("new", []string{"c", "d"})
	s.Items[0].SetChecked(true)
	s.Append(Ref{Number: 2}, "two", nil)
	want := "## GitHub a/b\n- [x] issue #1 new\n      c\n      d\n- [ ] issue #2 two\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestSetTitleBodyBlankBodyLinesCarryNoTrailingSpace(t *testing.T) {
	d := mustParse(t, "## GitHub a/b\n- [ ] issue #1 t\n")
	d.Sections()[1].Items[0].SetTitleBody("t", []string{"one", "", "two"})
	want := "## GitHub a/b\n- [ ] issue #1 t\n      one\n\n      two\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestAddSectionAppendsAGitHubHeadingAtTheEnd(t *testing.T) {
	tests := []struct {
		name, src, want string
	}{
		{"empty", "", "## GitHub\n"},
		{"ends with a newline", "# Notes\n\n- [ ] a\n", "# Notes\n\n- [ ] a\n\n## GitHub\n"},
		{"no final newline", "# Notes\n- [ ] a", "# Notes\n- [ ] a\n\n## GitHub\n"},
		{"already ends with a blank line", "- [ ] a\n\n", "- [ ] a\n\n## GitHub\n"},
		{"several blank lines", "- [ ] a\n\n\n\n", "- [ ] a\n\n\n\n## GitHub\n"},
		{"CRLF", "- [ ] a\r\n", "- [ ] a\r\n\r\n## GitHub\r\n"},
		{"after a heading with no items", "## Notes\n", "## Notes\n\n## GitHub\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := mustParse(t, tt.src)
			s := d.AddSection("GitHub")
			if got := string(d.Bytes()); got != tt.want {
				t.Errorf("got %q\nwant %q", got, tt.want)
			}
			if s.Heading != "GitHub" || s.Source.Kind != SourceGitHub || s.Source.Repo != "" {
				t.Errorf("section = %+v", s)
			}
			secs := d.Sections()
			if secs[len(secs)-1] != s {
				t.Errorf("the new section is not the last of Sections()")
			}
			again := mustParse(t, string(d.Bytes()))
			if a := again.Sections(); a[len(a)-1].Source.Kind != SourceGitHub {
				t.Errorf("re-parse does not see a GitHub heading")
			}
		})
	}
}

func TestAddSectionThenAppendMakesAnOrdinarySection(t *testing.T) {
	d := mustParse(t, "# Notes\n\n- [ ] a local note\n")
	s := d.AddSection("GitHub")
	s.Append(Ref{Number: 1}, "One", []string{"body"})
	s.Append(Ref{Number: 2}, "Two", nil)
	want := "# Notes\n\n- [ ] a local note\n\n## GitHub\n\n- [ ] issue #1 One\n      body\n- [ ] issue #2 Two\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	again := mustParse(t, string(d.Bytes())).Sections()
	if len(again) != 2 || len(again[1].Items) != 2 {
		t.Fatalf("re-parse: %d sections, want the preamble and GitHub with two items", len(again))
	}
}

func TestItemsUnderAProjectHeading(t *testing.T) {
	src := "## Project org/6\n- [ ] issue o/r#7 named\n- [x] issue o/r#? new one\n- [ ] issue #4 bare\n- [ ] a plain note\n"
	items := mustParse(t, src).Sections()[1].Items
	if len(items) != 4 {
		t.Fatalf("items = %d", len(items))
	}
	if r := items[0].Ref; r == nil || *r != (Ref{Repo: "o/r", Number: 7}) || items[0].Title != "named" {
		t.Errorf("named = %+v %q", r, items[0].Title)
	}
	if r := items[1].Ref; r == nil || *r != (Ref{Repo: "o/r", New: true}) {
		t.Errorf("new = %+v", r)
	}
	// A bare reference parses; sync, which knows it is under a Project
	// heading, is what refuses it.
	if r := items[2].Ref; r == nil || *r != (Ref{Number: 4}) {
		t.Errorf("bare = %+v", r)
	}
	if items[3].Ref != nil {
		t.Errorf("plain note has a ref: %+v", items[3].Ref)
	}
}
