package workerkit

import (
	"reflect"
	"strings"
	"testing"
)

func TestRequirementChanges(t *testing.T) {
	before := ParseGoMod("module m\ngo 1.26\nrequire (\n\ta.io/b v1.0.0\n\ta.io/gone v1.0.0\n\ta.io/same v1.0.0\n\ta.io/ind v1.0.0 // indirect\n)\n")
	now := ParseGoMod("module m\ngo 1.27\ntoolchain go1.27.4\nrequire (\n\ta.io/b v1.1.0\n\ta.io/new v0.1.0\n\ta.io/same v1.0.0\n\ta.io/ind v1.2.0 // indirect\n)\n")
	want := []RequirementChange{
		{"a.io/b", "v1.0.0", "v1.1.0"},
		{"a.io/gone", "v1.0.0", ""},
		{"a.io/new", "", "v0.1.0"},
	}
	if got := RequirementChanges(before, now); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if got := RequirementChanges(now, now); got == nil || len(got) != 0 {
		t.Errorf("no change should be an empty list, got %#v", got)
	}
}

func cand(module string, last string, changes []RequirementChange, uses, direct []string) Candidate {
	return Candidate{Module: module, Name: strings.TrimPrefix(module, "g.io/"), Dir: strings.TrimPrefix(module, "g.io/"),
		LastRelease: last, Changes: changes, Uses: uses, Direct: direct}
}

func names(p Plan) [][2]string {
	var out [][2]string
	for _, m := range p.Modules {
		out = append(out, [2]string{m.Name, string(rune('0' + m.Stage))})
	}
	return out
}

func TestPlanReleasesStagesAndPropagation(t *testing.T) {
	change := []RequirementChange{{"x.io/y", "v1", "v2"}}
	plan := PlanReleases([]Candidate{
		cand("g.io/fdx", "v1.0.6", change, nil, nil),
		cand("g.io/osf", "v0.1.0", nil, []string{"g.io/fdx"}, []string{"g.io/fdx"}),
		cand("g.io/scripttool", "v0.2.0", nil, []string{"g.io/osf", "g.io/fdx"}, []string{"g.io/osf"}),
		cand("g.io/quiet", "v1.0.0", nil, nil, nil),
		cand("g.io/indirectonly", "v1.0.0", nil, []string{"g.io/fdx"}, nil),
		cand("g.io/fresh", "", nil, []string{"g.io/osf"}, []string{"g.io/osf"}),
	})
	want := [][2]string{{"fdx", "1"}, {"osf", "2"}, {"scripttool", "3"}}
	if got := names(plan); !reflect.DeepEqual(got, want) {
		t.Errorf("modules = %v, want %v", got, want)
	}
	if got := plan.Modules[2].After; !reflect.DeepEqual(got, []string{"g.io/fdx", "g.io/osf"}) {
		t.Errorf("scripttool after %v", got)
	}
	if got := plan.Modules[0].Order; got != 1 || plan.Modules[2].Order != 3 {
		t.Errorf("order = %d..%d", got, plan.Modules[2].Order)
	}
	if len(plan.Unreleased) != 1 || plan.Unreleased[0].Name != "fresh" || !reflect.DeepEqual(plan.Unreleased[0].After, []string{"g.io/osf"}) {
		t.Errorf("unreleased = %+v", plan.Unreleased)
	}
	if len(plan.Cycle) != 0 {
		t.Errorf("cycle = %v", plan.Cycle)
	}
}

func TestPlanReleasesSameStageIsSortedWithoutCase(t *testing.T) {
	change := []RequirementChange{{"x.io/y", "v1", "v2"}}
	plan := PlanReleases([]Candidate{
		cand("g.io/Zed", "v1.0.0", change, nil, nil),
		cand("g.io/alpha", "v1.0.0", change, nil, nil),
		cand("g.io/Mid", "v1.0.0", change, nil, nil),
	})
	var got []string
	for _, m := range plan.Modules {
		got = append(got, m.Name)
	}
	if want := []string{"alpha", "Mid", "Zed"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestPlanReleasesCycle(t *testing.T) {
	change := []RequirementChange{{"x.io/y", "v1", "v2"}}
	plan := PlanReleases([]Candidate{
		cand("g.io/a", "v1.0.0", change, []string{"g.io/b"}, []string{"g.io/b"}),
		cand("g.io/b", "v1.0.0", nil, []string{"g.io/a"}, []string{"g.io/a"}),
		cand("g.io/c", "v1.0.0", change, nil, nil),
	})
	if len(plan.Modules) != 1 || plan.Modules[0].Name != "c" {
		t.Errorf("modules = %+v", plan.Modules)
	}
	if want := []string{"g.io/a", "g.io/b"}; !reflect.DeepEqual(plan.Cycle, want) {
		t.Errorf("cycle = %v, want %v", plan.Cycle, want)
	}
}

func TestRenderMarkdown(t *testing.T) {
	plan := Plan{
		Modules: []Release{
			{Order: 1, Stage: 1, Name: "fdx", Dir: "fdx", Module: "g.io/fdx", LastRelease: "v1.0.6",
				Changes: []RequirementChange{{"x.io/y", "v1", "v2"}, {"x.io/n", "", "v0.1.0"}, {"x.io/o", "v0.2.0", ""}}},
			{Order: 2, Stage: 2, Name: "osf", Dir: "osf", Module: "g.io/osf", LastRelease: "v0.1.0", After: []string{"g.io/fdx"}, Changes: []RequirementChange{}},
		},
		Unreleased: []Pending{{Name: "fresh", Dir: "fresh", Module: "g.io/fresh", After: []string{"g.io/osf"}}},
		Cycle:      []string{},
	}
	want := "# Go modules to release\n\n" +
		"Release the stages in order. Modules within a stage do not depend on each\n" +
		"other. Before releasing a module, require the new versions of the modules\n" +
		"it comes after.\n\n" +
		"## Stage 1\n\n" +
		"1. **fdx** (`fdx`), last release v1.0.6\n" +
		"    - `x.io/y` v1 → v2\n" +
		"    - `x.io/n` added v0.1.0\n" +
		"    - `x.io/o` removed v0.2.0\n\n" +
		"## Stage 2\n\n" +
		"2. **osf** (`osf`), last release v0.1.0\n" +
		"    - after: fdx\n" +
		"    - requirements unchanged; listed for the releases above\n\n" +
		"## Never released\n\n" +
		"Not ordered, but they require a module listed above.\n\n" +
		"- **fresh** (`fresh`): osf"
	if got := RenderMarkdown(plan, "g.io/"); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := RenderMarkdown(Plan{}, "g.io/"); got != "# Go modules to release\n\nNo modules need a release." {
		t.Errorf("empty: %q", got)
	}
	if got := RenderMarkdown(Plan{Cycle: []string{"a"}}, "g.io/"); !strings.Contains(got, "No modules could be ordered.") {
		t.Errorf("cycle only: %q", got)
	}
}
