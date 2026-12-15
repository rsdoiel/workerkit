package workerkit

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const recapHeading = "## State Recap"

var emptyRecap = strings.Join([]string{recapHeading, "### Goal", "### Current State",
	"### Known Problems / Open Questions", "### Active Work / Next Steps", "### Important Files"}, "\n\n")

var sessionLog = strings.Join([]string{"## Session Log", "### Investigation", "### Decisions",
	"### Changes", "### Tests", "### Result"}, "\n\n")

var (
	headingOneOrTwo = regexp.MustCompile(`^##?\s`)
	slugRE          = regexp.MustCompile(`^[a-z0-9]+([.-][a-z0-9]+)*$`)
	handoffProject  = regexp.MustCompile(`^[A-Za-z0-9][\w.-]*$`)
	plainAuthor     = regexp.MustCompile(`^[A-Za-z][\w .-]*$`)
)

/** StateRecap returns the State Recap section of a hand-off, heading included.
 * Headings inside fenced code do not end it.
 *
 * Parameters:
 *   text (string) — the contents of a hand-off
 *
 * Returns:
 *   string — the section, without trailing white space
 *   bool — false when there is no such section
 *
 * Example:
 *   recap, ok := workerkit.StateRecap("## State Recap\n\nA.\n\n## Session Log\n") // "## State Recap\n\nA."
 */
func StateRecap(text string) (string, bool) {
	var section []string
	fence := ""
	for _, line := range lineBreak.Split(text, -1) {
		mark := fenceLine.FindString(line)
		switch {
		case fence != "":
			if mark == fence {
				fence = ""
			}
		case mark != "":
			fence = mark
		case headingOneOrTwo.MatchString(line):
			if len(section) > 0 {
				return strings.TrimRight(strings.Join(section, "\n"), " \t\r\n"), true
			}
			if strings.TrimRight(line, " \t\r\n") == recapHeading {
				section = append(section, line)
			}
			continue
		}
		if len(section) > 0 {
			section = append(section, line)
		}
	}
	if len(section) == 0 {
		return "", false
	}
	return strings.TrimRight(strings.Join(section, "\n"), " \t\r\n"), true
}

// recapWritten reports whether a State Recap holds anything but headings.
func recapWritten(recap string) bool {
	for _, l := range strings.Split(recap, "\n") {
		if strings.TrimSpace(l) != "" && !strings.HasPrefix(l, "#") {
			return true
		}
	}
	return false
}

/** Scope is a project, or the workspace tier when Project is empty.
 *
 * Fields:
 *   Project (string) — the project's name
 *   Dir (string) — its records directory, relative to the workspace root
 */
type Scope struct {
	Project string
	Dir     string
}

func records(project string) string { return "agents/projects/" + project }

func findScope(w *Workspace, given string, hasGiven bool, cwd string) (Scope, error) {
	name := given
	if !hasGiven {
		rel, err := filepath.Rel(w.Root, cwd)
		if err != nil {
			return Scope{}, Usage("handoff new needs PROJECT or workspace here")
		}
		parts := append(strings.Split(rel, string(filepath.Separator)), "", "", "")
		if parts[0] == "agents" && parts[1] == "projects" {
			name = parts[2]
		} else if e, ok := w.CurrentProject(cwd); ok {
			name = e.Name
		}
		if name == "" {
			return Scope{}, Usage("handoff new needs PROJECT or workspace here")
		}
	}
	if name == "workspace" {
		return Scope{Dir: "agents"}, nil
	}
	known := false
	if handoffProject.MatchString(name) {
		for _, e := range w.Entries {
			known = known || e.Name == name
		}
		if !known {
			var err error
			if known, err = IsDirectory(filepath.Join(w.Root, records(name))); err != nil {
				return Scope{}, err
			}
		}
	}
	if !known {
		return Scope{}, Negative("no project named " + name)
	}
	return Scope{Project: name, Dir: records(name)}, nil
}

/** Previous is the hand-off STATE.md points at.
 *
 * Fields:
 *   Path (string) — the hand-off, relative to the workspace root
 *   Recap (string) — its State Recap
 *   Target (string) — what the link says, relative to STATE.md
 */
type Previous struct {
	Path, Recap, Target string
}

func readState(w *Workspace, shown string) (*Previous, error) {
	link := filepath.Join(w.Root, shown)
	info, err := os.Lstat(link)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Mode()&fs.ModeSymlink == 0 {
		return nil, CantCreate(shown + " is not a symbolic link")
	}
	target, err := os.Readlink(link)
	if err != nil {
		return nil, err
	}
	file := target
	if !filepath.IsAbs(target) {
		file = filepath.Join(filepath.Dir(link), target)
	}
	text, ok, err := ReadIfPresent(file)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, NoInput(fmt.Sprintf("%s points at %s, which is not there", shown, target))
	}
	path, err := filepath.Rel(w.Root, file)
	if err != nil {
		return nil, err
	}
	recap, ok := StateRecap(text)
	if !ok {
		return nil, BadData(path + ": no State Recap")
	}
	return &Previous{path, recap, target}, nil
}

func handoffDocument(slug, date string, scope Scope, previous *Previous) string {
	user := os.Getenv("USER")
	author := user
	if !plainAuthor.MatchString(user) {
		author = string(stringRaw(user))
	}
	front := []string{
		"---",
		fmt.Sprintf(`title: "%s"`, strings.ReplaceAll(slug, "-", " ")),
		fmt.Sprintf(`date: "%s"`, date),
		"author: " + author,
		`model: ""`,
	}
	if scope.Project == "" {
		front = append(front, "scope: workspace", "projects: []")
	} else {
		front = append(front, "scope: project", "project: "+scope.Project)
	}
	prev := `""`
	recap := emptyRecap
	if previous != nil {
		prev = previous.Path
		if recapWritten(previous.Recap) {
			recap = previous.Recap
		}
	}
	front = append(front, "previous: "+prev, "---")
	return strings.Join(front, "\n") + "\n\n" + recap + "\n\n" + sessionLog + "\n"
}

// point makes or moves a symbolic link in one step.
func point(link, target string) error {
	next := fmt.Sprintf("%s.%d", link, time.Now().UnixNano())
	if err := os.Symlink(target, next); err != nil {
		return err
	}
	if err := os.Rename(next, link); err != nil {
		os.Remove(next)
		return err
	}
	return nil
}

/** HandoffNew runs wk handoff new: it starts a hand-off, carrying the State
 * Recap of the last one forward, and points STATE.md at it. Everything is
 * checked before anything is written.
 *
 * Parameters:
 *   w (*Workspace) — the workspace
 *   args ([]string) — SLUG and, optionally, a project name or "workspace"
 *   cwd (string) — the current directory, to find the project when none is named
 *
 * Returns:
 *   Result — an item for the hand-off and one for STATE.md, which is left
 *   alone while the State Recap has no text
 *   error — for a failed check, which writes nothing
 *
 * Example:
 *   r, err := workerkit.HandoffNew(w, []string{"release-prep", "frob"}, cwd)
 */
func HandoffNew(w *Workspace, args []string, cwd string) (Result, error) {
	if len(args) == 0 {
		return Result{}, Usage("handoff new needs SLUG")
	}
	slug := args[0]
	if !slugRE.MatchString(slug) {
		return Result{}, Usage(fmt.Sprintf("bad slug %s: use lowercase letters and digits, joined by - or .", slug))
	}
	given := ""
	if len(args) > 1 {
		given = args[1]
	}
	scope, err := findScope(w, given, len(args) > 1, cwd)
	if err != nil {
		return Result{}, err
	}
	state := scope.Dir + "/STATE.md"
	previous, err := readState(w, state)
	if err != nil {
		return Result{}, err
	}

	date := today()
	path := fmt.Sprintf("%s/hand-off/%s-%s.md", scope.Dir, strings.ReplaceAll(date, "-", ""), slug)
	items := []Item{}
	var failures []*Failure
	var notes []string
	err = func() error {
		file := filepath.Join(w.Root, path)
		text, found, err := ReadIfPresent(file)
		if err != nil {
			return err
		}
		if !found {
			text = handoffDocument(slug, date, scope, previous)
			result, err := WriteNew(file, text)
			if err != nil {
				return err
			}
			if result == Kept {
				return IOFailure(path + " is there but cannot be read")
			}
			items = append(items, Item{path, "created"})
		} else {
			items = append(items, Item{path, "kept"})
		}
		if recap, ok := StateRecap(text); !ok || !recapWritten(recap) {
			notes = append(notes, "STATE.md not linked: write the State Recap, then run this again")
			return nil
		}
		target := "hand-off/" + filepath.Base(path)
		if previous != nil && previous.Target == target {
			items = append(items, Item{state, "kept"})
			return nil
		}
		if err := point(filepath.Join(w.Root, state), target); err != nil {
			return err
		}
		if previous != nil {
			items = append(items, Item{state, "updated"})
		} else {
			items = append(items, Item{state, "created"})
		}
		return nil
	}()
	if err != nil {
		failures = append(failures, asWriteFailure(err))
	}
	return itemsResult(items, failures, notes), nil
}
