package workerkit

import (
	"strings"
	"testing"
)

func TestCheckName(t *testing.T) {
	for _, ok := range []string{"frob", "a", "my_tool", "x9"} {
		if err := CheckName(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"Frob", "my-tool", "9lives", "", "_x", "func", "type", "main", "workspace", "a b", "é"} {
		if f := AsFailure(CheckName(bad)); f.Code != 2 || !strings.HasPrefix(f.Message, "bad project name "+bad) {
			t.Errorf("%q: %+v", bad, f)
		}
	}
}

func TestAddRow(t *testing.T) {
	row := func(name string) string { return "| [" + name + "](" + name + "/) | D. | — | notes |" }
	header := "| Project | Description | Overview | Also holds |\n|---|---|---|---|"
	// Without a table the header is added, after a blank line.
	got, ok := AddRow("# Index\n\n", "frob", row("frob"))
	if !ok || got != "# Index\n\n"+header+"\n"+row("frob")+"\n" {
		t.Errorf("new table: %q", got)
	}
	got, _ = AddRow("# Index", "frob", row("frob"))
	if got != "# Index\n"+header+"\n"+row("frob")+"\n" {
		t.Errorf("no trailing newline: %q", got)
	}
	got, _ = AddRow("", "frob", row("frob"))
	if got != header+"\n"+row("frob")+"\n" {
		t.Errorf("empty: %q", got)
	}
	// In an existing table the row goes in order of name, ignoring case.
	table := "# Index\n\n" + header + "\n" + row("alpha") + "\n" + row("Zeta") + "\n\nafter\n"
	got, _ = AddRow(table, "frob", row("frob"))
	want := "# Index\n\n" + header + "\n" + row("alpha") + "\n" + row("frob") + "\n" + row("Zeta") + "\n\nafter\n"
	if got != want {
		t.Errorf("sorted in: %q", got)
	}
	got, _ = AddRow(table, "zzz", row("zzz"))
	if want := "# Index\n\n" + header + "\n" + row("alpha") + "\n" + row("Zeta") + "\n" + row("zzz") + "\n\nafter\n"; got != want {
		t.Errorf("at the end: %q", got)
	}
	// A project already in the table is left alone.
	if _, ok := AddRow(table, "alpha", row("alpha")); ok {
		t.Error("alpha is there")
	}
}

func TestFillTemplate(t *testing.T) {
	vals := map[string]string{"name": "frob", "description": "Frobs {fast}."}
	for in, want := range map[string]string{
		"# {name}\n":           "# frob\n",
		"{description}":        "Frobs {fast}.",
		"{unknown} and {name}": "{unknown} and frob",
		"func() {}":            "func() {}",
		"{ name }":             "{ name }",
	} {
		if got := fillTemplate(in, vals); got != in && got != want {
			t.Errorf("fillTemplate(%q) = %q, want %q", in, got, want)
		}
		if got := fillTemplate(in, vals); got != want {
			t.Errorf("fillTemplate(%q) = %q, want %q", in, got, want)
		}
	}
	// Values are not themselves filled in.
	if got := fillTemplate("{description}", map[string]string{"description": "{name}", "name": "x"}); got != "{name}" {
		t.Errorf("got %q", got)
	}
}

func TestEveryTemplateIsEmbedded(t *testing.T) {
	for _, name := range []string{"README.md", "gitignore", "module.go", "module_test.go", "cli.go", "cli_test.go", "main.go", "overview.md"} {
		if text, err := readTemplate(name); err != nil || text == "" {
			t.Errorf("%s: %q, %v", name, text, err)
		}
	}
}
