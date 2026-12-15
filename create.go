package workerkit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// goKeywords are Go's keywords, none of which can name a package.
var goKeywords = strings.Fields("break case chan const continue default defer else fallthrough for func go " +
	"goto if import interface map package range return select struct switch type var")

const (
	recordsIndex = "agents/projects/index.md"
	indexHeader  = "| Project | Description | Overview | Also holds |\n|---|---|---|---|"
)

var (
	projectNameRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	tableRule     = regexp.MustCompile(`^\|[\s|:-]+\|\s*$`)
	rowName       = regexp.MustCompile(`^\|\s*\[([^\]]+)\]`)
	goVersionOut  = regexp.MustCompile(`^go(\d[\w.]*)`)
	goPrefix      = regexp.MustCompile(`(?i)^go\b`)
)

/** Item is one thing project create or handoff new saw to, and what it did.
 *
 * Fields:
 *   Path (string) — the file, or "kb:NAME" for the knowledge base
 *   Result (string) — "created", "updated" or "kept"
 *
 * Example:
 *   i := workerkit.Item{Path: "frob/LICENSE", Result: "created"}
 */
type Item struct {
	Path   string `json:"path"`
	Result string `json:"result"`
}

/** CheckName refuses a name that cannot be a Go project of the workspace.
 *
 * Parameters:
 *   name (string) — the proposed project name
 *
 * Returns:
 *   error — a usage Failure, or nil
 *
 * Example:
 *   err := workerkit.CheckName("frob") // nil
 */
func CheckName(name string) error {
	if !projectNameRE.MatchString(name) || slices.Contains(goKeywords, name) || name == "main" || name == "workspace" {
		return Usage(fmt.Sprintf("bad project name %s: use lowercase letters, digits and _, "+
			"starting with a letter; not a Go keyword, main or workspace", name))
	}
	return nil
}

/** AddRow puts a project's row in the records index, in order of name.
 *
 * Parameters:
 *   text (string) — the contents of the index
 *   name (string) — the project
 *   row (string) — its table row
 *
 * Returns:
 *   string — the new index
 *   bool — false when the row is already there
 *
 * Example:
 *   got, ok := workerkit.AddRow("", "a", "| [a](a/) | A. | — | notes |")
 */
func AddRow(text, name, row string) (string, bool) {
	if strings.Contains(text, "| ["+name+"](") {
		return "", false
	}
	all := strings.Split(text, "\n")
	header := -1
	for i, l := range all {
		if strings.HasPrefix(l, "|") && i+1 < len(all) && tableRule.MatchString(all[i+1]) {
			header = i
			break
		}
	}
	if header < 0 {
		gap := "\n"
		if text == "" || strings.HasSuffix(text, "\n\n") {
			gap = ""
		}
		return text + gap + indexHeader + "\n" + row + "\n", true
	}
	at := header + 2
	for at < len(all) && strings.HasPrefix(all[at], "|") {
		if m := rowName.FindStringSubmatch(all[at]); m != nil && strings.ToLower(m[1]) > name {
			break
		}
		at++
	}
	all = slices.Insert(all, at, row)
	return strings.Join(all, "\n"), true
}

type toolOut struct {
	code           int
	stdout, reason string
}

// runTool runs one of the programs project create depends on.
func runTool(dir, program string, args ...string) (toolOut, error) {
	cmd := exec.Command(program, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		switch {
		case errors.As(err, &exit):
			code = exit.ExitCode()
		case errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist):
			return toolOut{}, Unavailable(program + " was not found")
		default:
			return toolOut{}, err
		}
	}
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	// Callers put the program's name in front.
	reason := strings.TrimPrefix(lines[len(lines)-1], program+": ")
	if reason == "" {
		reason = fmt.Sprintf("exit %d", code)
	}
	return toolOut{code, stdout.String(), reason}, nil
}

type projectMeta struct {
	description string
	languages   []string
}

func readMeta(root, name string) (projectMeta, error) {
	shown := name + "/codemeta.json"
	text, ok, err := ReadIfPresent(filepath.Join(root, shown))
	if err != nil || !ok {
		return projectMeta{languages: []string{}}, err
	}
	meta, err := ParseCodeMeta(text, shown)
	if err != nil {
		return projectMeta{}, err
	}
	var doc struct {
		Description any `json:"description"`
	}
	_ = json.Unmarshal([]byte(text), &doc)
	m := projectMeta{languages: meta.ProgrammingLanguage}
	if s, ok := doc.Description.(string); ok {
		m.description = strings.Join(strings.Fields(s), " ")
	}
	return m, nil
}

// createPlan is what has been checked and decided before writing.
type createPlan struct {
	w           *Workspace
	name        string
	description string
	config      ProjectConfig
	goVersion   string
	// list is the project list file, and its new contents when the project is
	// not yet listed.
	listFile string
	listText string
	listNew  bool
	// module is the module path: that of an existing go.mod, else the one to write.
	module string
	// program is present for the cli kind.
	program *Program
	// known is whether the knowledge base already has the project.
	known bool
}

// hasSource reports whether a directory already holds Go source of its own.
func hasSource(dir, name string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	ours := []string{"version.go", name + ".go", name + "_test.go"}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".go") && !slices.Contains(ours, e.Name()) {
			return true, nil
		}
	}
	return false, nil
}

// checkSource refuses Go sources that the files to be written would not fit,
// and plans the program of the cli kind.
func checkSource(dir, name, kind, prefix string) (module string, program *Program, err error) {
	packages, err := RootPackages(dir)
	if err != nil {
		return "", nil, err
	}
	cli := kind == "cli"
	if cli && slices.Contains(packages, "main") {
		return "", nil, Negative(fmt.Sprintf("%s: its root is package main, which cannot be imported", name))
	}
	// cmt names version.go, and wk names NAME.go, after the project.
	for _, p := range packages {
		if p == name {
			continue
		}
		hasVersion, err := Exists(filepath.Join(dir, "version.go"))
		if err != nil {
			return "", nil, err
		}
		bad := !hasVersion
		if !bad {
			own, err := hasSource(dir, name)
			if err != nil {
				return "", nil, err
			}
			named, err := Exists(filepath.Join(dir, name+".go"))
			if err != nil {
				return "", nil, err
			}
			bad = !own && !named
		}
		if bad {
			return "", nil, Negative(fmt.Sprintf("%s: its root is package %s, not %s", name, p, name))
		}
		break
	}
	goMod, found, err := ReadIfPresent(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", nil, err
	}
	module = prefix + name
	if found {
		module = ParseGoMod(goMod).Module
	}
	if !cli {
		return module, nil, nil
	}
	if module == "" {
		return "", nil, BadData(name + "/go.mod: no module line")
	}
	p, err := PlanProgram(dir, name)
	return module, &p, err
}

func checkCreate(w *Workspace, args []string, options map[string]string) (*createPlan, error) {
	if len(args) != 3 {
		return nil, Usage("project create needs NAME go module|cli")
	}
	name, language, kind := args[0], args[1], args[2]
	if err := CheckName(name); err != nil {
		return nil, err
	}
	if language != "go" {
		return nil, Usage("unknown language " + language)
	}
	if kind != "module" && kind != "cli" {
		return nil, Usage("unknown kind " + kind)
	}
	given, hasGiven := options["description"]
	if hasGiven && (strings.ContainsAny(given, "\r\n") || strings.TrimSpace(given) == "") {
		return nil, Usage("--description takes one line of text")
	}
	config, err := LoadProjectConfig(w.Root)
	if err != nil {
		return nil, err
	}

	dir := filepath.Join(w.Root, name)
	if taken, err := Exists(dir); err != nil {
		return nil, err
	} else if taken {
		if isDir, err := IsDirectory(dir); err != nil {
			return nil, err
		} else if !isDir {
			return nil, CantCreate(name + " exists and is not a directory")
		}
	}
	meta, err := readMeta(w.Root, name)
	if err != nil {
		return nil, err
	}
	if len(meta.languages) > 0 {
		isGo := false
		for _, l := range meta.languages {
			isGo = isGo || goPrefix.MatchString(l)
		}
		if !isGo {
			return nil, Negative(fmt.Sprintf("%s is a %s project", name, strings.Join(meta.languages, ", ")))
		}
	}
	description := meta.description
	if hasGiven {
		description = strings.TrimSpace(given)
	}
	if description == "" {
		return nil, Usage("--description is needed")
	}

	module, program, err := checkSource(dir, name, kind, config.ModulePrefix)
	if err != nil {
		return nil, err
	}

	p := &createPlan{w: w, name: name, description: description, config: config, module: module, program: program}
	for _, candidate := range ListFiles {
		if ok, err := Exists(filepath.Join(w.Root, candidate)); err != nil {
			return nil, err
		} else if ok {
			p.listFile = candidate
			break
		}
	}
	listed := false
	for _, e := range w.Entries {
		listed = listed || e.Name == name
	}
	if !listed {
		asked, hasAsked := options["section"]
		section := asked
		if !hasAsked {
			section = config.Section
		}
		if section == "" {
			return nil, BadConfig(`wk.json: it needs "section"`)
		}
		text, err := os.ReadFile(filepath.Join(w.Root, p.listFile))
		if err != nil {
			return nil, err
		}
		next, ok := AddEntry(string(text), section, name, description)
		if !ok {
			message := fmt.Sprintf("%s has no section %s", p.listFile, section)
			if !hasAsked {
				return nil, BadConfig("wk.json: " + message)
			}
			return nil, Usage(message)
		}
		p.listText, p.listNew = next, true
	}

	for _, tool := range [][2]string{{"git", "--version"}, {"go", "version"}, {"cmt", "--version"}, {"kb", "--version"}} {
		out, err := runTool(w.Root, tool[0], tool[1])
		if err != nil {
			return nil, err
		}
		if out.code != 0 {
			return nil, Unavailable(fmt.Sprintf("%s: %s", tool[0], out.reason))
		}
	}
	asked, err := runTool(w.Root, "go", "env", "GOVERSION")
	if err != nil {
		return nil, err
	}
	if m := goVersionOut.FindStringSubmatch(asked.stdout); m != nil {
		p.goVersion = m[1]
	} else {
		return nil, Unavailable("go: " + asked.reason)
	}
	// Reading the project also shows that there is a knowledge base to add to.
	shown, err := runTool(w.Root, "kb", "project", "show", name)
	if err != nil {
		return nil, err
	}
	if shown.code > 1 {
		return nil, Unavailable("kb: " + shown.reason)
	}
	p.known = shown.code == 0
	return p, nil
}

// codemetaFor writes the codemeta.json of a new project.
func codemetaFor(p *createPlan, repository string) (string, error) {
	language := []string{"Go >= " + p.goVersion}
	now := time.Now()
	doc := struct {
		Context              string            `json:"@context"`
		Type                 string            `json:"type"`
		Name                 string            `json:"name"`
		Description          string            `json:"description"`
		CodeRepository       string            `json:"codeRepository"`
		IssueTracker         string            `json:"issueTracker"`
		Author               []json.RawMessage `json:"author"`
		License              string            `json:"license"`
		CopyrightHolder      string            `json:"copyrightHolder"`
		CopyrightYear        int               `json:"copyrightYear"`
		DateCreated          string            `json:"dateCreated"`
		DateModified         string            `json:"dateModified"`
		Version              string            `json:"version"`
		DevelopmentStatus    string            `json:"developmentStatus"`
		ProgrammingLanguage  []string          `json:"programmingLanguage"`
		SoftwareRequirements []string          `json:"softwareRequirements"`
	}{
		"https://w3id.org/codemeta/3.0", "SoftwareSourceCode", p.name, p.description,
		repository, repository + "/issues", p.config.Author, p.config.License, p.config.CopyrightHolder,
		now.Year(), today(), today(), "0.0.0", "concept", language, language,
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(doc)
	return buf.String(), err
}

// apply carries out a plan, adding to items as each step is done.
func apply(p *createPlan, items *[]Item) error {
	w, name, description := p.w, p.name, p.description
	dir := filepath.Join(w.Root, name)
	repository := "https://" + p.config.ModulePrefix + name
	build := ""
	if p.program != nil && p.program.Add {
		build = fmt.Sprintf("\ngo build -o bin/%s ./cmd/%s", name, name)
	}
	values := map[string]string{"name": name, "description": description, "repository": repository, "build": build}
	done := func(path, result string) { *items = append(*items, Item{path, result}) }
	file := func(path, text string) error {
		result, err := WriteNew(filepath.Join(w.Root, path), text)
		if err != nil {
			return err
		}
		done(path, string(result))
		return nil
	}
	fromTemplate := func(path, source string, vals map[string]string) error {
		text, err := template(source, vals)
		if err != nil {
			return err
		}
		return file(path, text)
	}

	had, err := IsDirectory(dir)
	if err != nil {
		return err
	}
	if !had {
		if err := os.Mkdir(dir, 0o755); err != nil {
			if errors.Is(err, fs.ErrPermission) {
				return err
			}
			return CantCreate(fmt.Sprintf("%s: %s", name, err))
		}
	}
	if had {
		done(name+"/", "kept")
	} else {
		done(name+"/", "created")
	}
	if ok, err := Exists(filepath.Join(dir, ".git")); err != nil {
		return err
	} else if ok {
		done(name+"/.git", "kept")
	} else {
		out, err := Git(w.Root, []string{"init", "-q", "-b", "main", name}, "")
		if err != nil {
			return err
		}
		if !out.Success {
			return CantCreate(fmt.Sprintf("%s: %s", name, out.Reason))
		}
		done(name+"/.git", "created")
	}
	if ok, err := Exists(filepath.Join(w.Root, ".git")); err != nil {
		return err
	} else if ok {
		skip, err := Ignored(w.Root, []string{name})
		if err != nil {
			return err
		}
		if skip[name] {
			done(".gitignore", "kept")
		} else {
			line, err := IgnoreEntry(name)
			if err != nil {
				return err
			}
			if err := AddEntries(w.Root, []string{line}); err != nil {
				return err
			}
			done(".gitignore", "updated")
		}
	}

	meta, err := codemetaFor(p, repository)
	if err != nil {
		return err
	}
	if err := file(name+"/codemeta.json", meta); err != nil {
		return err
	}
	if err := file(name+"/LICENSE", p.config.LicenseText); err != nil {
		return err
	}
	if err := fromTemplate(name+"/README.md", "README.md", values); err != nil {
		return err
	}
	if err := fromTemplate(name+"/.gitignore", "gitignore", values); err != nil {
		return err
	}
	if err := file(name+"/go.mod", fmt.Sprintf("module %s\n\ngo %s\n", p.module, p.goVersion)); err != nil {
		return err
	}
	// A directory with sources of its own is not given a second package.
	adopted, err := hasSource(dir, name)
	if err != nil {
		return err
	}
	for _, source := range []string{"module.go", "module_test.go"} {
		path := name + "/" + strings.Replace(source, "module", name, 1)
		if taken, err := Exists(filepath.Join(w.Root, path)); err != nil {
			return err
		} else if adopted && !taken {
			continue
		}
		if err := fromTemplate(path, source, values); err != nil {
			return err
		}
	}
	if p.program != nil && p.program.Add {
		program := map[string]string{"name": name, "summary": description, "quoted": string(stringRaw(description)), "module": p.module}
		// main.go comes last: with it and no cli.go, a program is another's.
		for _, f := range [][2]string{{"internal/cli/cli.go", "cli.go"}, {"internal/cli/cli_test.go", "cli_test.go"}, {"cmd/" + name + "/main.go", "main.go"}} {
			if err := fromTemplate(name+"/"+f[0], f[1], program); err != nil {
				return err
			}
		}
	} else if p.program != nil && p.program.KeptMain {
		done(name+"/cmd/"+name+"/main.go", "kept")
	}

	derived := []string{"version.go", "CITATION.cff"}
	var missing []string
	for _, f := range derived {
		if ok, err := Exists(filepath.Join(dir, f)); err != nil {
			return err
		} else if !ok {
			missing = append(missing, f)
		}
	}
	if len(missing) > 0 {
		out, err := runTool(dir, "cmt", append([]string{"codemeta.json"}, missing...)...)
		if err != nil {
			return err
		}
		if out.code != 0 {
			// What a failed cmt wrote may be cut short, and a rerun would keep it.
			for _, f := range missing {
				if err := os.Remove(filepath.Join(dir, f)); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return err
				}
			}
			return Unavailable("cmt: " + out.reason)
		}
		for _, f := range missing {
			if ok, err := Exists(filepath.Join(dir, f)); err != nil {
				return err
			} else if !ok {
				return Unavailable("cmt: wrote no " + f)
			}
		}
	}
	for _, f := range derived {
		if slices.Contains(missing, f) {
			done(name+"/"+f, "created")
		} else {
			done(name+"/"+f, "kept")
		}
	}

	if p.known {
		done("kb:"+name, "kept")
	} else {
		added, err := runTool(w.Root, "kb", "project", "add", "--status", "concept", "--", name, description)
		if err != nil {
			return err
		}
		if added.code != 0 {
			return Unavailable("kb: " + added.reason)
		}
		done("kb:"+name, "created")
	}

	if err := fromTemplate("agents/projects/"+name+"/notes/overview.md", "overview.md", values); err != nil {
		return err
	}
	index, haveIndex, err := ReadIfPresent(filepath.Join(w.Root, recordsIndex))
	if err != nil {
		return err
	}
	if !haveIndex {
		index = "# Project Paper Trails — index\n\n"
	}
	cell := strings.ReplaceAll(description, "|", `\|`)
	row := fmt.Sprintf("| [%s](%s/) | %s | [overview](%s/notes/overview.md) | notes |", name, name, cell, name)
	if next, ok := AddRow(index, name, row); !ok {
		done(recordsIndex, "kept")
	} else {
		if err := ReplaceFile(filepath.Join(w.Root, recordsIndex), next); err != nil {
			return err
		}
		if haveIndex {
			done(recordsIndex, "updated")
		} else {
			done(recordsIndex, "created")
		}
	}

	if !p.listNew {
		done(p.listFile, "kept")
	} else {
		if err := ReplaceFile(filepath.Join(w.Root, p.listFile), p.listText); err != nil {
			return err
		}
		done(p.listFile, "updated")
	}
	return nil
}

// ItemsData is what project create and handoff new report with --json.
type ItemsData struct {
	Items []Item `json:"items"`
}

// itemsResult makes the Result of a command that reports items.
func itemsResult(items []Item, failures []*Failure, notes []string) Result {
	rows := make([]string, len(items))
	for i, it := range items {
		rows[i] = it.Path + "\t" + it.Result
	}
	return Result{Text: Lines(rows), Data: ItemsData{items}, Failures: failures, Notes: notes}
}

// asWriteFailure classes an error nothing classified as a failed write.
func asWriteFailure(err error) *Failure {
	f := AsFailure(err)
	if f.Code == 70 {
		return IOFailure(f.Message)
	}
	return f
}

/** ProjectCreate runs wk project create: it sets up a new project, or adopts
 * a directory, in the workspace. It never overwrites a file, so running it
 * again finishes what is missing. Everything that can be checked is checked
 * before anything is written.
 *
 * Parameters:
 *   w (*Workspace) — the workspace
 *   args ([]string) — NAME, the language and the kind
 *   options (map[string]string) — "description" and "section", if given
 *
 * Returns:
 *   Result — an item for each thing done; a failure part way is reported
 *   after what was done before it
 *   error — for a failed check, which writes nothing
 *
 * Example:
 *   r, err := workerkit.ProjectCreate(w, []string{"frob", "go", "module"}, map[string]string{"description": "Frobs."})
 */
func ProjectCreate(w *Workspace, args []string, options map[string]string) (Result, error) {
	plan, err := checkCreate(w, args, options)
	if err != nil {
		return Result{}, err
	}
	items := []Item{}
	var failures []*Failure
	if err := apply(plan, &items); err != nil {
		failures = append(failures, asWriteFailure(err))
	}
	return itemsResult(items, failures, nil), nil
}
