package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/rsdoiel/workerkit"
)

func init() {
	commands = append(commands,
		Command{Noun: "project", Verb: "list", MaxArgs: 0, Run: projectList},
		Command{Noun: "project", Verb: "show", MaxArgs: 1, Run: projectShow},
		Command{Noun: "repo", Verb: "status", MaxArgs: 1, Run: repoStatus},
		Command{Noun: "repo", Verb: "clone", MaxArgs: -1, Run: repoClone},
		Command{Noun: "repo", Verb: "pull", MaxArgs: -1, Run: repoPull},
		Command{Noun: "deps", Verb: "check", MaxArgs: -1, Run: func(c *Call) (workerkit.Result, error) {
			return workerkit.DepsCheck(c.Workspace, c.Args)
		}},
		Command{Noun: "codemeta", Verb: "sync", MaxArgs: -1, Takes: []string{"write"}, Run: func(c *Call) (workerkit.Result, error) {
			_, write := c.Options["write"]
			return workerkit.CodemetaSync(c.Workspace, c.Args, write)
		}},
		Command{Noun: "release", Verb: "order", MaxArgs: 0, Run: func(c *Call) (workerkit.Result, error) {
			return workerkit.ReleaseOrder(c.Workspace)
		}},
		Command{Noun: "release", Verb: "check", MaxArgs: 1, Run: func(c *Call) (workerkit.Result, error) {
			dir, err := cwd()
			if err != nil {
				return workerkit.Result{}, err
			}
			return workerkit.ReleaseCheck(c.Workspace, c.Args, dir)
		}},
		Command{Noun: "project", Verb: "create", MaxArgs: 3, Takes: []string{"description", "section"}, Run: func(c *Call) (workerkit.Result, error) {
			return workerkit.ProjectCreate(c.Workspace, c.Args, c.Options)
		}},
		Command{Noun: "handoff", Verb: "new", MaxArgs: 2, Run: func(c *Call) (workerkit.Result, error) {
			dir, err := cwd()
			if err != nil {
				return workerkit.Result{}, err
			}
			return workerkit.HandoffNew(c.Workspace, c.Args, dir)
		}},
		Command{Noun: "repo", Verb: "ignore", MaxArgs: 0, Takes: []string{"write"}, Run: repoIgnore},
	)
}

// cwd returns the current directory with its links resolved.
func cwd() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(dir)
}

func projectList(c *Call) (workerkit.Result, error) {
	type row struct {
		workerkit.Entry
		Directory *string `json:"directory"`
	}
	projects := []row{}
	names := []string{}
	for _, e := range c.Workspace.Entries {
		present, err := workerkit.IsDirectory(filepath.Join(c.Workspace.Root, e.Name))
		if err != nil {
			return workerkit.Result{}, err
		}
		r := row{Entry: e}
		if present {
			name := e.Name
			r.Directory = &name
		}
		projects = append(projects, r)
		names = append(names, e.Name)
	}
	return workerkit.Result{
		Text: workerkit.Lines(names),
		Data: map[string]any{"projects": projects},
	}, nil
}

func projectShow(c *Call) (workerkit.Result, error) {
	w := c.Workspace
	var entry workerkit.Entry
	if len(c.Args) > 0 {
		found := false
		for _, e := range w.Entries {
			if e.Name == c.Args[0] {
				entry, found = e, true
				break
			}
		}
		if !found {
			return workerkit.Result{}, workerkit.Negative("no project named " + c.Args[0])
		}
	} else {
		dir, err := cwd()
		if err != nil {
			return workerkit.Result{}, err
		}
		e, ok := w.CurrentProject(dir)
		if !ok {
			return workerkit.Result{}, workerkit.Usage("project show needs NAME outside a project")
		}
		entry = e
	}
	d, err := w.Describe(entry)
	if err != nil {
		return workerkit.Result{}, err
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	var version, status, languages string
	if d.CodeMeta != nil {
		version, status = str(d.CodeMeta.Version), str(d.CodeMeta.DevelopmentStatus)
		for i, l := range d.CodeMeta.ProgrammingLanguage {
			if i > 0 {
				languages += ", "
			}
			languages += l
		}
	}
	fields := [][2]string{
		{"name", d.Name},
		{"section", d.Section},
		{"url", str(d.URL)},
		{"directory", str(d.Directory)},
		{"version", version},
		{"status", status},
		{"languages", languages},
		{"records", str(d.Records)},
		{"description", d.Description},
	}
	rows := []string{}
	for _, f := range fields {
		rows = append(rows, f[0]+": "+workerkit.Dash(f[1]))
	}
	return workerkit.Result{Text: workerkit.Lines(rows), Data: d}, nil
}

func repoIgnore(c *Call) (workerkit.Result, error) {
	_, write := c.Options["write"]
	var failures []*workerkit.Failure
	found, err := workerkit.Unignored(c.Workspace.Root, func(err error) {
		failures = append(failures, workerkit.AsFailure(err))
	})
	if err != nil {
		return workerkit.Result{}, err
	}
	written := false
	added := 0
	if write {
		entries := []string{}
		for _, f := range found {
			line, err := workerkit.IgnoreEntry(f.Path)
			if err != nil {
				failures = append(failures, workerkit.AsFailure(err))
				continue
			}
			entries = append(entries, line)
		}
		if err := workerkit.AddEntries(c.Workspace.Root, entries); err != nil {
			failures = append(failures, workerkit.AsFailure(err))
		} else {
			added = len(entries)
			written = len(entries) > 0
		}
	}
	paths := []string{}
	for _, f := range found {
		paths = append(paths, f.Path)
	}
	note := itoa(len(found)) + " not ignored"
	status := 0
	if write {
		note = itoa(added) + " added"
	} else if len(found) > 0 {
		status = 1
	}
	return workerkit.Result{
		Text:     workerkit.Lines(paths),
		Data:     map[string]any{"directories": found, "written": written},
		Failures: failures,
		Notes:    []string{note},
		Status:   status,
	}, nil
}

// counts is a tally that keeps the order its keys were first seen in, which
// is the order it is shown and written in.
type counts struct {
	keys []string
	n    map[string]int
}

func (c *counts) add(key string) {
	if c.n == nil {
		c.n = map[string]int{}
	}
	if _, seen := c.n[key]; !seen {
		c.keys = append(c.keys, key)
	}
	c.n[key]++
}

func (c *counts) note() string {
	parts := make([]string, 0, len(c.keys))
	for _, k := range c.keys {
		parts = append(parts, k+" "+itoa(c.n[k]))
	}
	return strings.Join(parts, ", ")
}

// MarshalJSON writes the tally as an object in the order of first sight.
func (c counts) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range c.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		key, _ := json.Marshal(k)
		b.Write(key)
		b.WriteByte(':')
		b.WriteString(itoa(c.n[k]))
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// outcomeRow is one repository in the result of clone and pull.
type outcomeRow struct {
	Name   string `json:"name"`
	Result string `json:"result"`
}

// each runs an action on every item, keeping going past failures, and
// collects the results. Quiet results are listed only when asked by name.
func each(names []string, named bool, quiet string, act func(i int) (workerkit.Outcome, error)) workerkit.Result {
	var failures []*workerkit.Failure
	rows := []outcomeRow{}
	var tally counts
	text := []string{}
	for i, name := range names {
		outcome, err := act(i)
		if err != nil {
			outcome = workerkit.Outcome{Result: "failed", Failure: workerkit.AsFailure(err)}
		}
		tally.add(outcome.Result)
		if named || outcome.Result != quiet {
			rows = append(rows, outcomeRow{name, outcome.Result})
			text = append(text, name+"\t"+outcome.Result)
		}
		if f := outcome.Failure; f != nil {
			failures = append(failures, &workerkit.Failure{Message: name + ": " + f.Message, Kind: f.Kind, Code: f.Code})
		}
	}
	return workerkit.Result{
		Text: workerkit.Lines(text),
		Data: struct {
			Repositories []outcomeRow `json:"repositories"`
			Counts       counts       `json:"counts"`
		}{rows, tally},
		Failures: failures,
		Notes:    []string{tally.note()},
	}
}

func unique(items []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range items {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func repoStatus(c *Call) (workerkit.Result, error) {
	var failures []*workerkit.Failure
	wanted, err := workerkit.Targets(c.Workspace, func(err error) { failures = append(failures, workerkit.AsFailure(err)) })
	if err != nil {
		return workerkit.Result{}, err
	}
	if len(c.Args) > 0 {
		var only []workerkit.Target
		for _, t := range wanted {
			if t.Name == c.Args[0] {
				only = append(only, t)
			}
		}
		if len(only) == 0 {
			return workerkit.Result{}, workerkit.Negative("no repository named " + c.Args[0])
		}
		wanted = only
	}
	repositories := []workerkit.RepoStatus{}
	rows := []string{}
	for _, t := range wanted {
		s, err := workerkit.StatusOf(t)
		if err != nil {
			f := workerkit.AsFailure(err)
			failures = append(failures, &workerkit.Failure{Message: t.Name + ": " + f.Message, Kind: f.Kind, Code: f.Code})
			continue
		}
		repositories = append(repositories, s)
		num := func(n *int) string {
			if n == nil {
				return "-"
			}
			return itoa(*n)
		}
		branch := ""
		if s.Branch != nil {
			branch = *s.Branch
		}
		rows = append(rows, strings.Join([]string{
			workerkit.Dash(s.Name), workerkit.Dash(s.State), workerkit.Dash(branch), num(s.Ahead), num(s.Behind), workerkit.Dash(s.Kind),
		}, "\t"))
	}
	return workerkit.Result{
		Text:     workerkit.Lines(rows),
		Data:     map[string]any{"repositories": repositories},
		Failures: failures,
	}, nil
}

func repoClone(c *Call) (workerkit.Result, error) {
	w := c.Workspace
	listed := map[string]workerkit.Entry{}
	var order []string
	for _, e := range w.Entries {
		if _, seen := listed[e.Name]; !seen {
			order = append(order, e.Name)
		}
		listed[e.Name] = e
	}
	names := order
	if len(c.Args) > 0 {
		names = unique(c.Args)
	}
	wanted := []workerkit.Entry{}
	for _, name := range names {
		e, ok := listed[name]
		if !ok {
			return workerkit.Result{}, workerkit.Negative("no project named " + name)
		}
		wanted = append(wanted, e)
	}
	named := len(c.Args) > 0
	return each(names, named, "present", func(i int) (workerkit.Outcome, error) {
		return workerkit.Clone(w, wanted[i], named)
	}), nil
}

// isClone reports whether a target is a directory holding .git.
func isClone(t workerkit.Target) (bool, error) {
	if ok, err := workerkit.IsDirectory(t.Path); err != nil || !ok {
		return false, err
	}
	return workerkit.Exists(filepath.Join(t.Path, ".git"))
}

func repoPull(c *Call) (workerkit.Result, error) {
	// A directory that cannot be searched only matters if it hides a name,
	// which is then reported as unknown.
	all, err := workerkit.Targets(c.Workspace, func(error) {})
	if err != nil {
		return workerkit.Result{}, err
	}
	var wanted []workerkit.Target
	if len(c.Args) == 0 {
		for _, t := range all {
			if ok, err := isClone(t); err != nil {
				return workerkit.Result{}, err
			} else if t.Kind == "project" && ok {
				wanted = append(wanted, t)
			}
		}
	} else {
		for _, name := range unique(c.Args) {
			var found *workerkit.Target
			for i := range all {
				if all[i].Name == name {
					found = &all[i]
					break
				}
			}
			if found == nil {
				return workerkit.Result{}, workerkit.Negative("no repository named " + name)
			}
			if ok, err := isClone(*found); err != nil {
				return workerkit.Result{}, err
			} else if !ok {
				return workerkit.Result{}, workerkit.Negative(name + " is not a clone")
			}
			wanted = append(wanted, *found)
		}
	}
	names := make([]string, len(wanted))
	for i, t := range wanted {
		names[i] = t.Name
	}
	return each(names, len(c.Args) > 0, "current", func(i int) (workerkit.Outcome, error) {
		return workerkit.Pull(wanted[i])
	}), nil
}
