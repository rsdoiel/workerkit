package workerkit

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

/** RequirementChange is one direct requirement that differs from the latest
 * release. An empty From means it was added, an empty To that it was removed.
 *
 * Example:
 *   c := workerkit.RequirementChange{Path: "github.com/me/fountain", From: "v1.0.4", To: "v1.0.5"}
 */
type RequirementChange struct {
	Path string `json:"path"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

/** Candidate is a module that may need a release.
 *
 * Fields:
 *   Module (string) — the module path
 *   Name (string) — the module path without the prefix
 *   Dir (string) — the directory holding go.mod, relative to the workspace
 *   LastRelease (string) — the latest release tag; empty if never released
 *   Changes ([]RequirementChange) — against go.mod at that release
 *   Uses ([]string) — every requirement under the prefix, direct or indirect
 *   Direct ([]string) — the direct requirements under the prefix
 *
 * Example:
 *   c := workerkit.Candidate{Module: "github.com/me/fdx", Name: "fdx", Dir: "fdx"}
 */
type Candidate struct {
	Module, Name, Dir string
	LastRelease       string
	Changes           []RequirementChange
	Uses, Direct      []string
}

// Release is one entry of the release list.
type Release struct {
	Order       int                 `json:"order"`
	Stage       int                 `json:"stage"`
	Name        string              `json:"name"`
	Dir         string              `json:"dir"`
	Module      string              `json:"module"`
	LastRelease string              `json:"lastRelease"`
	Changes     []RequirementChange `json:"changes"`
	// After names the listed modules to release before this one.
	After []string `json:"after"`
}

// Pending is a never-released module that requires a listed one.
type Pending struct {
	Name   string   `json:"name"`
	Dir    string   `json:"dir"`
	Module string   `json:"module"`
	After  []string `json:"after"`
}

/** Plan is the ordered release list.
 *
 * Fields:
 *   Modules ([]Release) — in order
 *   Unreleased ([]Pending) — never-released dependants
 *   Cycle ([]string) — modules that cannot be ordered
 *
 * Example:
 *   p := workerkit.PlanReleases(candidates)
 */
type Plan struct {
	Modules    []Release
	Unreleased []Pending
	Cycle      []string
}

/** RequirementChanges compares the requirements of two go.mod files,
 * reporting those that are direct in either and differ in version. The go and
 * toolchain directives and indirect requirements are ignored.
 *
 * Parameters:
 *   before (GoMod) — go.mod at the latest release
 *   now (GoMod) — go.mod as it is now
 *
 * Returns:
 *   []RequirementChange — the differences, sorted by module path; never nil
 *
 * Example:
 *   workerkit.RequirementChanges(ParseGoMod("require a.io/b v1.0.0"), ParseGoMod("require a.io/b v1.1.0"))
 *   // [{a.io/b v1.0.0 v1.1.0}]
 */
func RequirementChanges(before, now GoMod) []RequirementChange {
	versions := func(m GoMod) map[string]string {
		v := map[string]string{}
		for _, r := range m.Requires {
			v[r.Path] = r.Version
		}
		return v
	}
	was, is := versions(before), versions(now)
	direct := map[string]bool{}
	for _, r := range append(append([]Requirement{}, before.Requires...), now.Requires...) {
		if !r.Indirect {
			direct[r.Path] = true
		}
	}
	paths := make([]string, 0, len(direct))
	for p := range direct {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	changes := []RequirementChange{}
	for _, p := range paths {
		if was[p] != is[p] {
			changes = append(changes, RequirementChange{p, was[p], is[p]})
		}
	}
	return changes
}

func anyIn(list []string, in func(string) bool) bool {
	for _, s := range list {
		if in(s) {
			return true
		}
	}
	return false
}

/** PlanReleases chooses the modules that need a release and orders them. A
 * released module needs one if its requirements changed, or if it directly
 * requires a module that needs one. Each is put in the earliest stage that
 * follows every listed module it requires; modules of one stage do not depend
 * on each other.
 *
 * Parameters:
 *   candidates ([]Candidate) — every module of the workspace
 *
 * Returns:
 *   Plan — releases in order, never-released dependants, and any cycle
 *
 * Example:
 *   plan := workerkit.PlanReleases(candidates) // plan.Modules[0].Name
 */
func PlanReleases(candidates []Candidate) Plan {
	listed := map[string]Candidate{}
	var released []Candidate
	for _, c := range candidates {
		if c.LastRelease != "" {
			released = append(released, c)
			if len(c.Changes) > 0 {
				listed[c.Module] = c
			}
		}
	}
	for grew := true; grew; {
		grew = false
		for _, c := range released {
			if _, in := listed[c.Module]; !in && anyIn(c.Direct, func(p string) bool { _, ok := listed[p]; return ok }) {
				listed[c.Module] = c
				grew = true
			}
		}
	}

	afterOf := func(c Candidate) []string {
		seen := map[string]bool{}
		after := []string{}
		for _, p := range c.Uses {
			if _, in := listed[p]; in && p != c.Module && !seen[p] {
				seen[p] = true
				after = append(after, p)
			}
		}
		sort.Strings(after)
		return after
	}
	byName := func(cs []Candidate) {
		sort.SliceStable(cs, func(i, j int) bool { return strings.ToLower(cs[i].Module) < strings.ToLower(cs[j].Module) })
	}

	plan := Plan{Modules: []Release{}, Unreleased: []Pending{}, Cycle: []string{}}
	placed := map[string]bool{}
	waiting := make([]Candidate, 0, len(listed))
	for _, c := range listed {
		waiting = append(waiting, c)
	}
	byName(waiting)
	for stage := 1; len(waiting) > 0; stage++ {
		var ready []Candidate
		for _, c := range waiting {
			ok := true
			for _, p := range afterOf(c) {
				ok = ok && placed[p]
			}
			if ok {
				ready = append(ready, c)
			}
		}
		if len(ready) == 0 {
			break
		}
		for _, c := range ready {
			plan.Modules = append(plan.Modules, Release{
				Order: len(plan.Modules) + 1, Stage: stage, Name: c.Name, Dir: c.Dir, Module: c.Module,
				LastRelease: c.LastRelease, Changes: c.Changes, After: afterOf(c),
			})
		}
		for _, c := range ready {
			placed[c.Module] = true
		}
		var rest []Candidate
		for _, c := range waiting {
			if !placed[c.Module] {
				rest = append(rest, c)
			}
		}
		waiting = rest
	}

	var never []Candidate
	for _, c := range candidates {
		if c.LastRelease == "" && anyIn(c.Direct, func(p string) bool { _, ok := listed[p]; return ok }) {
			never = append(never, c)
		}
	}
	byName(never)
	for _, c := range never {
		plan.Unreleased = append(plan.Unreleased, Pending{c.Name, c.Dir, c.Module, afterOf(c)})
	}
	for _, c := range waiting {
		plan.Cycle = append(plan.Cycle, c.Module)
	}
	return plan
}

/** RenderMarkdown writes a plan as a Markdown document.
 *
 * Parameters:
 *   plan (Plan) — from PlanReleases
 *   prefix (string) — module prefix, dropped from the names of listed modules
 *
 * Returns:
 *   string — Markdown, without a trailing newline
 *
 * Example:
 *   fmt.Println(workerkit.RenderMarkdown(plan, "github.com/me/"))
 */
func RenderMarkdown(plan Plan, prefix string) string {
	list := func(paths []string) string {
		short := make([]string, len(paths))
		for i, p := range paths {
			short[i] = strings.TrimPrefix(p, prefix)
		}
		return strings.Join(short, ", ")
	}
	out := []string{"# Go modules to release", ""}
	if len(plan.Modules) == 0 {
		if len(plan.Cycle) > 0 {
			out = append(out, "No modules could be ordered.", "")
		} else {
			out = append(out, "No modules need a release.", "")
		}
	} else {
		out = append(out,
			"Release the stages in order. Modules within a stage do not depend on each",
			"other. Before releasing a module, require the new versions of the modules",
			"it comes after.",
			"")
	}
	stage := 0
	for _, m := range plan.Modules {
		if m.Stage != stage {
			if stage > 0 {
				out = append(out, "")
			}
			stage = m.Stage
			out = append(out, fmt.Sprintf("## Stage %d", stage), "")
		}
		out = append(out, fmt.Sprintf("%d. **%s** (`%s`), last release %s", m.Order, m.Name, m.Dir, m.LastRelease))
		if len(m.After) > 0 {
			out = append(out, "    - after: "+list(m.After))
		}
		for _, c := range m.Changes {
			what := fmt.Sprintf("%s → %s", c.From, c.To)
			switch {
			case c.From == "":
				what = "added " + c.To
			case c.To == "":
				what = "removed " + c.From
			}
			out = append(out, fmt.Sprintf("    - `%s` %s", c.Path, what))
		}
		if len(m.Changes) == 0 {
			out = append(out, "    - requirements unchanged; listed for the releases above")
		}
	}
	if stage > 0 {
		out = append(out, "")
	}
	if len(plan.Unreleased) > 0 {
		out = append(out, "## Never released", "", "Not ordered, but they require a module listed above.", "")
		for _, m := range plan.Unreleased {
			out = append(out, fmt.Sprintf("- **%s** (`%s`): %s", m.Name, m.Dir, list(m.After)))
		}
		out = append(out, "")
	}
	return strings.TrimRight(strings.Join(out, "\n"), " \t\r\n")
}

// readCandidate compares a module's go.mod with the one at its latest release
// tag in the local clone.
func readCandidate(w *Workspace, m Module, prefix string, notes *[]string) (Candidate, error) {
	// Git is run from the project and moved down, so that a project which is
	// not a repository is not answered for by the workspace's.
	below := strings.TrimPrefix(m.Dir, m.Project)
	below = strings.TrimPrefix(below, "/")
	if below == "" {
		below = "."
	}
	ask := func(args ...string) (string, error) {
		out, err := Git(filepath.Join(w.Root, m.Project), append([]string{"-C", below}, args...), "")
		if err != nil {
			return "", err
		}
		if !out.Success {
			return "", NoInput(fmt.Sprintf("%s: git %s: %s", m.Dir, args[0], out.Reason))
		}
		return out.Stdout, nil
	}
	c := Candidate{Module: m.Mod.Module, Name: strings.TrimPrefix(m.Mod.Module, prefix), Dir: m.Dir,
		Changes: []RequirementChange{}, Uses: []string{}, Direct: []string{}}
	for _, r := range m.Mod.Requires {
		if strings.HasPrefix(r.Path, prefix) {
			c.Uses = append(c.Uses, r.Path)
			if !r.Indirect {
				c.Direct = append(c.Direct, r.Path)
			}
		}
	}
	where := LocateModule(m.Mod.Module)
	// The module must sit in its own repository, or the tags are not its own.
	out, err := ask("rev-parse", "--show-prefix")
	if err != nil {
		return c, err
	}
	sub := strings.TrimSpace(out)
	if sub != where.TagPrefix && !(where.Major >= 2 && sub == fmt.Sprintf("%sv%d/", where.TagPrefix, where.Major)) {
		*notes = append(*notes, fmt.Sprintf("warning: %s: not at the expected place in a repository", m.Dir))
		c.Direct = []string{}
		return c, nil
	}
	tagText, err := ask("tag", "--list")
	if err != nil {
		return c, err
	}
	latest, ok := LatestRelease(strings.Split(tagText, "\n"), where)
	if !ok {
		return c, nil
	}
	c.LastRelease = where.TagPrefix + latest
	then, err := ask("show", c.LastRelease+":./go.mod")
	if err != nil {
		return c, err
	}
	c.Changes = RequirementChanges(ParseGoMod(then), m.Mod)
	return c, nil
}

// OrderCounts is the tally of a release order.
type OrderCounts struct {
	Checked  int `json:"checked"`
	Releases int `json:"releases"`
}

// OrderData is what release order reports with --json.
type OrderData struct {
	Modules    []Release   `json:"modules"`
	Unreleased []Pending   `json:"unreleased"`
	Counts     OrderCounts `json:"counts"`
}

/** ReleaseOrder runs wk release order. Tags are those of the local clones.
 *
 * Parameters:
 *   w (*Workspace) — the workspace
 *
 * Returns:
 *   Result — Markdown text; a data Failure names any cycle
 *   error — for a missing or damaged wk.json
 *
 * Example:
 *   r, err := workerkit.ReleaseOrder(w); fmt.Print(r.Text)
 */
func ReleaseOrder(w *Workspace) (Result, error) {
	cfg, err := LoadConfig(w.Root)
	if err != nil {
		return Result{}, err
	}
	prefix := cfg.ModulePrefix
	projects, err := SelectProjects(w, nil)
	if err != nil {
		return Result{}, err
	}
	failures := []*Failure{}
	notes := []string{}
	seen := map[string]bool{}
	var candidates []Candidate
	for _, m := range FindModules(w, projects, prefix, &failures) {
		if seen[m.Mod.Module] {
			notes = append(notes, fmt.Sprintf("warning: %s: second copy of %s, skipped", m.Dir, m.Mod.Module))
			continue
		}
		seen[m.Mod.Module] = true
		c, err := readCandidate(w, m, prefix, &notes)
		if err != nil {
			delete(seen, m.Mod.Module)
			failures = append(failures, AsFailure(err))
			continue
		}
		candidates = append(candidates, c)
	}
	plan := PlanReleases(candidates)
	if len(plan.Cycle) > 0 {
		failures = append(failures, BadData("dependency cycle, cannot order: "+strings.Join(plan.Cycle, ", ")))
	}
	return Result{
		Text:     RenderMarkdown(plan, prefix) + "\n",
		Data:     OrderData{plan.Modules, plan.Unreleased, OrderCounts{len(candidates), len(plan.Modules)}},
		Failures: failures,
		Notes:    notes,
	}, nil
}
