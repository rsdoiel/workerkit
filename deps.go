package workerkit

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Dependency is a requirement on one of the author's own modules and the
// verdict on it.
type Dependency struct {
	Requirement
	Latest string `json:"latest,omitempty"`
	Status Status `json:"status"`
}

// DepsModule is one module of a deps check with its checked requirements.
type DepsModule struct {
	Dir    string       `json:"dir"`
	Module string       `json:"module"`
	Deps   []Dependency `json:"deps"`
}

// DepsCounts is the tally of a deps check.
type DepsCounts struct {
	Modules int `json:"modules"`
	Checked int `json:"checked"`
	Stale   int `json:"stale"`
}

// DepsData is what a deps check reports with --json.
type DepsData struct {
	Modules []DepsModule `json:"modules"`
	Counts  DepsCounts   `json:"counts"`
}

// attention are the verdicts shown when no project is named.
var attention = map[Status]bool{"stale": true, "replaced": true, "unknown": true}

// remoteTags lists a repository's tags without cloning it.
func remoteTags(root, repo string) ([]string, error) {
	out, err := Git(root, []string{"ls-remote", "--tags", "--refs", "https://" + repo}, "")
	if err != nil {
		return nil, err
	}
	if !out.Success {
		return nil, Unavailable(fmt.Sprintf("cannot list tags of %s: %s", repo, out.Reason))
	}
	tags := []string{}
	for _, l := range strings.Split(out.Stdout, "\n") {
		if l == "" {
			continue
		}
		if i := strings.LastIndex(l, "refs/tags/"); i >= 0 {
			l = l[i+len("refs/tags/"):]
		}
		tags = append(tags, l)
	}
	return tags, nil
}

/** DepsCheck runs wk deps check: requirements on the author's own modules
 * that are older than the latest release on the module's host.
 *
 * Parameters:
 *   w (*Workspace) — the workspace
 *   names ([]string) — projects to check, all requirements shown; none means
 *   every cloned project, showing only what needs attention
 *
 * Returns:
 *   Result — Status 1 when a requirement is stale
 *   error — for a name that is not listed or cloned, or a missing or damaged
 *   wk.json
 *
 * Example:
 *   r, err := workerkit.DepsCheck(w, nil)
 */
func DepsCheck(w *Workspace, names []string) (Result, error) {
	cfg, err := LoadConfig(w.Root)
	if err != nil {
		return Result{}, err
	}
	prefix := cfg.ModulePrefix
	projects, err := SelectProjects(w, names)
	if err != nil {
		return Result{}, err
	}
	failures := []*Failure{}
	found := FindModules(w, projects, prefix, &failures)
	own := func(r Requirement) bool { return strings.HasPrefix(r.Path, prefix) }

	// Each repository's tags are asked for once.
	seen := map[string]bool{}
	var repos []string
	for _, m := range found {
		for _, r := range m.Mod.Requires {
			if repo := LocateModule(r.Path).Repo; own(r) && !seen[repo] {
				seen[repo] = true
				repos = append(repos, repo)
			}
		}
	}
	sort.Strings(repos)
	tagsOf := make([][]string, len(repos))
	errs := make([]error, len(repos))
	var wg sync.WaitGroup
	for i, repo := range repos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tagsOf[i], errs[i] = remoteTags(w.Root, repo)
		}()
	}
	wg.Wait()
	tags := map[string][]string{}
	for i, repo := range repos {
		if errs[i] == nil {
			tags[repo] = tagsOf[i]
		} else if f, ok := errs[i].(*Failure); ok {
			failures = append(failures, f)
		} else {
			return Result{}, errs[i]
		}
	}

	data := DepsData{Modules: []DepsModule{}}
	rows, fixes := []string{}, []string{}
	for _, m := range found {
		deps := []Dependency{}
		for _, r := range m.Mod.Requires {
			if !own(r) {
				continue
			}
			where := LocateModule(r.Path)
			known, ok := tags[where.Repo]
			if !ok {
				continue
			}
			latest, _ := LatestRelease(known, where)
			status := Classify(r.Version, latest)
			for _, replaced := range m.Mod.Replaced {
				if replaced == r.Path {
					status = "replaced"
				}
			}
			deps = append(deps, Dependency{r, latest, status})
			if len(names) > 0 || attention[status] {
				rows = append(rows, strings.Join([]string{m.Dir, r.Path, r.Version, Dash(latest), string(status)}, "\t"))
			}
		}
		if len(deps) == 0 {
			continue
		}
		data.Modules = append(data.Modules, DepsModule{m.Dir, m.Mod.Module, deps})
		data.Counts.Checked += len(deps)
		var old []string
		for _, d := range deps {
			if d.Status == "stale" {
				old = append(old, d.Path+"@"+d.Latest)
			}
		}
		data.Counts.Stale += len(old)
		if len(old) > 0 {
			fixes = append(fixes, fmt.Sprintf("fix: cd %s && go get %s && go mod tidy", m.Dir, strings.Join(old, " ")))
		}
	}
	data.Counts.Modules = len(data.Modules)
	status := 0
	if data.Counts.Stale > 0 {
		status = 1
	}
	return Result{
		Text:     Lines(rows),
		Data:     data,
		Failures: failures,
		Notes: append(fixes, fmt.Sprintf("%d modules, %d requirements checked, %d stale",
			data.Counts.Modules, data.Counts.Checked, data.Counts.Stale)),
		Status: status,
	}, nil
}
