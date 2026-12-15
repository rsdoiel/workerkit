package workerkit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Change is one difference between go.mod and codemeta.json.
type Change struct {
	Field string `json:"field"` // "softwareRequirements" or "programmingLanguage"
	Kind  string `json:"kind"`  // "add" or "update"
	Name  string `json:"name"`
	From  string `json:"from,omitempty"`
	To    string `json:"to"`
}

/** SyncResult is what SyncCodemeta found.
 *
 * Fields:
 *   Changes ([]Change) — the differences, never nil
 *   Warnings ([]string) — things worth saying that are not differences
 *   Updates (map[string]json.RawMessage) — the new value of each member that
 *   changed, by member name
 *
 * Example:
 *   r, err := workerkit.SyncCodemeta(meta, goModText, "github.com/me/")
 */
type SyncResult struct {
	Changes  []Change
	Warnings []string
	Updates  map[string]json.RawMessage
}

var versionAt = regexp.MustCompile(`^(\s*>=\s*)v?(\d[\w.+-]*)`)
var anyVersion = regexp.MustCompile(`(>=\s*v?)(\d[\w.+-]*)`)
var openOrEnd = regexp.MustCompile(`^\s*(\(|$)`)

// wholeName reports whether entry starts with name, as a word of its own: what
// follows is white space, ">" or the end.
func wholeName(entry, name string) bool {
	if !strings.HasPrefix(entry, name) {
		return false
	}
	rest := entry[len(name):]
	if rest == "" || rest[0] == '>' {
		return true
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return unicode.IsSpace(r)
}

/** rewrite returns an entry for name brought to ver, the entry itself when it
 * already agrees, ok false with no entry when it is about name but has no
 * version that can be changed safely, or about false when the entry is about
 * something else.
 *
 * An entry is about name when it starts with it, or, for a module path, when
 * it names the path in parentheses, as in "kb (github.com/x/y) >= 1.0.0".
 */
func rewrite(entry, name, ver string) (next string, about, ok bool) {
	if wholeName(entry, name) {
		rest := entry[len(name):]
		if m := versionAt.FindStringSubmatch(rest); m != nil {
			if m[2] == ver {
				return entry, true, true
			}
			return fmt.Sprintf("%s >= %s%s", name, ver, rest[len(m[0]):]), true, true
		}
		if openOrEnd.MatchString(rest) {
			return fmt.Sprintf("%s >= %s%s", name, ver, strings.TrimRightFunc(rest, unicode.IsSpace)), true, true
		}
		return "", true, false
	}
	if !strings.Contains(name, "/") {
		return "", false, false
	}
	named := regexp.MustCompile(`\(\s*` + regexp.QuoteMeta(name) + `\s*\)`).FindStringIndex(entry)
	if named == nil {
		return "", false, false
	}
	head, rest := entry[:named[1]], entry[named[1]:]
	loc := anyVersion.FindStringSubmatchIndex(rest)
	if loc == nil {
		return "", true, false
	}
	return head + rest[:loc[4]] + ver + rest[loc[5]:], true, true
}

// namedModule returns the module path an entry names under prefix.
func namedModule(entry, prefix string) (string, bool) {
	q := regexp.QuoteMeta(prefix)
	if m := regexp.MustCompile(`^(` + q + `[\w./~-]+)`).FindStringSubmatch(entry); m != nil {
		return m[1], true
	}
	if m := regexp.MustCompile(`\(\s*(` + q + `[\w./~-]+)\s*\)`).FindStringSubmatch(entry); m != nil {
		return m[1], true
	}
	return "", false
}

var goEntry = regexp.MustCompile(`^Go(\s|>|$)`)
var goBound = regexp.MustCompile(`^Go\s*>=`)

// stringItem reads a list item that is a JSON string.
func stringItem(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var s string
	return s, json.Unmarshal(raw, &s) == nil
}

func stringRaw(s string) json.RawMessage {
	b, _ := marshalNoEscape(s)
	return bytes.TrimSpace(b)
}

func marshalNoEscape(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(v)
	return b.Bytes(), err
}

/** SyncCodemeta compares a codemeta object with a go.mod file. The Go version
 * and each direct requirement under prefix belong in softwareRequirements and
 * are updated or added. An indirect requirement is updated when it is already
 * listed and never added. Nothing is removed. A "Go >= x" entry in
 * programmingLanguage is updated too.
 *
 * Parameters:
 *   meta (map[string]json.RawMessage) — the members of codemeta.json, not
 *   modified; list items that are not text are kept exactly as written
 *   goModText (string) — the contents of go.mod
 *   prefix (string) — module prefix of the author's modules, ending in "/"
 *
 * Returns:
 *   SyncResult — the changes, warnings, and new values of changed members
 *   error — when softwareRequirements is present and is not a list
 *
 * Example:
 *   r, err := workerkit.SyncCodemeta(meta, "module github.com/me/a\ngo 1.27.4\n", "github.com/me/")
 */
func SyncCodemeta(meta map[string]json.RawMessage, goModText, prefix string) (SyncResult, error) {
	var list []json.RawMessage
	if raw := meta["softwareRequirements"]; len(raw) > 0 && string(bytes.TrimSpace(raw)) != "null" {
		if err := json.Unmarshal(raw, &list); err != nil {
			return SyncResult{}, errors.New("softwareRequirements is not a list")
		}
	}
	result := SyncResult{Changes: []Change{}, Warnings: []string{}, Updates: map[string]json.RawMessage{}}
	mod := ParseGoMod(goModText)
	goVersion, hasGo := GoDirective(goModText)

	type want struct {
		name, version string
		add           bool
	}
	var wants []want
	if hasGo {
		wants = append(wants, want{"Go", goVersion, true})
	}
	for _, r := range mod.Requires {
		if !strings.HasPrefix(r.Path, prefix) {
			continue
		}
		replaced := false
		for _, p := range mod.Replaced {
			replaced = replaced || p == r.Path
		}
		if replaced {
			result.Warnings = append(result.Warnings, r.Path+" is replaced in go.mod, not checked")
			continue
		}
		v := strings.TrimSuffix(strings.TrimPrefix(r.Version, "v"), "+incompatible")
		wants = append(wants, want{r.Path, v, !r.Indirect})
	}

	// Update what is listed, in the order it is listed.
	found := map[string]bool{}
	for i, item := range list {
		entry, isText := stringItem(item)
		if !isText {
			continue
		}
		for _, w := range wants {
			next, about, ok := rewrite(entry, w.name, w.version)
			if !about {
				continue
			}
			found[w.name] = true
			if !ok {
				result.Warnings = append(result.Warnings,
					fmt.Sprintf("cannot set the version of %q (go.mod has %s)", entry, w.version))
			} else if next != entry {
				list[i] = stringRaw(next)
				result.Changes = append(result.Changes, Change{"softwareRequirements", "update", w.name, entry, next})
			}
			break
		}
		if path, ok := namedModule(entry, prefix); ok {
			required := false
			for _, r := range mod.Requires {
				required = required || r.Path == path
			}
			if !required {
				result.Warnings = append(result.Warnings, fmt.Sprintf("%q is listed but go.mod does not require it", entry))
			}
		}
	}

	// Add what is missing: Go first, modules after the last of the author's.
	for _, w := range wants {
		if !w.add || found[w.name] {
			continue
		}
		to := w.name + " >= " + w.version
		if w.name == "Go" {
			list = append([]json.RawMessage{stringRaw(to)}, list...)
		} else {
			at := -1
			for i, item := range list {
				if e, isText := stringItem(item); isText {
					if _, named := namedModule(e, prefix); named || goEntry.MatchString(e) {
						at = i
					}
				}
			}
			if at < 0 {
				at = len(list)
			} else {
				at++
			}
			list = append(list[:at], append([]json.RawMessage{stringRaw(to)}, list[at:]...)...)
		}
		result.Changes = append(result.Changes, Change{"softwareRequirements", "add", w.name, "", to})
	}
	if len(result.Changes) > 0 {
		raw, err := marshalNoEscape(list)
		if err != nil {
			return result, err
		}
		result.Updates["softwareRequirements"] = bytes.TrimSpace(raw)
	}

	// programmingLanguage: only a Go entry that already states a version.
	lang := bytes.TrimSpace(meta["programmingLanguage"])
	if hasGo && len(lang) > 0 && (lang[0] == '"' || lang[0] == '[') {
		before := len(result.Changes)
		bump := func(item json.RawMessage) json.RawMessage {
			e, isText := stringItem(item)
			if !isText || !goBound.MatchString(e) {
				return item
			}
			next, _, ok := rewrite(e, "Go", goVersion)
			if !ok || next == e {
				return item
			}
			result.Changes = append(result.Changes, Change{"programmingLanguage", "update", "Go", e, next})
			return stringRaw(next)
		}
		var out json.RawMessage
		if lang[0] == '[' {
			var items []json.RawMessage
			if err := json.Unmarshal(lang, &items); err != nil {
				return result, err
			}
			for i := range items {
				items[i] = bump(items[i])
			}
			raw, _ := marshalNoEscape(items)
			out = bytes.TrimSpace(raw)
		} else {
			out = bump(lang)
		}
		if len(result.Changes) > before {
			result.Updates["programmingLanguage"] = out
		}
	}
	return result, nil
}

// skipString returns the index just past the JSON string starting at i.
func skipString(text string, i int) int {
	for i++; text[i] != '"'; i++ {
		if text[i] == '\\' {
			i++
		}
	}
	return i + 1
}

var colonAfter = regexp.MustCompile(`^\s*:\s*`)

// memberSpan finds the value of a top-level member of a valid JSON object. As
// json.Unmarshal does, the last of repeated members wins.
func memberSpan(text, key string) (span [2]int, found bool) {
	depth, start := 0, -1
	closeAt := func(end int) {
		span = [2]int{start, start + len(strings.TrimRightFunc(text[start:end], unicode.IsSpace))}
		found = true
		start = -1
	}
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '"':
			end := skipString(text, i)
			colon := colonAfter.FindString(text[end:])
			var name string
			if depth == 1 && colon != "" && json.Unmarshal([]byte(text[i:end]), &name) == nil && name == key {
				start = end + len(colon)
				i = start - 1
			} else {
				i = end - 1
			}
		case c == '{' || c == '[':
			depth++
		case c == '}' || c == ']':
			if depth == 1 && start >= 0 {
				closeAt(i)
			}
			depth--
		case c == ',' && depth == 1 && start >= 0:
			closeAt(i)
		}
	}
	return span, found
}

/** ReplaceMember sets one top-level member in the text of a JSON object,
 * leaving every other byte alone. A missing member is appended. The new value
 * is indented two spaces per level, as cmt writes codemeta.json.
 *
 * Parameters:
 *   text (string) — a valid JSON object
 *   key (string) — the member name
 *   value (any) — its new value; a json.RawMessage is written as it is, indented
 *
 * Returns:
 *   string — the new text
 *   error — if value cannot be marshaled
 *
 * Example:
 *   s, err := workerkit.ReplaceMember("{\n  \"a\": 1\n}\n", "a", 2) // "{\n  \"a\": 2\n}\n"
 */
func ReplaceMember(text, key string, value any) (string, error) {
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return "", err
	}
	encoded := strings.ReplaceAll(strings.TrimSuffix(buf.String(), "\n"), "\n", eol+"  ")
	if span, ok := memberSpan(text, key); ok {
		return text[:span[0]] + encoded + text[span[1]:], nil
	}
	end := strings.LastIndex(text, "}")
	head := strings.TrimRightFunc(text[:end], unicode.IsSpace)
	comma := ","
	if strings.HasSuffix(head, "{") {
		comma = ""
	}
	return fmt.Sprintf("%s%s%s  %s: %s%s%s", head, comma, eol, string(stringRaw(key)), encoded, eol, text[end:]), nil
}

// generated are the files cmt generates from codemeta.json.
var generated = []string{"version.go", "version.ts", "about.md", "CITATION.cff"}

// CodemetaReport is one module's part of a codemeta sync.
type CodemetaReport struct {
	Dir     string   `json:"dir"`
	Module  string   `json:"module"`
	Changes []Change `json:"changes"`
	Written bool     `json:"written"`
}

// CodemetaCounts is the tally of a codemeta sync.
type CodemetaCounts struct {
	Modules int `json:"modules"`
	Changes int `json:"changes"`
	Written int `json:"written"`
}

// CodemetaData is what a codemeta sync reports with --json.
type CodemetaData struct {
	Modules []CodemetaReport `json:"modules"`
	Counts  CodemetaCounts   `json:"counts"`
}

func syncModule(w *Workspace, m Module, prefix string, write bool, notes *[]string) (CodemetaReport, error) {
	shown := m.Dir + "/codemeta.json"
	path := filepath.Join(w.Root, shown)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return CodemetaReport{}, NoInput(shown + ": not found")
	}
	if err != nil {
		return CodemetaReport{}, err
	}
	text := string(b)
	var doc any
	if err := json.Unmarshal(b, &doc); err != nil {
		return CodemetaReport{}, BadData(fmt.Sprintf("%s: %s", shown, jsonError(err)))
	}
	if _, isObject := doc.(map[string]any); !isObject {
		return CodemetaReport{}, BadData(shown + ": not a JSON object")
	}
	var meta map[string]json.RawMessage
	if err := json.Unmarshal(b, &meta); err != nil {
		return CodemetaReport{}, BadData(fmt.Sprintf("%s: %s", shown, jsonError(err)))
	}
	result, err := SyncCodemeta(meta, m.Text, prefix)
	if err != nil {
		return CodemetaReport{}, BadData(fmt.Sprintf("%s: %s", shown, err))
	}
	for _, warning := range result.Warnings {
		*notes = append(*notes, fmt.Sprintf("warning: %s: %s", m.Dir, warning))
	}
	report := CodemetaReport{Dir: m.Dir, Module: m.Mod.Module, Changes: result.Changes}
	if !write || len(result.Changes) == 0 {
		return report, nil
	}
	for _, key := range []string{"softwareRequirements", "programmingLanguage"} {
		if value, ok := result.Updates[key]; ok {
			if text, err = ReplaceMember(text, key, value); err != nil {
				return report, err
			}
		}
	}
	if err := ReplaceFile(path, text); err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return report, err
		}
		return report, IOFailure(fmt.Sprintf("%s: %s", shown, err))
	}
	report.Written = true
	var present []string
	for _, name := range generated {
		if ok, err := Exists(filepath.Join(w.Root, m.Dir, name)); err != nil {
			return report, err
		} else if ok {
			present = append(present, name)
		}
	}
	if len(present) > 0 {
		*notes = append(*notes, fmt.Sprintf("next: cd %s && cmt codemeta.json %s", m.Dir, strings.Join(present, " ")))
	}
	return report, nil
}

/** CodemetaSync runs wk codemeta sync.
 *
 * Parameters:
 *   w (*Workspace) — the workspace
 *   names ([]string) — projects to check; none means every cloned project
 *   write (bool) — whether to update codemeta.json
 *
 * Returns:
 *   Result — Status 1 when something is out of step and not written. A missing
 *   codemeta.json fails only at the root of a project asked for by name, and
 *   is otherwise a warning.
 *   error — for a name that is not listed or cloned, or a missing or damaged
 *   wk.json
 *
 * Example:
 *   r, err := workerkit.CodemetaSync(w, []string{"alpha"}, false)
 */
func CodemetaSync(w *Workspace, names []string, write bool) (Result, error) {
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
	notes := []string{}
	reports := []CodemetaReport{}
	for _, m := range FindModules(w, projects, prefix, &failures) {
		required := len(names) > 0 && m.Dir == m.Project
		if !required {
			if ok, err := Exists(filepath.Join(w.Root, m.Dir, "codemeta.json")); err != nil {
				failures = append(failures, AsFailure(err))
				continue
			} else if !ok {
				notes = append(notes, fmt.Sprintf("warning: %s: no codemeta.json", m.Dir))
				continue
			}
		}
		report, err := syncModule(w, m, prefix, write, &notes)
		if err != nil {
			failures = append(failures, AsFailure(err))
			continue
		}
		reports = append(reports, report)
	}
	counts := CodemetaCounts{Modules: len(reports)}
	rows := []string{}
	for _, r := range reports {
		counts.Changes += len(r.Changes)
		if r.Written {
			counts.Written++
		}
		for _, c := range r.Changes {
			rows = append(rows, strings.Join([]string{r.Dir, c.Kind, c.Field, Dash(c.From), c.To}, "\t"))
		}
	}
	status := 0
	if !write && counts.Changes > 0 {
		status = 1
	}
	return Result{
		Text:     Lines(rows),
		Data:     CodemetaData{reports, counts},
		Failures: failures,
		Notes:    append(notes, fmt.Sprintf("%d modules, %d differences, %d files written", counts.Modules, counts.Changes, counts.Written)),
		Status:   status,
	}, nil
}
