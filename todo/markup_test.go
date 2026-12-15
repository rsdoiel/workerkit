package todo

import (
	"reflect"
	"strings"
	"testing"
)

func TestFormatTitle(t *testing.T) {
	tests := []struct{ in, want string }{
		{"plain", "plain"},
		{"  spaced  ", "spaced"},
		{"# Heading", "Heading"},
		{"### Deep heading", "Deep heading"},
		{"> quote", "quote"},
		{">quote", "quote"},
		{"- item", "item"},
		{"+ item", "item"},
		{"* item", "item"},
		{"1. one", "one"},
		{"12. twelve", "twelve"},
		{"[ ] todo", "todo"},
		{"[x] done", "done"},
		{"[X] done", "done"},
		{"- [ ] task", "task"},
		{"> - # nested", "nested"},
		{"#", ""},
		{"-", ""},
		{"", ""},
		// Not block markup, so left alone.
		{"-foo", "-foo"},
		{"#42 fix", "#42 fix"},
		{"*em* text", "*em* text"},
		{"1.5 release", "1.5 release"},
		{"v1. next", "v1. next"},
		{"[link](x) text", "[link](x) text"},
		// One line always.
		{"line1\nline2", "line1 line2"},
		{"line1\r\nline2", "line1 line2"},
		{"line1\n\n\nline2\n", "line1 line2"},
		{"\n# Heading\nmore", "Heading more"},
	}
	for _, tt := range tests {
		if got := FormatTitle(tt.in); got != tt.want {
			t.Errorf("FormatTitle(%q) = %q, want %q", tt.in, got, tt.want)
		}
		if again := FormatTitle(FormatTitle(tt.in)); again != FormatTitle(tt.in) {
			t.Errorf("FormatTitle not idempotent on %q: %q", tt.in, again)
		}
	}
}

func TestFormatBody(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"\n\n", nil},
		{"one", []string{"one"}},
		{"a\r\nb", []string{"a", "b"}},
		{"a\n\nb", []string{"a", "", "b"}},
		{"\n\na\nb\n\n\n", []string{"a", "b"}},
		{"a\n   \nb", []string{"a", "", "b"}},
		{"  indented\nx", []string{"  indented", "x"}},
	}
	for _, tt := range tests {
		if got := FormatBody(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("FormatBody(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestBodyLinesThatLookLikeMarkupAreIndentedFourMore(t *testing.T) {
	d := mustParse(t, "## GitHub a/b\n- [ ] issue #1 t\n")
	body := []string{
		"plain", "# heading", "> quote", "- bullet", "+ plus", "* star",
		"1. numbered", "12. twelve", "  - nested", "-dash", "9.5 not a list", "",
		"```", "# inside a fence", "- also inside", "```", "end",
	}
	d.Sections()[1].Items[0].SetTitleBody("t", body)
	want := "## GitHub a/b\n- [ ] issue #1 t\n" +
		"      plain\n" +
		"          # heading\n" +
		"          > quote\n" +
		"          - bullet\n" +
		"          + plus\n" +
		"          * star\n" +
		"          1. numbered\n" +
		"          12. twelve\n" +
		"            - nested\n" +
		"          -dash\n" +
		"          9.5 not a list\n" +
		"\n" +
		"      ```\n" +
		"      # inside a fence\n" +
		"      - also inside\n" +
		"      ```\n" +
		"      end\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestEscapedBodyReadsBackUnchangedAndNeverBecomesChildren(t *testing.T) {
	body := []string{
		"intro", "- [ ] a task list line", "- [x] done one", "  - [ ] nested task",
		"# heading", "1. numbered", "    - indented code that looks like a list",
		"```", "- [ ] inside fence", "```", "",
	}
	body = FormatBody(strings.Join(body, "\n"))
	d := mustParse(t, "## GitHub a/b\n- [ ] issue #1 t\n")
	d.Sections()[1].Items[0].SetTitleBody("t", body)
	again := mustParse(t, string(d.Bytes()))
	it := again.Sections()[1].Items[0]
	if len(it.Children) != 0 {
		t.Fatalf("body lines became children: %+v", it.Children)
	}
	if !reflect.DeepEqual(it.Body, body) {
		t.Errorf("body read back as\n%q\nwant\n%q", it.Body, body)
	}
	// A second write of the same text changes nothing.
	before := string(again.Bytes())
	it.SetTitleBody("t", body)
	if after := string(again.Bytes()); after != before {
		t.Errorf("rewriting the same body changed the file:\n%s\n--- vs ---\n%s", before, after)
	}
}

func TestSyncedItemKeepsRealChildrenNextToEscapedBody(t *testing.T) {
	src := "## GitHub a/b\n- [ ] issue #1 t\n      old\n      - [ ] my child\n"
	d := mustParse(t, src)
	it := d.Sections()[1].Items[0]
	it.SetTitleBody("t", []string{"- [ ] from github"})
	want := "## GitHub a/b\n- [ ] issue #1 t\n          - [ ] from github\n      - [ ] my child\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	again := mustParse(t, string(d.Bytes())).Sections()[1].Items[0]
	if len(again.Children) != 1 || again.Children[0].Title != "my child" {
		t.Errorf("children = %+v", again.Children)
	}
	if len(again.Body) != 1 || again.Body[0] != "- [ ] from github" {
		t.Errorf("body = %q", again.Body)
	}
}

func TestSetTitleBodyStripsTitleMarkup(t *testing.T) {
	d := mustParse(t, "## GitHub a/b\n- [ ] issue #1 old\n")
	it := d.Sections()[1].Items[0]
	it.SetTitleBody("# Big news\nsecond line", nil)
	if got, want := string(d.Bytes()), "## GitHub a/b\n- [ ] issue #1 Big news second line\n"; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if it.Title != "Big news second line" {
		t.Errorf("Title = %q", it.Title)
	}
}

func TestAppendAppliesTheSameRules(t *testing.T) {
	d := mustParse(t, "## GitHub a/b\n")
	d.Sections()[1].Append(Ref{Number: 3}, "> quoted", []string{"- one", "two"})
	want := "## GitHub a/b\n\n- [ ] issue #3 quoted\n          - one\n      two\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestSameAsComparesAfterFormatting(t *testing.T) {
	d := mustParse(t, "## GitHub a/b\n- [ ] issue #1 old\n")
	it := d.Sections()[1].Items[0]
	title, body := "# Heading\n", "intro\r\n\r\n- [ ] task\r\n\r\n"
	if it.SameAs(title, body) {
		t.Fatal("different content reported as the same")
	}
	it.SetTitleBody(title, FormatBody(body))
	again := mustParse(t, string(d.Bytes())).Sections()[1].Items[0]
	if !again.SameAs(title, body) {
		t.Errorf("unchanged issue reported as changed: title %q body %q", again.Title, again.Body)
	}
	if again.SameAs(title, body+"\nextra") || again.SameAs("Other", body) {
		t.Error("changed issue reported as the same")
	}
}
