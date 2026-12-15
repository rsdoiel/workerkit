// Package cli is the command line of wk: the command table, option parsing
// and output.
package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"

	"github.com/rsdoiel/workerkit"
)

/** Call is what a command is run with.
 *
 * Fields:
 *   Args ([]string) — the words after the noun and verb
 *   Options (map[string]string) — the options given, by long name
 *   Workspace (*workerkit.Workspace) — the workspace found from the current
 *   directory; nil for a command that needs none
 *   Stdin, Stdout, Stderr — the streams, for a command that talks to the
 *   person running it as it goes
 *
 * Example:
 *   c := &Call{Args: []string{"frob"}, Options: map[string]string{}}
 */
type Call struct {
	Args      []string
	Options   map[string]string
	Workspace *workerkit.Workspace
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
}

/** Command is one row of the command table.
 *
 * Fields:
 *   Noun, Verb (string) — the two words that name it
 *   MaxArgs (int) — the most words it takes after them; -1 for any number
 *   Takes ([]string) — the options it accepts besides --help, --version,
 *   --license and --json
 *   NoWorkspace (bool) — it runs in a directory that is no workspace
 *   NoJSON (bool) — it refuses --json
 *   Run (func(*Call) (workerkit.Result, error)) — carries it out
 *
 * Example:
 *   Command{Noun: "project", Verb: "list", MaxArgs: 0, Run: projectList}
 */
type Command struct {
	Noun, Verb string
	MaxArgs    int
	Takes      []string
	// NoWorkspace is for a command that works in the current directory and needs
	// no workspace around it; NoJSON for one that cannot give its output as JSON.
	NoWorkspace, NoJSON bool
	Run                 func(*Call) (workerkit.Result, error)
}

// commands is the command table: usage checks and dispatch come from it. Each
// phase of the port adds its rows.
var commands = []Command{}

// errorObject is a failure as it appears in --json output.
type errorObject struct {
	Error string `json:"error"`
	Class string `json:"class"`
	Code  int    `json:"code"`
}

func objectOf(f *workerkit.Failure) errorObject {
	return errorObject{f.Message, f.Kind, f.Code}
}

/** printJSON writes data as indented JSON, with any errors added to it as
 * "errors". Markup characters are not escaped.
 *
 * Parameters:
 *   w (io.Writer) — where to write
 *   data (any) — a value that marshals to a JSON object
 *   errs ([]errorObject) — failures to add; none leaves data as it is
 *
 * Returns:
 *   error — if data cannot be marshaled
 *
 * Example:
 *   printJSON(os.Stdout, map[string]any{"a": 1}, nil)
 */
func printJSON(w io.Writer, data any, errs []errorObject) error {
	raw, err := marshal(data)
	if err != nil {
		return err
	}
	raw = bytes.TrimSpace(raw)
	if len(errs) > 0 {
		list, err := marshal(errs)
		if err != nil {
			return err
		}
		body := bytes.TrimSpace(raw)
		if len(body) < 2 || body[0] != '{' || body[len(body)-1] != '}' {
			return fmt.Errorf("result data is not a JSON object")
		}
		inner := bytes.TrimSpace(body[1 : len(body)-1])
		var merged bytes.Buffer
		merged.WriteByte('{')
		if len(inner) > 0 {
			merged.Write(inner)
			merged.WriteByte(',')
		}
		merged.WriteString(`"errors":`)
		merged.Write(bytes.TrimSpace(list))
		merged.WriteByte('}')
		raw = merged.Bytes()
	}
	var out bytes.Buffer
	if err := json.Indent(&out, raw, "", "  "); err != nil {
		return err
	}
	out.WriteByte('\n')
	_, err = w.Write(out.Bytes())
	return err
}

func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func dispatch(options map[string]string, words []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	var noun, verb string
	var args []string
	if len(words) > 0 {
		noun = words[0]
	}
	if len(words) > 1 {
		verb = words[1]
		args = words[2:]
	}
	switch {
	case has(options, "help"):
		if _, ok := topics[noun]; !ok {
			noun = ""
		}
		return 0, help(stdout, noun)
	case has(options, "version"):
		fmt.Fprintln(stdout, versionLine())
		return 0, nil
	case has(options, "license"):
		fmt.Fprint(stdout, workerkit.LicenseText)
		return 0, nil
	case len(words) == 0:
		return 0, workerkit.Usage("expected a command; see wk help")
	case noun == "help":
		if len(words) > 2 {
			return 0, workerkit.Usage("help takes at most one TOPIC")
		}
		return 0, help(stdout, verb)
	case noun == "version" || noun == "license":
		return 0, plain(noun, words[1:], options, stdout)
	}
	known := false
	for _, c := range commands {
		known = known || c.Noun == noun
	}
	if !known {
		return 0, workerkit.Usage("unknown command " + noun)
	}
	if len(words) == 1 {
		return 0, workerkit.Usage(fmt.Sprintf("%s needs a verb; see wk help %s", noun, noun))
	}
	var command *Command
	for i := range commands {
		if commands[i].Noun == noun && commands[i].Verb == verb {
			command = &commands[i]
		}
	}
	if command == nil {
		return 0, workerkit.Usage(fmt.Sprintf("unknown command %s %s", noun, verb))
	}
	if command.MaxArgs >= 0 && len(args) > command.MaxArgs {
		return 0, workerkit.Usage(fmt.Sprintf("too many arguments for %s %s", noun, verb))
	}
	if has(options, "json") && command.NoJSON {
		return 0, workerkit.Usage(fmt.Sprintf("--json does not apply to %s %s", noun, verb))
	}
	for name := range options {
		if name != "json" && !contains(command.Takes, name) {
			return 0, workerkit.Usage(fmt.Sprintf("--%s does not apply to %s %s", name, noun, verb))
		}
	}
	var w *workerkit.Workspace
	if !command.NoWorkspace {
		dir, err := cwd()
		if err != nil {
			return 0, err
		}
		if w, err = workerkit.FindWorkspace(dir); err != nil {
			return 0, err
		}
	}
	result, err := command.Run(&Call{Args: args, Options: options, Workspace: w, Stdin: stdin, Stdout: stdout, Stderr: stderr})
	if err != nil {
		return 0, err
	}
	var errs []errorObject
	for _, f := range result.Failures {
		errs = append(errs, objectOf(f))
	}
	if has(options, "json") {
		if err := printJSON(stdout, result.Data, errs); err != nil {
			return 0, err
		}
	} else {
		io.WriteString(stdout, result.Text)
	}
	for _, f := range result.Failures {
		fmt.Fprintf(stderr, "wk: %s\n", f.Message)
	}
	for _, note := range result.Notes {
		if note != "" {
			fmt.Fprintf(stderr, "wk: %s\n", note)
		}
	}
	if len(result.Failures) > 0 {
		return result.Failures[0].Code, nil
	}
	return result.Status, nil
}

func has(options map[string]string, name string) bool {
	_, ok := options[name]
	return ok
}

func trimEnd(s string) string {
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\n') {
		s = s[:len(s)-1]
	}
	return s
}

/** Run executes one command line and returns the exit code.
 *
 * Parameters:
 *   args ([]string) — the command-line arguments, without the program name
 *   stdin (io.Reader) — where answers to a command's questions come from
 *   stdout, stderr (io.Writer) — where output and diagnostics go
 *
 * Returns:
 *   int — the exit code; see EXIT STATUS in the help
 *
 * Example:
 *   code := cli.Run([]string{"project", "list"}, os.Stdin, os.Stdout, os.Stderr)
 */
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	jsonMode := false
	options, words, err := parseArgs(args)
	if err == nil {
		jsonMode = has(options, "json")
		var code int
		code, err = dispatch(options, words, stdin, stdout, stderr)
		if err == nil {
			return code
		}
	}
	f := workerkit.AsFailure(err)
	if jsonMode {
		raw, _ := marshal(objectOf(f))
		stdout.Write(raw)
	}
	fmt.Fprintf(stderr, "wk: %s\n", f.Message)
	return f.Code
}

/** plain carries out the verbs version and license, which print the same text
 * as the options of those names.
 *
 * Parameters:
 *   verb (string) — "version" or "license"
 *   args ([]string) — the words after the verb; there must be none
 *   options (map[string]string) — the options given; none apply
 *   stdout (io.Writer) — where the text goes
 *
 * Returns:
 *   error — a usage Failure for an argument or an option
 *
 * Example:
 *   plain("version", nil, map[string]string{}, os.Stdout)
 */
func plain(verb string, args []string, options map[string]string, stdout io.Writer) error {
	if len(args) > 0 {
		return workerkit.Usage(verb + " takes no arguments")
	}
	for name := range options {
		return workerkit.Usage(fmt.Sprintf("--%s does not apply to %s", name, verb))
	}
	if verb == "version" {
		fmt.Fprintln(stdout, versionLine())
	} else {
		fmt.Fprint(stdout, workerkit.LicenseText)
	}
	return nil
}

func versionLine() string {
	return trimEnd(fmt.Sprintf("wk %s %s %s", workerkit.Version, workerkit.ReleaseDate, workerkit.ReleaseHash))
}

func itoa(n int) string { return strconv.Itoa(n) }
