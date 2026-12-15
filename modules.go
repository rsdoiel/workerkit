package workerkit

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// moduleSkipped are the directories of a project not searched for modules;
// hidden ones are skipped too.
var moduleSkipped = map[string]bool{
	"node_modules": true, "vendor": true, "testdata": true, "bin": true, "dist": true, "tmp": true,
}

/** Module is one go.mod file of a listed project.
 *
 * Fields:
 *   Project (string) — the listed project it belongs to
 *   Dir (string) — the directory holding go.mod, relative to the workspace root
 *   Text (string) — the file's contents
 *   Mod (GoMod) — the parsed file
 *
 * Example:
 *   mods := workerkit.FindModules(w, []string{"alpha"}, "github.com/me/", &failures)
 */
type Module struct {
	Project string
	Dir     string
	Text    string
	Mod     GoMod
}

/** SelectProjects picks the listed projects a command is to work on.
 *
 * Parameters:
 *   w (*Workspace) — the workspace
 *   names ([]string) — projects asked for; none means every listed project
 *   that is cloned
 *
 * Returns:
 *   []string — project names, each once
 *   error — a negative Failure for a name that is not listed or not cloned
 *
 * Example:
 *   names, err := workerkit.SelectProjects(w, nil) // ["alpha", "beta"]
 */
func SelectProjects(w *Workspace, names []string) ([]string, error) {
	listed := map[string]bool{}
	var order []string
	for _, e := range w.Entries {
		if !listed[e.Name] {
			listed[e.Name] = true
			order = append(order, e.Name)
		}
	}
	candidates := order
	if len(names) > 0 {
		candidates = nil
		seen := map[string]bool{}
		for _, n := range names {
			if !seen[n] {
				seen[n] = true
				candidates = append(candidates, n)
			}
		}
	}
	wanted := []string{}
	for _, name := range candidates {
		if !listed[name] {
			return nil, Negative("no project named " + name)
		}
		present, err := IsDirectory(filepath.Join(w.Root, name))
		if err != nil {
			return nil, err
		}
		if present {
			wanted = append(wanted, name)
		} else if len(names) > 0 {
			return nil, Negative(name + " is not cloned")
		}
	}
	return wanted, nil
}

/** ModuleDirs lists the directories of a project that hold go.mod: its root,
 * then those immediately below, sorted.
 *
 * Parameters:
 *   root (string) — the workspace root
 *   project (string) — a project directory
 *
 * Returns:
 *   []string — directories relative to the root
 *   error — if a directory cannot be read
 *
 * Example:
 *   dirs, err := workerkit.ModuleDirs(w.Root, "knowledge") // ["knowledge", "knowledge/semantic"]
 */
func ModuleDirs(root, project string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, project))
	if err != nil {
		return nil, err
	}
	var below []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !moduleSkipped[e.Name()] {
			below = append(below, project+"/"+e.Name())
		}
	}
	sort.Strings(below)
	found := []string{}
	for _, dir := range append([]string{project}, below...) {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.Name() == "go.mod" && !e.IsDir() {
				found = append(found, dir)
			}
		}
	}
	return found, nil
}

/** FindModules reads the author's modules in some projects.
 *
 * Parameters:
 *   w (*Workspace) — the workspace
 *   projects ([]string) — from SelectProjects
 *   prefix (string) — modules whose path does not begin with it are left out
 *   failures (*[]*Failure) — gains one for each project or go.mod not readable
 *
 * Returns:
 *   []Module — in the order of projects
 *
 * Example:
 *   mods := workerkit.FindModules(w, []string{"alpha"}, "github.com/me/", &failures)
 */
func FindModules(w *Workspace, projects []string, prefix string, failures *[]*Failure) []Module {
	var modules []Module
	fail := func(path string, err error) {
		f := AsFailure(err)
		message := f.Message
		if !strings.HasPrefix(message, path) {
			message = fmt.Sprintf("%s: %s", path, message)
		}
		*failures = append(*failures, &Failure{message, f.Kind, f.Code})
	}
	for _, project := range projects {
		dirs, err := ModuleDirs(w.Root, project)
		if err != nil {
			fail(project, err)
		}
		for _, dir := range dirs {
			path := dir + "/go.mod"
			b, err := os.ReadFile(filepath.Join(w.Root, path))
			if err != nil {
				fail(path, err)
				continue
			}
			mod := ParseGoMod(string(b))
			if mod.Module == "" {
				fail(path, BadData(path+": no module line"))
				continue
			}
			if strings.HasPrefix(mod.Module, prefix) {
				modules = append(modules, Module{project, dir, string(b), mod})
			}
		}
	}
	return modules
}
