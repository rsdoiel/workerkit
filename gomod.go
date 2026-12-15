package workerkit

import (
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/mod/semver"
)

/** Requirement is one module requirement read from a go.mod file.
 *
 * Fields:
 *   Path (string) — the module path
 *   Version (string) — the required version
 *   Indirect (bool) — marked "// indirect"
 *
 * Example:
 *   r := workerkit.Requirement{Path: "github.com/me/fdx", Version: "v1.0.6"}
 */
type Requirement struct {
	Path     string `json:"path"`
	Version  string `json:"version"`
	Indirect bool   `json:"indirect"`
}

/** GoMod holds the parts of a go.mod file this tool needs.
 *
 * Fields:
 *   Module (string) — the module path; empty without a module line
 *   Requires ([]Requirement) — the requirements
 *   Replaced ([]string) — the paths named on the left of replace
 *
 * Example:
 *   m := workerkit.ParseGoMod("module example.com/a\n")
 */
type GoMod struct {
	Module   string
	Requires []Requirement
	Replaced []string
}

var directive = regexp.MustCompile(`^(module|require|replace|exclude|retract|go|toolchain|godebug|tool|ignore)\b\s*(.*)$`)

/** ParseGoMod reads the module path, requirements and replaced module paths
 * from the text of a go.mod file. Both single-line and block forms of
 * require and replace are understood, and a file that is not quite right is
 * read as far as it goes.
 *
 * Parameters:
 *   text (string) — the contents of a go.mod file
 *
 * Returns:
 *   GoMod — module path, requirements, and the paths replaced
 *
 * Example:
 *   m := workerkit.ParseGoMod("module a\n\nrequire b v1.2.3 // indirect\n")
 *   // m.Requires[0] == Requirement{"b", "v1.2.3", true}
 */
func ParseGoMod(text string) GoMod {
	result := GoMod{Requires: []Requirement{}, Replaced: []string{}}
	block := ""
	for _, raw := range strings.Split(text, "\n") {
		comment := ""
		if at := strings.Index(raw, "//"); at >= 0 {
			comment = strings.TrimSpace(raw[at+2:])
			raw = raw[:at]
		}
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if block != "" {
			if line == ")" {
				block = ""
				continue
			}
			result.add(block, line, comment)
			continue
		}
		m := directive.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		keyword, rest := m[1], m[2]
		switch {
		case keyword == "module":
			result.Module = strings.TrimSuffix(strings.TrimPrefix(rest, `"`), `"`)
		case rest == "(":
			block = keyword
		default:
			result.add(keyword, rest, comment)
		}
	}
	return result
}

func (m *GoMod) add(keyword, line, comment string) {
	fields := strings.Fields(line)
	switch {
	case keyword == "require" && len(fields) >= 2:
		indirect := false
		for _, word := range strings.FieldsFunc(comment, func(r rune) bool { return r == ';' || r == ' ' || r == '\t' }) {
			indirect = indirect || word == "indirect"
		}
		m.Requires = append(m.Requires, Requirement{fields[0], fields[1], indirect})
	case keyword == "replace" && len(fields) >= 1:
		m.Replaced = append(m.Replaced, fields[0])
	}
}

/** RepoLocation says where a module's release tags live.
 *
 * Fields:
 *   Repo (string) — the repository path: host, owner and name
 *   TagPrefix (string) — the subdirectory prefix of a nested module's tags, or ""
 *   Major (int) — the major version from a /vN suffix, or 0 when there is none
 *
 * Example:
 *   loc := workerkit.LocateModule("github.com/me/foo/sub/v2")
 */
type RepoLocation struct {
	Repo      string
	TagPrefix string
	Major     int
}

var majorSuffix = regexp.MustCompile(`^v([2-9]|[1-9][0-9]+)$`)

/** LocateModule splits a GitHub-style module path into its repository, the
 * tag prefix of a module in a subdirectory, and the major version suffix.
 *
 * Parameters:
 *   modulePath (string) — a module path such as github.com/me/knowledge/semantic
 *
 * Returns:
 *   RepoLocation — repository path, tag prefix and major version
 *
 * Example:
 *   workerkit.LocateModule("github.com/me/foo/sub/v2")
 *   // RepoLocation{"github.com/me/foo", "sub/", 2}
 */
func LocateModule(modulePath string) RepoLocation {
	parts := strings.Split(modulePath, "/")
	head := parts
	if len(head) > 3 {
		head = parts[:3]
	}
	loc := RepoLocation{Repo: strings.Join(head, "/")}
	var rest []string
	if len(parts) > 3 {
		rest = parts[3:]
	}
	if len(rest) > 0 {
		if m := majorSuffix.FindStringSubmatch(rest[len(rest)-1]); m != nil {
			loc.Major, _ = strconv.Atoi(m[1])
			rest = rest[:len(rest)-1]
		}
	}
	if len(rest) > 0 {
		loc.TagPrefix = strings.Join(rest, "/") + "/"
	}
	return loc
}

// release reports whether v is a full MAJOR.MINOR.PATCH version with a "v"; a
// short form such as v1.2, which semver accepts, is not one.
func release(v string) bool {
	if !semver.IsValid(v) {
		return false
	}
	core := v
	if i := strings.IndexAny(core, "-+"); i >= 0 {
		core = core[:i]
	}
	return strings.Count(core, ".") == 2
}

/** LatestRelease picks the highest release version from a repository's tags
 * for one module. Pre-release tags, tags of other nested modules and tags of
 * other major versions are skipped.
 *
 * Parameters:
 *   tags ([]string) — tag names, without refs/tags/
 *   loc (RepoLocation) — from LocateModule
 *
 * Returns:
 *   string — the latest release, like "v1.0.5"
 *   bool — false when there is none
 *
 * Example:
 *   v, ok := workerkit.LatestRelease([]string{"v1.0.4", "v1.0.5", "v1.1.0-rc1"},
 *       workerkit.LocateModule("github.com/me/fountain")) // "v1.0.5", true
 */
func LatestRelease(tags []string, loc RepoLocation) (string, bool) {
	best := ""
	for _, tag := range tags {
		if !strings.HasPrefix(tag, loc.TagPrefix+"v") {
			continue
		}
		v := tag[len(loc.TagPrefix):]
		if !release(v) || semver.Prerelease(v) != "" {
			continue
		}
		major, _ := strconv.Atoi(strings.TrimPrefix(semver.Major(v), "v"))
		if loc.Major >= 2 && major != loc.Major || loc.Major < 2 && major >= 2 {
			continue
		}
		if best == "" || semver.Compare(v, best) > 0 {
			best = v
		}
	}
	return best, best != ""
}

/** Status is the verdict on one requirement: "current", "ahead", "stale",
 * "unreleased", "replaced" or "unknown".
 *
 * Example:
 *   var s workerkit.Status = "stale"
 */
type Status string

/** Classify compares a required version with the latest release.
 *
 * Parameters:
 *   required (string) — the version in go.mod, a release or a pseudo-version
 *   latest (string) — the latest release; empty when there is none
 *
 * Returns:
 *   Status — current (equal), ahead (newer, unreleased), stale (older),
 *   unreleased (no release exists), or unknown (a version that is not semver)
 *
 * Example:
 *   workerkit.Classify("v0.0.10", "v0.0.11") // "stale"
 */
func Classify(required, latest string) Status {
	if latest == "" {
		return "unreleased"
	}
	r := "v" + strings.TrimPrefix(required, "v")
	if !release(r) {
		return "unknown"
	}
	switch c := semver.Compare(r, latest); {
	case c == 0:
		return "current"
	case c > 0:
		return "ahead"
	}
	return "stale"
}

var goLine = regexp.MustCompile(`(?m)^go[ \t]+(\d\S*)`)

/** GoDirective returns the version on the go line of a go.mod file.
 *
 * Parameters:
 *   text (string) — the contents of a go.mod file
 *
 * Returns:
 *   string — the version, such as "1.27.4"
 *   bool — false without a go line
 *
 * Example:
 *   v, ok := workerkit.GoDirective("module a\n\ngo 1.27.4\n") // "1.27.4", true
 */
func GoDirective(text string) (string, bool) {
	m := goLine.FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	return m[1], true
}
