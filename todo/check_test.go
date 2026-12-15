package todo

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTodo(t *testing.T, src string) string {
	t.Helper()
	dir := t.TempDir()
	if src != "" {
		if err := os.WriteFile(filepath.Join(dir, FileName), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func originIs(repo string) func(string) (string, string, error) {
	return func(string) (string, string, error) { return "github.com", repo, nil }
}

func TestCheckCountsLinkedNewAndLocalPerHeading(t *testing.T) {
	dir := writeTodo(t, `# TODO

- [ ] before any heading

## GitHub a/b

- [ ] issue #1 One
- [x] issue #2 Two
- [ ] issue #? Three
- [ ] a plain note

## Project org/6 @me

- [ ] issue o/r#4 Four

## Notes

- [ ] local
`)
	r, err := Check(dir, originIs("x/y"))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Sections) != 2 {
		t.Fatalf("sections = %+v", r.Sections)
	}
	a, b := r.Sections[0], r.Sections[1]
	if a.Line != 5 || a.Heading != "GitHub a/b" || a.Repo != "a/b" || a.Linked != 2 || a.New != 1 || a.Local != 1 {
		t.Errorf("first = %+v", a)
	}
	if b.Heading != "Project org/6 @me" || b.Linked != 1 || b.New != 0 || b.Local != 0 {
		t.Errorf("second = %+v", b)
	}
	if r.Linked != 3 || r.New != 1 || r.Local != 1 {
		t.Errorf("totals = %d linked, %d new, %d local", r.Linked, r.New, r.Local)
	}
}

func TestCheckPlainGitHubHeadingShowsTheOrigin(t *testing.T) {
	r, err := Check(writeTodo(t, "## GitHub\n\n- [ ] issue #1 One\n"), originIs("rsdoiel/todo"))
	if err != nil || r.Sections[0].Repo != "rsdoiel/todo" {
		t.Fatalf("report %+v, err %v", r, err)
	}
}

func TestCheckAFileWithoutLinkageIsFine(t *testing.T) {
	r, err := Check(writeTodo(t, "# TODO\n\n- [ ] a note\n\n## Later\n\n- [ ] another\n"), originIs("x/y"))
	if err != nil || len(r.Sections) != 0 || r.Linked+r.New != 0 {
		t.Fatalf("report %+v, err %v", r, err)
	}
	if !strings.Contains(r.String(), "linkage: none, sync would send nothing") {
		t.Errorf("text = %q", r.String())
	}
}

func TestCheckStringFormat(t *testing.T) {
	r, _ := Check(writeTodo(t, "## GitHub\n\n- [ ] issue #1 One\n- [ ] issue #? Two\n- [ ] note\n"), originIs("a/b"))
	want := "line 1  ## GitHub (a/b)  1 linked, 1 new, 1 local\n" +
		"linkage: 1 linked, 1 new; 1 local items under those headings\n"
	if r.String() != want {
		t.Errorf("text = %q, want %q", r.String(), want)
	}
}

func TestCheckNotes(t *testing.T) {
	r, err := Check(writeTodo(t, "## github\n\n- [ ] issue #1 x\n\n## GitHub a/b\n\n## Project o/2\n"), originIs("x/y"))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Notes) != 3 {
		t.Fatalf("notes = %q", r.Notes)
	}
	for i, want := range []string{"line 1", "line 5", "line 7"} {
		if !strings.HasPrefix(r.Notes[i], want) {
			t.Errorf("note %d = %q, want prefix %q", i, r.Notes[i], want)
		}
	}
	if !strings.Contains(r.Notes[0], "not read as a GitHub or Project heading") {
		t.Errorf("note 0 = %q", r.Notes[0])
	}
	if !strings.Contains(r.Notes[1], "no items") {
		t.Errorf("note 1 = %q", r.Notes[1])
	}
}

func TestCheckErrors(t *testing.T) {
	tests := []struct {
		name, src string
		want      error
		parse     bool
	}{
		{"missing file", "", ErrMissing, false},
		{"bad heading", "## GitHub nonsense words\n", nil, true},
		{"bare issue under Project", "## Project o/6\n- [ ] issue #4 x\n", nil, true},
		{"issue #? with no title", "## GitHub a/b\n- [ ] issue #?\n", nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Check(writeTodo(t, tt.src), originIs("x/y"))
			var pe *ParseError
			switch {
			case err == nil:
				t.Fatal("no error")
			case tt.parse && !errors.As(err, &pe):
				t.Errorf("err = %v, want a ParseError", err)
			case tt.want != nil && !errors.Is(err, tt.want):
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestCheckNeverWritesTheFile(t *testing.T) {
	const src = "## GitHub a/b\n- [ ] issue #? New\n"
	dir := writeTodo(t, src)
	if _, err := Check(dir, originIs("x/y")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, FileName)); string(b) != src {
		t.Errorf("file changed: %q", b)
	}
}
