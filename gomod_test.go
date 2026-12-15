package workerkit

import (
	"reflect"
	"testing"
)

func TestParseGoMod(t *testing.T) {
	m := ParseGoMod(`module github.com/me/scripttool

go 1.27.4

require (
	github.com/me/fdx v1.0.6
	github.com/me/fountain v1.0.5 // indirect
)

require golang.org/x/text v0.20.0

replace github.com/me/osf => ../osf

replace (
	github.com/me/termlib v0.0.10 => ../termlib
)
`)
	if m.Module != "github.com/me/scripttool" {
		t.Errorf("module = %q", m.Module)
	}
	want := []Requirement{
		{"github.com/me/fdx", "v1.0.6", false},
		{"github.com/me/fountain", "v1.0.5", true},
		{"golang.org/x/text", "v0.20.0", false},
	}
	if !reflect.DeepEqual(m.Requires, want) {
		t.Errorf("requires = %+v", m.Requires)
	}
	if !reflect.DeepEqual(m.Replaced, []string{"github.com/me/osf", "github.com/me/termlib"}) {
		t.Errorf("replaced = %v", m.Replaced)
	}
}

func TestParseGoModLeniency(t *testing.T) {
	// A quoted module path, other directives, and a file with no module line.
	m := ParseGoMod("module \"example.com/q\"\ntoolchain go1.28.0\nexclude a v1.0.0\nretract v1.0.1\n")
	if m.Module != "example.com/q" || len(m.Requires) != 0 {
		t.Errorf("got %+v", m)
	}
	if m := ParseGoMod("go 1.27\n"); m.Module != "" {
		t.Errorf("module = %q", m.Module)
	}
	// Both the indirect marker and other words in the comment.
	m = ParseGoMod("module x\nrequire a v1.0.0 // indirect; kept\nrequire b v1.0.0 // not indirectly\n")
	if !m.Requires[0].Indirect || m.Requires[1].Indirect {
		t.Errorf("indirect = %+v", m.Requires)
	}
	// Requirements and replaces are only read inside their own blocks.
	m = ParseGoMod("module x\nexclude (\n\ta v1.0.0\n)\nrequire (\n\tb v1.0.0\n)\n")
	if len(m.Requires) != 1 || m.Requires[0].Path != "b" {
		t.Errorf("requires = %+v", m.Requires)
	}
}

func TestLocateModule(t *testing.T) {
	cases := map[string]RepoLocation{
		"github.com/me/fdx":                {"github.com/me/fdx", "", 0},
		"github.com/me/knowledge/semantic": {"github.com/me/knowledge", "semantic/", 0},
		"github.com/me/foo/sub/v2":         {"github.com/me/foo", "sub/", 2},
		"github.com/me/foo/v10":            {"github.com/me/foo", "", 10},
		"github.com/me/foo/v1":             {"github.com/me/foo", "v1/", 0},
	}
	for path, want := range cases {
		if got := LocateModule(path); got != want {
			t.Errorf("LocateModule(%q) = %+v, want %+v", path, got, want)
		}
	}
}

func TestLatestRelease(t *testing.T) {
	root := LocateModule("github.com/me/knowledge")
	tags := []string{"v0.0.9", "v0.0.33", "v0.0.10", "v0.0.34-rc1", "semantic/v0.0.40", "notes", "v2.0.0", "v1.2"}
	if got, ok := LatestRelease(tags, root); !ok || got != "v0.0.33" {
		t.Errorf("root = %q, %v", got, ok)
	}
	if got, _ := LatestRelease(tags, LocateModule("github.com/me/knowledge/semantic")); got != "v0.0.40" {
		t.Errorf("semantic = %q", got)
	}
	if got, _ := LatestRelease(tags, LocateModule("github.com/me/knowledge/v2")); got != "v2.0.0" {
		t.Errorf("v2 = %q", got)
	}
	if _, ok := LatestRelease([]string{"notes"}, root); ok {
		t.Error("no release should be none")
	}
	// A short version such as v1.2 is not a release.
	if _, ok := LatestRelease([]string{"v1.2", "v1"}, root); ok {
		t.Error("short versions are not releases")
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		required, latest string
		want             Status
	}{
		{"v0.0.11", "v0.0.11", "current"},
		{"v0.0.10", "v0.0.11", "stale"},
		{"v0.0.9", "v0.0.10", "stale"},
		{"v0.0.12-0.20261201120000-abcdef123456", "v0.0.11", "ahead"},
		// A pseudo-version based on the release before is still older than it.
		{"v0.0.11-0.20261101120000-abcdef123456", "v0.0.11", "stale"},
		{"v0.0.0-20261201120000-abcdef123456", "", "unreleased"},
		{"v1.2", "v1.2.0", "unknown"},
		{"junk", "v1.0.0", "unknown"},
	}
	for _, c := range cases {
		if got := Classify(c.required, c.latest); got != c.want {
			t.Errorf("Classify(%q, %q) = %s, want %s", c.required, c.latest, got, c.want)
		}
	}
}

func TestGoDirective(t *testing.T) {
	if v, ok := GoDirective("module a\ngodebug x=1\ngo 1.27.4 // c\ntoolchain go1.28.0\n"); !ok || v != "1.27.4" {
		t.Errorf("got %q, %v", v, ok)
	}
	if _, ok := GoDirective("module a\n"); ok {
		t.Error("no go line should be none")
	}
}
