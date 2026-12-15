package cli

import (
	"os"
	"path/filepath"

	"github.com/rsdoiel/workerkit"
)

func init() {
	commands = append(commands,
		Command{Noun: "project", Verb: "list", MaxArgs: 0, Run: projectList},
		Command{Noun: "project", Verb: "show", MaxArgs: 1, Run: projectShow},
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
