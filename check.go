package workerkit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

// CheckResult is how one check ended: "ok", "failed", "skipped" when it does
// not apply, or "error" when it could not be run.
type CheckResult string

/** Check is one check and its outcome.
 *
 * Fields:
 *   Check (string) — its name, such as "tag"
 *   Result (CheckResult) — how it ended
 *   Message (string) — the problems found, for a failed check
 *
 * Example:
 *   c := workerkit.Check{Check: "tag", Result: "failed", Message: "v1.0.0 is already tagged here"}
 */
type Check struct {
	Check   string      `json:"check"`
	Result  CheckResult `json:"result"`
	Message string      `json:"message,omitempty"`
}

// CheckCounts is the tally of a release check.
type CheckCounts struct {
	Checks  int `json:"checks"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
	Errors  int `json:"errors"`
}

// CheckData is what a release check reports with --json.
type CheckData struct {
	Project string      `json:"project"`
	Version *string     `json:"version"`
	Checks  []Check     `json:"checks"`
	Counts  CheckCounts `json:"counts"`
}

// errBlocked ends a check that needs what another check has already reported
// as missing; the check is counted as not run, without a second message.
var errBlocked = errors.New("blocked")

var (
	goVersionLine = regexp.MustCompile(`(?m)^\s*(?:const\s+)?Version\s*=\s*"([^"]*)"`)
	tsVersionLine = regexp.MustCompile(`(?m)(?:^|[\s,])version(?:\s*:\s*string)?\s*=\s*["']([^"']*)["']`)
	installerLine = regexp.MustCompile(`VERSION *= *"([^"]*)"`)
	shortGo       = regexp.MustCompile(`^\d+\.\d+$`)
	goEnvVersion  = regexp.MustCompile(`^go(\d+\.\d+(?:\.\d+)?)$`)
	renamed       = regexp.MustCompile(`[RC]`)
)

/** VersionIn reads the version a version.go or version.ts file carries.
 *
 * Parameters:
 *   name (string) — "version.go" or "version.ts"
 *   text (string) — the file contents
 *
 * Returns:
 *   string — the version
 *   bool — false when no version is found
 *
 * Example:
 *   v, ok := workerkit.VersionIn("version.go", "const (\n\tVersion = \"1.0.0\"\n)\n") // "1.0.0", true
 */
func VersionIn(name, text string) (string, bool) {
	pattern := tsVersionLine
	if strings.HasSuffix(name, ".go") {
		pattern = goVersionLine
	}
	m := pattern.FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// fullVersion gives a Go version all three of its numbers.
func fullVersion(v string) string {
	if shortGo.MatchString(v) {
		return v + ".0"
	}
	return v
}

// goInUse asks go for the version a release would be built with.
func goInUse(dir string) (string, error) {
	cmd := exec.Command("go", "env", "GOVERSION")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return "", Unavailable("go cannot be run: " + err.Error())
		}
	}
	said := strings.TrimSpace(string(out))
	m := goEnvVersion.FindStringSubmatch(said)
	if err != nil || m == nil {
		if said == "" {
			said = "nothing"
		}
		return "", Unavailable("go env GOVERSION reports no release version: " + said)
	}
	return fullVersion(m[1]), nil
}

// originInfo is what the origin repository says about the branch and the tag.
type originInfo struct {
	url       bool
	head, tag string
}

// readStatus lists the changed tracked files and the untracked paths that are
// not ignored.
func readStatus(dir string) (changed, untracked []string, err error) {
	out, err := Git(dir, []string{"--no-optional-locks", "status", "--porcelain", "-z", "--untracked-files=normal"}, "")
	if err != nil {
		return nil, nil, err
	}
	if !out.Success {
		return nil, nil, NoInput("git status: " + out.Reason)
	}
	fields := strings.Split(out.Stdout, "\x00")
	for i := 0; i < len(fields); i++ {
		if fields[i] == "" {
			continue
		}
		state, path := fields[i][:min(2, len(fields[i]))], fields[i][min(3, len(fields[i])):]
		if state == "??" {
			untracked = append(untracked, path)
		} else {
			changed = append(changed, path)
		}
		// A rename or copy is followed by the name it came from.
		if renamed.MatchString(state) {
			i++
		}
	}
	return changed, untracked, nil
}

func today() string { return time.Now().Format("2006-01-02") }

// checkRun is one check: the problems it found, whether it applies at all, and
// an error when it could not be run.
type checkRun func() (found []string, applies bool, err error)

/** ReleaseCheck runs wk release check: it reads the files a release is cut
 * from, and the state of the project's repository, and says where they
 * disagree. Nothing is written.
 *
 * Parameters:
 *   w (*Workspace) — the workspace
 *   args ([]string) — a project name; without one, the project containing the
 *   current directory
 *
 * Returns:
 *   Result — a line for each failed check, with Status 1 if there is one;
 *   Failures holds what kept a check from running
 *   error — a usage Failure without a project, or for a name not listed or
 *   cloned, or a missing or damaged wk.json
 *
 * Example:
 *   r, err := workerkit.ReleaseCheck(w, []string{"alpha"}) // r.Status
 */
func ReleaseCheck(w *Workspace, args []string, cwd string) (Result, error) {
	name := ""
	if len(args) > 0 {
		name = args[0]
	} else if e, ok := w.CurrentProject(cwd); ok {
		name = e.Name
	} else {
		return Result{}, Usage("release check needs NAME outside a project")
	}
	if _, err := LoadConfig(w.Root); err != nil {
		return Result{}, err
	}
	if _, err := SelectProjects(w, []string{name}); err != nil {
		return Result{}, err
	}
	dir := filepath.Join(w.Root, name)
	read := func(file string) (string, bool, error) { return ReadIfPresent(filepath.Join(dir, file)) }

	failures := []*Failure{}
	warnings := []string{}
	fail := func(err error) {
		f := AsFailure(err)
		message := f.Message
		if !strings.HasPrefix(message, name) {
			message = name + ": " + message
		}
		for _, g := range failures {
			if g.Message == message {
				return
			}
		}
		failures = append(failures, &Failure{message, f.Kind, f.Code})
	}

	// codemeta.json and the repository are needed by most checks. What is wrong
	// with either is reported once; the checks that need it end in error.
	var meta map[string]any
	var version *string
	func() {
		text, ok, err := read("codemeta.json")
		if err == nil && !ok {
			err = NoInput(name + "/codemeta.json: not found")
		}
		if err != nil {
			fail(err)
			return
		}
		parsed, err := ParseCodeMeta(text, name+"/codemeta.json")
		if err != nil {
			fail(err)
			return
		}
		if parsed.Version != nil && *parsed.Version != "" {
			version = parsed.Version
		}
		if err := json.Unmarshal([]byte(text), &meta); err != nil {
			fail(BadData(fmt.Sprintf("%s/codemeta.json: %s", name, jsonError(err))))
			meta = nil
		}
	}()
	top, err := Git(dir, []string{"rev-parse", "--show-prefix"}, "")
	if err != nil {
		return Result{}, err
	}
	isRepository := top.Success && strings.TrimSpace(top.Stdout) == ""
	if !isRepository {
		fail(NoInput(name + ": not a Git repository"))
	}

	needMeta := func() error {
		if meta == nil {
			return errBlocked
		}
		return nil
	}
	needRepository := func() error {
		if !isRepository {
			return errBlocked
		}
		return nil
	}
	member := func(key string) string {
		if s, ok := meta[key].(string); ok {
			return strings.TrimSpace(s)
		}
		return ""
	}
	versionText := ""
	if version != nil {
		versionText = *version
	}

	var asked *originInfo
	var askedErr error
	askedDone := false
	// originOf asks the origin repository once, for both checks that need it.
	originOf := func() (*originInfo, error) {
		if askedDone {
			return asked, askedErr
		}
		askedDone = true
		asked, askedErr = func() (*originInfo, error) {
			if out, err := Git(dir, []string{"remote", "get-url", "origin"}, ""); err != nil {
				return nil, err
			} else if !out.Success {
				return &originInfo{}, nil
			}
			branch, err := Git(dir, []string{"symbolic-ref", "-q", "--short", "HEAD"}, "")
			if err != nil {
				return nil, err
			}
			head := "refs/heads/" + strings.TrimSpace(branch.Stdout)
			tag := "refs/tags/v" + versionText
			out, err := Git(dir, []string{"ls-remote", "origin", head, tag}, "")
			if err != nil {
				return nil, err
			}
			if !out.Success {
				return nil, Unavailable("cannot reach origin: " + out.Reason)
			}
			refs := map[string]string{}
			for _, l := range strings.Split(out.Stdout, "\n") {
				if hash, ref, ok := strings.Cut(l, "\t"); ok {
					refs[ref] = hash
				}
			}
			return &originInfo{true, refs[head], refs[tag]}, nil
		}()
		return asked, askedErr
	}

	type named struct {
		name string
		run  checkRun
	}
	checks := []named{
		{"version", func() ([]string, bool, error) {
			if err := needMeta(); err != nil {
				return nil, false, err
			}
			if version == nil {
				return []string{"codemeta.json has no version"}, true, nil
			}
			return nil, true, nil
		}},
		{"version-file", func() ([]string, bool, error) {
			if err := needMeta(); err != nil {
				return nil, false, err
			}
			if version == nil {
				return nil, false, nil
			}
			var found []string
			applies := false
			// A go.mod at the root makes Go the primary language, which owns the
			// version; parts in another language need no version file of their own.
			_, isGo, err := read("go.mod")
			if err != nil {
				return nil, false, err
			}
			for _, f := range []struct {
				file    string
				markers []string
			}{{"version.go", []string{"go.mod"}}, {"version.ts", []string{"deno.json", "deno.jsonc"}}} {
				text, ok, err := read(f.file)
				if err != nil {
					return nil, false, err
				}
				if ok {
					applies = true
					has, hasVersion := VersionIn(f.file, text)
					if has != versionText || !hasVersion {
						shown := has
						if !hasVersion {
							shown = "no version"
						}
						found = append(found, fmt.Sprintf("%s has %s, not %s", f.file, shown, versionText))
					}
					continue
				}
				if isGo && f.file != "version.go" {
					continue
				}
				for _, marker := range f.markers {
					if _, ok, err := read(marker); err != nil {
						return nil, false, err
					} else if !ok {
						continue
					}
					applies = true
					found = append(found, fmt.Sprintf("there is %s but no %s", marker, f.file))
					break
				}
			}
			return found, applies, nil
		}},
		{"citation", func() ([]string, bool, error) {
			if err := needMeta(); err != nil {
				return nil, false, err
			}
			if version == nil {
				return nil, false, nil
			}
			text, ok, err := read("CITATION.cff")
			if err != nil {
				return nil, false, err
			}
			if !ok {
				return []string{"there is no CITATION.cff"}, true, nil
			}
			field := func(key string) string {
				m := regexp.MustCompile(`(?m)^` + key + `:[ \t]*["']?([^"'\s]*)`).FindStringSubmatch(text)
				if m == nil {
					return ""
				}
				return m[1]
			}
			var found []string
			if field("version") != versionText {
				found = append(found, fmt.Sprintf("CITATION.cff has version '%s', not %s", field("version"), versionText))
			}
			if published := member("datePublished"); field("date-released") != published {
				found = append(found, fmt.Sprintf("CITATION.cff has date-released '%s', datePublished is '%s'", field("date-released"), published))
			}
			return found, true, nil
		}},
		{"date", func() ([]string, bool, error) {
			if err := needMeta(); err != nil {
				return nil, false, err
			}
			now := today()
			var found []string
			for _, k := range []string{"datePublished", "dateModified"} {
				if member(k) != now {
					found = append(found, fmt.Sprintf("%s is '%s', today is %s", k, member(k), now))
				}
			}
			return found, true, nil
		}},
		{"installer", func() ([]string, bool, error) {
			if err := needMeta(); err != nil {
				return nil, false, err
			}
			if version == nil {
				return nil, false, nil
			}
			var found []string
			applies := false
			for _, file := range []string{"installer.sh", "installer.ps1"} {
				text, ok, err := read(file)
				if err != nil {
					return nil, false, err
				}
				if !ok {
					continue
				}
				applies = true
				m := installerLine.FindStringSubmatch(text)
				has, shown := "", "no version"
				if m != nil {
					has, shown = m[1], m[1]
				}
				if m == nil || (has != versionText && has != "latest") {
					found = append(found, fmt.Sprintf("%s has %s, not %s or latest", file, shown, versionText))
				}
			}
			return found, applies, nil
		}},
		{"tag", func() ([]string, bool, error) {
			if err := needMeta(); err != nil {
				return nil, false, err
			}
			if err := needRepository(); err != nil {
				return nil, false, err
			}
			if version == nil {
				return nil, false, nil
			}
			local, err := Git(dir, []string{"rev-parse", "-q", "--verify", "refs/tags/v" + versionText}, "")
			if err != nil {
				return nil, false, err
			}
			var found []string
			if local.Success {
				found = append(found, fmt.Sprintf("v%s is already tagged here", versionText))
			}
			there, err := originOf()
			if err != nil {
				if len(found) == 0 {
					return nil, false, err
				}
				fail(err)
			} else if there.tag != "" {
				found = append(found, fmt.Sprintf("v%s is already tagged on origin", versionText))
			}
			return found, true, nil
		}},
		{"notes", func() ([]string, bool, error) {
			if err := needMeta(); err != nil {
				return nil, false, err
			}
			notes := member("releaseNotes")
			if err := needRepository(); err != nil {
				return nil, false, err
			}
			if notes == "" {
				return []string{"codemeta.json has no releaseNotes"}, true, nil
			}
			tags, err := Git(dir, []string{"tag", "--list", "v*", "--sort=-v:refname"}, "")
			if err != nil {
				return nil, false, err
			}
			if !tags.Success {
				return nil, false, NoInput("git tag: " + tags.Reason)
			}
			last, _, _ := strings.Cut(tags.Stdout, "\n")
			if last == "" || last == "v"+versionText {
				return nil, true, nil
			}
			then, err := Git(dir, []string{"show", last + ":codemeta.json"}, "")
			if err != nil {
				return nil, false, err
			}
			// A tag without a readable codemeta.json has nothing to compare with.
			if !then.Success {
				return nil, true, nil
			}
			var before struct {
				ReleaseNotes any `json:"releaseNotes"`
			}
			if json.Unmarshal([]byte(then.Stdout), &before) != nil {
				return nil, true, nil
			}
			if s, ok := before.ReleaseNotes.(string); ok && strings.TrimSpace(s) == notes {
				return []string{fmt.Sprintf("releaseNotes are the same as %s's", last)}, true, nil
			}
			return nil, true, nil
		}},
		{"requirements", func() ([]string, bool, error) {
			if err := needMeta(); err != nil {
				return nil, false, err
			}
			sync, err := CodemetaSync(w, []string{name}, false)
			if err != nil {
				return nil, false, err
			}
			for _, n := range sync.Notes {
				if strings.HasPrefix(n, "warning:") {
					warnings = append(warnings, n)
				}
			}
			modules := sync.Data.(CodemetaData).Modules
			var found []string
			for _, m := range modules {
				for _, c := range m.Changes {
					if c.From == "" {
						found = append(found, fmt.Sprintf("%s: %s: %s is not listed", m.Dir, c.Field, c.To))
					} else {
						found = append(found, fmt.Sprintf("%s: %s: %s should be %s", m.Dir, c.Field, c.From, c.To))
					}
				}
			}
			if len(sync.Failures) > 0 {
				for _, f := range sync.Failures {
					fail(f)
				}
				if len(found) == 0 {
					return nil, false, errBlocked
				}
			}
			return found, len(modules) > 0, nil
		}},
		{"go-version", func() ([]string, bool, error) {
			root, ok, err := read("go.mod")
			if err != nil || !ok {
				return nil, false, err
			}
			stated, has := GoDirective(root)
			if !has {
				return []string{"go.mod has no go line"}, true, nil
			}
			want := fullVersion(stated)
			inUse, err := goInUse(dir)
			if err != nil {
				return nil, false, err
			}
			var found []string
			if semver.Compare("v"+want, "v"+inUse) < 0 {
				found = append(found, fmt.Sprintf("go.mod says go %s, the Go in use is %s", want, inUse))
			}
			dirs, err := ModuleDirs(w.Root, name)
			if err != nil {
				return nil, false, err
			}
			for _, below := range dirs[min(1, len(dirs)):] {
				b, err := os.ReadFile(filepath.Join(w.Root, below, "go.mod"))
				if err != nil {
					return nil, false, err
				}
				got, has := GoDirective(string(b))
				if !has || fullVersion(got) != want {
					shown := got
					if !has {
						shown = "nothing"
					}
					found = append(found, fmt.Sprintf("%s/go.mod says go %s, go.mod says %s", below, shown, stated))
				}
			}
			return found, true, nil
		}},
		{"committed", func() ([]string, bool, error) {
			if err := needRepository(); err != nil {
				return nil, false, err
			}
			changed, untracked, err := readStatus(dir)
			if err != nil {
				return nil, false, err
			}
			for _, p := range untracked {
				warnings = append(warnings, fmt.Sprintf("warning: %s: untracked: %s", name, p))
			}
			var found []string
			if len(changed) > 0 {
				found = append(found, "uncommitted changes: "+strings.Join(changed, ", "))
			}
			branch, err := Git(dir, []string{"symbolic-ref", "-q", "--short", "HEAD"}, "")
			if err != nil {
				return nil, false, err
			}
			if !branch.Success {
				return append(found, "HEAD is not on a branch"), true, nil
			}
			on := strings.TrimSpace(branch.Stdout)
			there, err := originOf()
			if err != nil {
				if len(found) == 0 {
					return nil, false, err
				}
				fail(err)
				return found, true, nil
			}
			here, err := Git(dir, []string{"rev-parse", "HEAD"}, "")
			if err != nil {
				return nil, false, err
			}
			switch {
			case !there.url:
				found = append(found, "there is no origin")
			case there.head == "":
				found = append(found, fmt.Sprintf("there is no branch %s on origin", on))
			case there.head != strings.TrimSpace(here.Stdout):
				found = append(found, fmt.Sprintf("HEAD is not the tip of origin/%s: push, or pull first", on))
			}
			return found, true, nil
		}},
	}

	done := []Check{}
	for _, c := range checks {
		found, applies, err := c.run()
		switch {
		case err != nil:
			if !errors.Is(err, errBlocked) {
				fail(err)
			}
			done = append(done, Check{Check: c.name, Result: "error"})
		case !applies:
			done = append(done, Check{Check: c.name, Result: "skipped"})
		case len(found) == 0:
			done = append(done, Check{Check: c.name, Result: "ok"})
		default:
			done = append(done, Check{c.name, "failed", strings.Join(found, "; ")})
		}
	}
	count := func(r CheckResult) (n int) {
		for _, c := range done {
			if c.Result == r {
				n++
			}
		}
		return n
	}
	counts := CheckCounts{len(done), count("failed"), count("skipped"), count("error")}
	rows := []string{}
	for _, c := range done {
		if c.Result == "failed" {
			rows = append(rows, c.Check+"\t"+c.Message)
		}
	}
	status := 0
	if counts.Failed > 0 {
		status = 1
	}
	return Result{
		Text:     Lines(rows),
		Data:     CheckData{name, version, done, counts},
		Failures: failures,
		Notes: append(warnings, fmt.Sprintf("%d checks, %d failed, %d skipped, %d not run",
			counts.Checks, counts.Failed, counts.Skipped, counts.Errors)),
		Status: status,
	}, nil
}
