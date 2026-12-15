// Package fakegh puts a fake gh script first on PATH for tests. The script
// records each call's arguments and standard input and answers from canned
// files, so tests exercise the real os/exec path without GitHub.
package fakegh

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Fake is one installed fake gh.
type Fake struct{ dir string }

/** New installs a fake gh at the front of PATH for the test. For a call such
 * as "issue view 7 ..." the script answers from issue_view_7.{out,err,code,sleep},
 * else issue_view.{...}; with neither it exits 0 and prints nothing.
 *
 * Parameters:
 *   t (*testing.T) — the test; PATH is restored when it ends.
 *
 * Returns:
 *   *Fake — the handle for On, Calls and Stdin.
 *
 * Example:
 *   f := fakegh.New(t)
 *   f.On(t, "issue_list", "[]", "", 0)
 */
func New(t *testing.T) *Fake {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
d="` + dir + `"
printf '%s\037' "$@" >> "$d/calls.log"
printf '\036' >> "$d/calls.log"
cat > "$d/stdin.last"
all=$(cat "$d/all" 2>/dev/null || echo 0); all=$((all+1)); echo $all > "$d/all"
[ -f TODO.md ] && cp TODO.md "$d/todo.$all"
n=$(cat "$d/$1_$2.n" 2>/dev/null || echo 0); n=$((n+1)); echo $n > "$d/$1_$2.n"
for k in "$1_$2#$n" "$1_$2_$3" "$1_$2"; do
  if [ -e "$d/$k.out" ] || [ -e "$d/$k.err" ] || [ -e "$d/$k.code" ]; then
    [ -e "$d/$k.out" ] && cat "$d/$k.out"
    [ -e "$d/$k.err" ] && cat "$d/$k.err" >&2
    [ -e "$d/$k.sleep" ] && sleep "$(cat "$d/$k.sleep")"
    if [ -e "$d/$k.code" ]; then exit "$(cat "$d/$k.code")"; fi
    exit 0
  fi
done
exit 0
`
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return &Fake{dir: dir}
}

/** On sets the canned answer for a key such as "issue_list" or "issue_view_7".
 *
 * Parameters:
 *   t       (*testing.T) — the test.
 *   key     (string)     — the first two or three arguments joined with "_".
 *   out     (string)     — standard output; empty for none.
 *   errText (string)     — standard error; empty for none.
 *   code    (int)        — the exit status.
 *
 * Example:
 *   f.On(t, "issue_view_3", `{"number":3,"title":"t","body":"","state":"CLOSED"}`, "", 0)
 */
func (f *Fake) On(t *testing.T, key, out, errText string, code int) {
	t.Helper()
	w := func(ext, s string) {
		if err := os.WriteFile(filepath.Join(f.dir, key+ext), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out != "" {
		w(".out", out)
	}
	if errText != "" {
		w(".err", errText)
	}
	w(".code", strconv.Itoa(code))
}

/** Sleep makes a key's answer wait that many seconds first.
 *
 * Parameters:
 *   t       (*testing.T) — the test.
 *   key     (string)     — as for On.
 *   seconds (int)        — how long to wait.
 *
 * Example:
 *   f.Sleep(t, "issue_list", 5)
 */
func (f *Fake) Sleep(t *testing.T, key string, seconds int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, key+".sleep"), []byte(strconv.Itoa(seconds)), 0o644); err != nil {
		t.Fatal(err)
	}
}

/** Calls returns the recorded argument lists, in call order.
 *
 * Returns:
 *   [][]string — one slice of arguments per call to gh.
 *
 * Example:
 *   for _, c := range f.Calls(t) { fmt.Println(strings.Join(c, " ")) }
 */
func (f *Fake) Calls(t *testing.T) [][]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.dir, "calls.log"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out [][]string
	for _, rec := range strings.Split(strings.TrimSuffix(string(data), "\x1e"), "\x1e") {
		out = append(out, strings.Split(strings.TrimSuffix(rec, "\x1f"), "\x1f"))
	}
	return out
}

/** TodoAt returns the TODO.md that was in gh's working directory when call
 * number i (0-based, as in Calls) started, or "" if there was none.
 *
 * Parameters:
 *   t (*testing.T) — the test.
 *   i (int)        — the index of the call.
 *
 * Returns:
 *   string — the file's content at that moment.
 *
 * Example:
 *   before := f.TodoAt(t, len(f.Calls(t))-1)
 */
func (f *Fake) TodoAt(t *testing.T, i int) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.dir, "todo."+strconv.Itoa(i+1)))
	if err != nil {
		return ""
	}
	return string(b)
}

// IssueCalls returns the calls whose first word is "issue", as space joined
// lines (a multi-line argument keeps its newlines), which is what most tests
// assert on; the auth calls of a preflight are left out.
func (f *Fake) IssueCalls(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, c := range f.Calls(t) {
		if c[0] == "issue" {
			out = append(out, strings.Join(c, " "))
		}
	}
	return out
}

/** Stdin returns the standard input of the most recent call.
 *
 * Returns:
 *   string — what gh was given on standard input.
 *
 * Example:
 *   body := f.Stdin(t)
 */
func (f *Fake) Stdin(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.dir, "stdin.last"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
