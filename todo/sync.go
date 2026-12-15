package todo

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rsdoiel/workerkit/todo/github"
)

// FileName is the list todo reads and writes, in the current directory.
const FileName = "TODO.md"

var (
	// ErrMissing means TODO.md is missing or unreadable, and sync cannot make
	// it. It is a missing input (exit 66).
	ErrMissing = errors.New("TODO.md is missing")
	// ErrWrite means TODO.md could not be written (exit 74).
	ErrWrite = errors.New("cannot write TODO.md")
)

const newFile = "# TODO\n\n## GitHub\n"

const closingHeader = "closing comment"

/** Summary counts what a sync did.
 *
 * Fields:
 *   Added, Updated, Checked, Closed, Created (int) — items and issues changed.
 *   Failed (int) — steps that failed; the sync went on with the rest.
 */
type Summary struct {
	Added, Updated, Checked, Closed, Created, Failed int
}

/** Syncer synchronizes the TODO.md in Dir with GitHub.
 *
 * Fields:
 *   Dir    (string)        — the directory holding TODO.md; also where gh and git run.
 *   Client (github.Client) — the GitHub access.
 *   In     (io.Reader)     — answers to the closing prompt.
 *   Out    (io.Writer)     — issue text, prompts and the counts.
 *   Err    (io.Writer)     — warnings and later failures, one line each.
 */
type Syncer struct {
	Dir    string
	Client github.Client
	In     io.Reader
	Out    io.Writer
	Err    io.Writer

	// DryRun reads GitHub and decides what a sync would do, then stops: it does
	// not write TODO.md, close or create an issue, or ask the closing question.
	// Before and After are then TODO.md as it is and as a sync would write it,
	// and Actions names the changes on GitHub, which are not in the file.
	DryRun  bool
	Before  []byte
	After   []byte
	Actions []string

	// Origin reads the host and OWNER/REPO of the origin remote; github.Origin when nil.
	Origin func(dir string) (host, repo string, err error)

	reader   *bufio.Reader
	sum      Summary
	failures []error
}

func (s *Syncer) fail(err error) {
	s.sum.Failed++
	s.failures = append(s.failures, err)
}

/** Run synchronizes TODO.md as TODO_SPEC.md describes. gh is checked before
 * anything is read or written. A failed step is counted and the rest goes on;
 * the file is written and the first failure is returned.
 *
 * Returns:
 *   Summary — the counts.
 *   error   — nil; a github error for gh unavailable (checked first) or a
 *             failed call; a *ParseError for a malformed TODO.md; ErrMissing;
 *             github.ErrNoRemote; ErrWrite.
 *
 * Example:
 *   s := &todo.Syncer{Dir: ".", Client: github.New("."), In: os.Stdin, Out: os.Stdout, Err: os.Stderr}
 *   sum, err := s.Run()
 */
func (s *Syncer) Run() (Summary, error) {
	if s.In == nil {
		s.In = strings.NewReader("")
	}
	if s.Out == nil {
		s.Out = io.Discard
	}
	if s.Err == nil {
		s.Err = io.Discard
	}
	if s.Origin == nil {
		s.Origin = github.Origin
	}
	s.reader = bufio.NewReader(s.In)
	s.sum, s.failures = Summary{}, nil
	s.Before, s.After, s.Actions = nil, nil, nil

	if err := s.Client.Preflight(); err != nil {
		return s.sum, err
	}
	path := filepath.Join(s.Dir, FileName)
	original, err := os.ReadFile(path)
	creating := false
	switch {
	case os.IsNotExist(err):
		creating = true
		original = nil
	case err != nil:
		return s.sum, fmt.Errorf("%w: %v", ErrMissing, err)
	}
	src := original
	if creating {
		src = []byte(newFile)
	}
	doc, err := Parse(src)
	if err != nil {
		return s.sum, fmt.Errorf("%s: %w", FileName, err)
	}
	repos, needs, err := s.resolve(doc)
	if err != nil {
		return s.sum, err
	}
	if needs.read {
		if err := s.Client.ProjectAccess(needs.write && !s.DryRun); err != nil {
			return s.sum, err
		}
	}

	save := func() error {
		if err := writeAtomic(path, doc.Bytes()); err != nil {
			if creating {
				return fmt.Errorf("%w: %v", ErrMissing, err)
			}
			return fmt.Errorf("%w: %v", ErrWrite, err)
		}
		creating = false
		return nil
	}
	for _, sec := range doc.Sections() {
		switch sec.Source.Kind {
		case SourceGitHub, SourceProject:
			if err := s.syncSection(sec, repos[sec], save); err != nil {
				return s.sum, err
			}
		}
	}

	if !hasGitHubSection(doc) {
		s.addGitHubSection(doc)
	}

	if s.DryRun {
		s.Before, s.After = original, doc.Bytes()
		s.reportFailures()
		if len(s.failures) > 0 {
			return s.sum, s.failures[0]
		}
		if creating && s.sum.Added == 0 {
			return s.sum, fmt.Errorf("%w: and the repository has no open issues to create it from", ErrMissing)
		}
		return s.sum, nil
	}

	changed := string(doc.Bytes()) != string(original)
	if creating && s.sum.Added == 0 {
		changed = false
	}
	if changed {
		if err := save(); err != nil {
			return s.sum, err
		}
	}
	s.report()
	if len(s.failures) > 0 {
		return s.sum, s.failures[0]
	}
	if creating {
		return s.sum, fmt.Errorf("%w: and the repository has no open issues to create it from", ErrMissing)
	}
	return s.sum, nil
}

// report prints the counts, then every failure after the first (the caller
// prints the first as the error).
func (s *Syncer) report() {
	fmt.Fprintf(s.Out, "sync: %d added, %d updated, %d checked, %d closed, %d created, %d failed\n",
		s.sum.Added, s.sum.Updated, s.sum.Checked, s.sum.Closed, s.sum.Created, s.sum.Failed)
	s.reportFailures()
}

// reportFailures prints every failure after the first, which the caller
// prints as the error.
func (s *Syncer) reportFailures() {
	for _, err := range s.failures[min(1, len(s.failures)):] {
		fmt.Fprintf(s.Err, "wk: %v\n", err)
	}
}

// projectNeeds says what a file asks of the gh token: read access when it has a
// Project heading, write access when an item under one is to be created.
type projectNeeds struct{ read, write bool }

// resolve checks every GitHub and Project heading's items and finds each
// GitHub heading's repository before anything is sent, so a bad file or a
// missing origin changes nothing. An item under a Project heading must name its
// repository, because a project spans several, and an `issue #?` item needs a
// title wherever it is.
func (s *Syncer) resolve(doc *Doc) (map[*Section]string, projectNeeds, error) {
	repos := map[*Section]string{}
	var needs projectNeeds
	origin := ""
	for _, sec := range doc.Sections() {
		switch sec.Source.Kind {
		case SourceProject:
			needs.read = true
		case SourceGitHub:
		default:
			continue
		}
		for _, it := range sec.Items {
			if it.Ref == nil {
				continue
			}
			if sec.Source.Kind == SourceProject {
				if it.Ref.Repo == "" {
					want := "issue OWNER/REPO#?"
					if !it.Ref.New {
						want = fmt.Sprintf("issue OWNER/REPO#%d", it.Ref.Number)
					}
					return nil, needs, fmt.Errorf("%s: %w", FileName, &ParseError{Line: it.Line,
						Msg: fmt.Sprintf("under \"## Project\" an item must name its repository, as %q", want)})
				}
				if it.Ref.New {
					needs.write = true
				}
			}
			if it.Ref.New && it.Title == "" {
				return nil, needs, fmt.Errorf("%s: %w", FileName, &ParseError{Line: it.Line, Msg: "issue #? needs a title"})
			}
		}
		if sec.Source.Kind == SourceProject {
			continue
		}
		repo := sec.Source.Repo
		if repo == "" {
			if origin == "" {
				var err error
				if _, origin, err = s.Origin(s.Dir); err != nil {
					return nil, needs, err
				}
			}
			repo = origin
		}
		repos[sec] = repo
	}
	return repos, needs, nil
}

type pendingClose struct {
	it    *Item
	repo  string
	issue github.Issue
}

// listed is an open issue with the repository it belongs to.
type listed struct {
	repo  string
	issue github.Issue
}

func key(repo string, number int) string { return fmt.Sprintf("%s#%d", repo, number) }

// fetch lists the open issues a heading covers. all is every open issue the
// heading's list holds, which is what items are synchronized against; wanted
// is the part of it that may be added as new items. They differ only for a
// Project heading with an assignee: the issues assigned to that person are
// added, while an item already in the file is synchronized against all of them.
func (s *Syncer) fetch(sec *Section, repo string) (all, wanted []listed, err error) {
	switch sec.Source.Kind {
	case SourceGitHub:
		issues, err := s.Client.ListOpen(repo)
		if err != nil {
			return nil, nil, err
		}
		for _, is := range issues {
			all = append(all, listed{repo, is})
		}
		return all, all, nil
	}
	src := sec.Source
	fromProject := func(assignee string) ([]listed, error) {
		issues, err := s.Client.ProjectIssues(src.Owner, src.Number, assignee)
		if err != nil {
			return nil, err
		}
		var out []listed
		for _, pi := range issues {
			out = append(out, listed{pi.Repo, pi.Issue})
		}
		return out, nil
	}
	if all, err = fromProject(""); err != nil {
		return nil, nil, err
	}
	if src.Assignee == "" {
		return all, all, nil
	}
	if wanted, err = fromProject(src.Assignee); err != nil {
		return nil, nil, err
	}
	return all, wanted, nil
}

func (s *Syncer) syncSection(sec *Section, repo string, save func() error) error {
	all, wanted, err := s.fetch(sec, repo)
	if err != nil {
		s.fail(err)
		return nil
	}
	isProject := sec.Source.Kind == SourceProject
	openBy := map[string]github.Issue{}
	for _, l := range all {
		openBy[key(l.repo, l.issue.Number)] = l.issue
	}
	have := map[string]bool{}
	var closes []pendingClose
	var creates []*Item

	for _, it := range sec.Items {
		if it.Ref == nil {
			continue
		}
		eff := it.Ref.Repo
		if eff == "" {
			eff = repo
		}
		if it.Ref.New {
			creates = append(creates, it)
			continue
		}
		have[key(eff, it.Ref.Number)] = true
		// The list covers the item when it is a project's (every open issue of
		// the project) or the heading's own repository's. An item the list
		// should hold and does not is closed upstream, so a checked one needs
		// no lookup; anything else is looked up by its number.
		covered := isProject || eff == repo
		var issue github.Issue
		switch is, ok := openBy[key(eff, it.Ref.Number)]; {
		case ok:
			issue = is
		case covered && it.Checked:
			continue
		default:
			if issue, err = s.Client.View(eff, it.Ref.Number); err != nil {
				s.fail(err)
				continue
			}
		}
		switch {
		case !it.Checked && issue.Open():
			if !it.SameAs(issue.Title, issue.Body) {
				it.SetTitleBody(issue.Title, FormatBody(issue.Body))
				s.sum.Updated++
			}
		case !it.Checked:
			it.SetChecked(true)
			s.sum.Checked++
		case issue.Open():
			closes = append(closes, pendingClose{it, eff, issue})
		}
	}

	s.addIssues(sec, wanted, have, isProject)

	for _, c := range closes {
		if s.DryRun {
			s.Actions = append(s.Actions, fmt.Sprintf("close %s %s", key(c.repo, c.issue.Number), c.issue.Title))
			s.sum.Closed++
			continue
		}
		comment := s.askComment(c.issue)
		if err := s.Client.Close(c.repo, c.issue.Number, comment); err != nil {
			s.fail(err)
			continue
		}
		s.sum.Closed++
	}

	for _, it := range creates {
		eff := it.Ref.Repo
		if eff == "" {
			eff = repo
		}
		if s.DryRun {
			s.Actions = append(s.Actions, fmt.Sprintf("create %s %s", eff, it.Title))
			s.sum.Created++
			continue
		}
		n, url, err := s.Client.Create(eff, it.Title, strings.Join(FormatBody(strings.Join(it.Body, "\n")), "\n"))
		if err != nil {
			s.fail(err)
			continue
		}
		it.SetRef(Ref{Repo: it.Ref.Repo, Number: n})
		s.sum.Created++
		// The number is on disk before the next call: losing it would make
		// the next sync create the issue again.
		if err := save(); err != nil {
			s.report()
			return err
		}
		if isProject {
			// A failed add leaves a real issue with its number in the file; the
			// next sync treats the item like any other and does not add it again.
			src := sec.Source
			if err := s.Client.ProjectItemAdd(src.Owner, src.Number, url); err != nil {
				s.fail(fmt.Errorf("issue %s#%d was created but not added to project %s/%d: %w", eff, n, src.Owner, src.Number, err))
			}
		}
	}
	return nil
}

// addIssues appends the listed issues that have no item, ordered by
// repository and then number. Under a GitHub heading the references are bare
// (issue #N); under a Project heading they name the repository.
func (s *Syncer) addIssues(sec *Section, issues []listed, have map[string]bool, named bool) {
	var add []listed
	for _, l := range issues {
		if !have[key(l.repo, l.issue.Number)] {
			add = append(add, l)
		}
	}
	sort.Slice(add, func(i, j int) bool {
		if add[i].repo != add[j].repo {
			return add[i].repo < add[j].repo
		}
		return add[i].issue.Number < add[j].issue.Number
	})
	for _, l := range add {
		ref := Ref{Number: l.issue.Number}
		if named {
			ref.Repo = l.repo
		}
		sec.Append(ref, l.issue.Title, FormatBody(l.issue.Body))
		s.sum.Added++
	}
}

func hasGitHubSection(doc *Doc) bool {
	for _, sec := range doc.Sections() {
		if sec.Source.Kind == SourceGitHub {
			return true
		}
	}
	return false
}

// addGitHubSection handles a file with no GitHub heading. When the directory
// is a git repository whose origin is on github.com and the repository has open
// issues, it adds a plain "## GitHub" heading at the end of the file and the
// issues under it. Anywhere else it does nothing and says nothing: the file
// is a plain list that was never meant for GitHub.
func (s *Syncer) addGitHubSection(doc *Doc) {
	host, repo, err := s.Origin(s.Dir)
	if err != nil || !strings.EqualFold(host, "github.com") {
		return
	}
	issues, err := s.Client.ListOpen(repo)
	if err != nil {
		s.fail(err)
		return
	}
	if len(issues) == 0 {
		return
	}
	var all []listed
	for _, is := range issues {
		all = append(all, listed{repo, is})
	}
	s.addIssues(doc.AddSection("GitHub"), all, nil, false)
}

// askComment shows the issue and asks whether to add a closing comment,
// until it has an answer. It returns the comment, empty for none.
func (s *Syncer) askComment(is github.Issue) string {
	fmt.Fprintf(s.Out, "#%d %s\n", is.Number, is.Title)
	if body := FormatBody(is.Body); len(body) > 0 {
		fmt.Fprintf(s.Out, "\n%s\n", strings.Join(body, "\n"))
	}
	fmt.Fprintln(s.Out)
	for {
		fmt.Fprint(s.Out, "add a comment? y/n ")
		line, err := s.reader.ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
			argv := editorArgv()
			if argv == nil {
				fmt.Fprintln(s.Err, "wk: no editor: set VISUAL or EDITOR")
				break
			}
			comment, eerr := editClosingComment(argv)
			if eerr != nil {
				fmt.Fprintf(s.Err, "wk: editor: %v\n", eerr)
				break
			}
			return comment
		case "n", "no", "":
			return ""
		}
		if err != nil {
			return "" // end of input
		}
	}
}

// editorArgv is $VISUAL, else $EDITOR, split into words; nil when neither is
// set. It is the rule kb uses.
func editorArgv() []string {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			if words, err := splitCommandLine(v); err == nil && len(words) > 0 {
				return words
			}
		}
	}
	return nil
}

// splitCommandLine splits s into words, honouring single and double quotes.
func splitCommandLine(s string) ([]string, error) {
	var words []string
	var cur strings.Builder
	inWord := false
	var quote rune
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, inWord = r, true
		case r == ' ' || r == '\t':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote in %q", s)
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words, nil
}

// editClosingComment opens argv on a temporary file whose first line is
// "closing comment" and returns what was saved, less that line.
func editClosingComment(argv []string) (string, error) {
	f, err := os.CreateTemp("", "todo-closing-*.md")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(closingHeader + "\n"); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	cmd := exec.Command(argv[0], append(append([]string(nil), argv[1:]...), f.Name())...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	b, err := os.ReadFile(f.Name())
	if err != nil {
		return "", err
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	first, rest, _ := strings.Cut(text, "\n")
	if strings.TrimSpace(first) == closingHeader {
		text = rest
	}
	return strings.TrimSpace(text), nil
}

// writeAtomic writes data to path through a temporary file in the same
// directory, keeping an existing file's permissions.
func writeAtomic(path string, data []byte) error {
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".todo-*.tmp")
	if err != nil {
		return err
	}
	name := f.Name()
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(name)
		return err
	}
	if err := f.Chmod(mode); err != nil {
		f.Close()
		os.Remove(name)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
