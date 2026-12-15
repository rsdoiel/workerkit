package workerkit

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const list = "# Experiments\n\nAn intro with a [link](https://x.org/prose) in prose.\n\n## Tools\n\n" +
	"[alpha](https://github.com/e/alpha)\n: The first.\n\n" +
	"```\nnot-a-project\n: inside a fence\n```\n\n" +
	"# Misc\n\ngamma\n: No link.\n\nlonely\n\n[delta](https://github.com/e/delta)\n: Not cloned.\n"

func TestParseList(t *testing.T) {
	url := func(s string) *string { return &s }
	want := []Entry{
		{"alpha", "Tools", url("https://github.com/e/alpha"), "The first."},
		{"gamma", "Misc", nil, "No link."},
		{"delta", "Misc", url("https://github.com/e/delta"), "Not cloned."},
	}
	if got := ParseList(list); !reflect.DeepEqual(got, want) {
		t.Errorf("ParseList = %+v, want %+v", got, want)
	}
	if got := ParseList("a\r\n: One.\r\n"); len(got) != 1 || got[0].Name != "a" || got[0].Description != "One." {
		t.Errorf("CRLF list = %+v", got)
	}
	if got := ParseList(""); len(got) != 0 {
		t.Errorf("empty list = %+v", got)
	}
}

func TestAddEntry(t *testing.T) {
	cases := []struct{ name, text, section, want string }{
		{"empty section", "## Tools\n", "Tools", "## Tools\n\nfrob\n: F.\n"},
		{"after the last entry", "## Tools\n\na\n: A.\n\n## Misc\n\nb\n: B.\n", "Tools",
			"## Tools\n\na\n: A.\n\nfrob\n: F.\n\n## Misc\n\nb\n: B.\n"},
		{"last section", "## Tools\n\na\n: A.\n", "Tools", "## Tools\n\na\n: A.\n\nfrob\n: F.\n"},
		{"CRLF kept", "## Tools\r\n", "Tools", "## Tools\r\n\r\nfrob\r\n: F.\r\n"},
		{"a fenced heading is not one", "```\n## Tools\n```\n", "Tools", ""},
	}
	for _, c := range cases {
		got, ok := AddEntry(c.text, c.section, "frob", "F.")
		if c.want == "" {
			if ok {
				t.Errorf("%s: found a section in %q", c.name, c.text)
			}
		} else if !ok || got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	if _, ok := AddEntry("## Tools\n", "Nope", "frob", "F."); ok {
		t.Error("a missing section should not be found")
	}
}

func TestParseCodeMeta(t *testing.T) {
	cases := []struct {
		text  string
		langs []string
		ver   *string
	}{
		{`{"version":"1.0.0","developmentStatus":"active","programmingLanguage":["Go >= 1.27"]}`, []string{"Go >= 1.27"}, ptr("1.0.0")},
		{`{"programmingLanguage":"Deno"}`, []string{"Deno"}, nil},
		{`{"programmingLanguage":{"name":"Go"}}`, []string{"Go"}, nil},
		{`{"programmingLanguage":[{"name":"Go"},"SQL",3]}`, []string{"Go", "SQL"}, nil},
		{`{}`, []string{}, nil},
	}
	for _, c := range cases {
		m, err := ParseCodeMeta(c.text, "codemeta.json")
		if err != nil {
			t.Errorf("%s: %v", c.text, err)
			continue
		}
		if !reflect.DeepEqual(m.ProgrammingLanguage, c.langs) || !reflect.DeepEqual(m.Version, c.ver) {
			t.Errorf("%s: got %+v", c.text, m)
		}
	}
	for _, bad := range []string{`{`, `[]`, `"x"`, `null`} {
		_, err := ParseCodeMeta(bad, "codemeta.json")
		if f := AsFailure(err); err == nil || f.Code != 65 || f.Message[:14] != "codemeta.json:" {
			t.Errorf("%s: err = %v", bad, err)
		}
	}
}

func ptr(s string) *string { return &s }

func mkfile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindWorkspace(t *testing.T) {
	root := t.TempDir()
	mkfile(t, filepath.Join(root, "Experiments.md"), list)
	deep := filepath.Join(root, "alpha", "sub")
	os.MkdirAll(deep, 0o755)
	w, err := FindWorkspace(deep)
	if err != nil || w.Root != root || len(w.Entries) != 3 {
		t.Fatalf("FindWorkspace = %+v, %v", w, err)
	}
	// Projects.md is used when there is no Experiments.md.
	other := t.TempDir()
	mkfile(t, filepath.Join(other, "Projects.md"), "a\n: A.\n")
	if w, err := FindWorkspace(other); err != nil || len(w.Entries) != 1 {
		t.Errorf("Projects.md: %+v, %v", w, err)
	}
	// The nearest list wins.
	mkfile(t, filepath.Join(root, "alpha", "Projects.md"), "z\n: Z.\n")
	if w, _ := FindWorkspace(deep); w.Root != filepath.Join(root, "alpha") {
		t.Errorf("nearest root = %s", w.Root)
	}
	empty := t.TempDir()
	_, err = FindWorkspace(empty)
	if f := AsFailure(err); err == nil || f.Code != 66 {
		t.Errorf("no workspace: %v", err)
	}
}

func TestCurrentProject(t *testing.T) {
	w := &Workspace{Root: "/lab", Entries: ParseList(list)}
	if e, ok := w.CurrentProject("/lab/alpha/sub"); !ok || e.Name != "alpha" {
		t.Errorf("inside alpha: %+v %v", e, ok)
	}
	for _, dir := range []string{"/lab", "/lab/other", "/elsewhere"} {
		if _, ok := w.CurrentProject(dir); ok {
			t.Errorf("%s is in no project", dir)
		}
	}
}

func TestDescribe(t *testing.T) {
	root := t.TempDir()
	mkfile(t, filepath.Join(root, "alpha", "codemeta.json"), `{"version":"0.1.0"}`)
	os.MkdirAll(filepath.Join(root, "agents", "projects", "alpha"), 0o755)
	w := &Workspace{Root: root, Entries: ParseList(list)}
	d, err := w.Describe(w.Entries[0])
	if err != nil || d.Directory == nil || *d.Directory != "alpha" || d.CodeMeta == nil ||
		*d.CodeMeta.Version != "0.1.0" || d.Records == nil || *d.Records != "agents/projects/alpha" {
		t.Errorf("alpha: %+v, %v", d, err)
	}
	d, err = w.Describe(w.Entries[2]) // delta is not cloned
	if err != nil || d.Directory != nil || d.CodeMeta != nil || d.Records != nil {
		t.Errorf("delta: %+v, %v", d, err)
	}
	mkfile(t, filepath.Join(root, "gamma", "codemeta.json"), `{`)
	if _, err := w.Describe(w.Entries[1]); AsFailure(err).Code != 65 {
		t.Errorf("bad codemeta: %v", err)
	}
}
