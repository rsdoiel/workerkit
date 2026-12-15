package workerkit

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// goFiles lists the names of the .go files of a directory, if it is there.
func goFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

var (
	buildIgnore = regexp.MustCompile(`(?m)^//go:build ignore\s*$`)
	beforePkg   = regexp.MustCompile(`^(?:\s|//[^\n]*|/\*[\s\S]*?\*/)*`)
	packageLine = regexp.MustCompile(`^package\s+([\p{L}_][\p{L}\p{N}_]*)`)
	skipGoFile  = regexp.MustCompile(`^[._]|_test\.go$`)
)

// packageOf reads the package clause of Go source, or nothing for a file that
// has none or is built only on request.
func packageOf(text string) (string, bool) {
	if buildIgnore.MatchString(text) {
		return "", false
	}
	text = strings.TrimPrefix(text, "\uFEFF")
	text = text[len(beforePkg.FindString(text)):]
	m := packageLine.FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	return m[1], true
}

/** RootPackages names the packages of the Go files at the root of a module,
 * leaving out tests and the files Go ignores.
 *
 * Parameters:
 *   dir (string) — the module's directory, which need not exist
 *
 * Returns:
 *   []string — each package name once, in the order of the files
 *   error — if a file cannot be read
 *
 * Example:
 *   names, err := workerkit.RootPackages("/lab/frob") // ["frob"]
 */
func RootPackages(dir string) ([]string, error) {
	files, err := goFiles(dir)
	if err != nil {
		return nil, err
	}
	found := []string{}
	for _, file := range files {
		if skipGoFile.MatchString(file) {
			continue
		}
		text, ok, err := ReadIfPresent(filepath.Join(dir, file))
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if name, ok := packageOf(text); ok && !slices.Contains(found, name) {
			found = append(found, name)
		}
	}
	return found, nil
}

/** Program says what to do about a module's command line program: add the
 * files that are missing, or leave a program of another hand alone, reporting
 * its main.go if it has one.
 *
 * Fields:
 *   Add (bool) — add the files of the cli kind
 *   KeptMain (bool) — a main.go of another hand is being left alone
 *
 * Example:
 *   p := workerkit.Program{Add: true}
 */
type Program struct {
	Add, KeptMain bool
}

/** PlanProgram looks for a program someone else wrote.
 *
 * Parameters:
 *   dir (string) — the module's directory, which need not exist
 *   name (string) — the project
 *
 * Returns:
 *   Program — nothing is changed
 *   error — if a directory cannot be read
 *
 * Example:
 *   p, err := workerkit.PlanProgram("/lab/frob", "frob") // Program{Add: true}
 */
func PlanProgram(dir, name string) (Program, error) {
	command := filepath.Join(dir, "cmd", name)
	library := filepath.Join(dir, "internal", "cli")
	other := func(d string, ours ...string) (bool, error) {
		files, err := goFiles(d)
		for _, f := range files {
			if !slices.Contains(ours, f) {
				return true, err
			}
		}
		return false, err
	}
	foreignCmd, err := other(command, "main.go")
	if err != nil {
		return Program{}, err
	}
	foreignLib, err := other(library, "cli.go", "cli_test.go")
	if err != nil {
		return Program{}, err
	}
	main, err := Exists(filepath.Join(command, "main.go"))
	if err != nil {
		return Program{}, err
	}
	hasCli, err := Exists(filepath.Join(library, "cli.go"))
	if err != nil {
		return Program{}, err
	}
	add := !(foreignCmd || foreignLib) && !(main && !hasCli)
	return Program{Add: add, KeptMain: !add && main}, nil
}
