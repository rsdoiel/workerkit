package workerkit

import (
	"strings"
	"testing"
)

func TestStateRecap(t *testing.T) {
	cases := []struct {
		name, text, want string
		ok               bool
	}{
		{"section ends at the next heading", "---\n---\n\n## State Recap\n\nA.\n\n## Session Log\n\nB.\n", "## State Recap\n\nA.", true},
		{"to the end", "## State Recap\n\nA.\n\n", "## State Recap\n\nA.", true},
		{"a heading in a fence does not end it", "## State Recap\n\n```\n## not a heading\n```\n\nA.\n## Next\n", "## State Recap\n\n```\n## not a heading\n```\n\nA.", true},
		{"a title heading ends it too", "## State Recap\n\nA.\n# Title\n", "## State Recap\n\nA.", true},
		{"other sections before it are skipped", "## Notes\n\nN.\n\n## State Recap\n\nA.\n", "## State Recap\n\nA.", true},
		{"CRLF", "## State Recap\r\n\r\nA.\r\n## Next\r\n", "## State Recap\n\nA.", true},
		{"none", "## Notes\n\nN.\n", "", false},
		{"a longer heading is not it", "## State Recap and more\n\nA.\n", "", false},
	}
	for _, c := range cases {
		got, ok := StateRecap(c.text)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: got %q, %v; want %q, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestRecapWritten(t *testing.T) {
	if recapWritten(emptyRecap) {
		t.Error("headings alone are not a written recap")
	}
	if !recapWritten(emptyRecap + "\n\nDone.") {
		t.Error("text under a heading is a written recap")
	}
	if recapWritten("") {
		t.Error("nothing is not written")
	}
}

func TestHandoffDocument(t *testing.T) {
	t.Setenv("USER", "rsdoiel")
	got := handoffDocument("next-step", "2026-12-15", Scope{Project: "alpha"}, nil)
	want := "---\ntitle: \"next step\"\ndate: \"2026-12-15\"\nauthor: rsdoiel\nmodel: \"\"\nscope: project\nproject: alpha\nprevious: \"\"\n---\n\n" +
		emptyRecap + "\n\n" + sessionLog + "\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	// The workspace tier, an author that needs quoting, and a recap carried on.
	t.Setenv("USER", "a:b")
	prev := &Previous{Path: "agents/hand-off/old.md", Recap: "## State Recap\n\nCarried."}
	got = handoffDocument("x", "2026-12-15", Scope{}, prev)
	want = "---\ntitle: \"x\"\ndate: \"2026-12-15\"\nauthor: \"a:b\"\nmodel: \"\"\nscope: workspace\nprojects: []\nprevious: agents/hand-off/old.md\n---\n\n## State Recap\n\nCarried.\n\n" + sessionLog + "\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	// A previous recap with nothing written is not carried.
	prev.Recap = emptyRecap
	if got := handoffDocument("x", "2026-12-15", Scope{}, prev); !strings.Contains(got, emptyRecap+"\n\n"+sessionLog) {
		t.Errorf("empty recap carried: %s", got)
	}
}
