package cli

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		opts  map[string]string
		words []string
		fail  string
	}{
		{"words only", []string{"repo", "status"}, map[string]string{}, []string{"repo", "status"}, ""},
		{"short anywhere", []string{"repo", "-j", "status"}, map[string]string{"json": ""}, []string{"repo", "status"}, ""},
		{"clustered", []string{"-jw"}, map[string]string{"json": "", "write": ""}, nil, ""},
		{"long", []string{"--json", "--write"}, map[string]string{"json": "", "write": ""}, nil, ""},
		{"value after word", []string{"--description", "a b", "x"}, map[string]string{"description": "a b"}, []string{"x"}, ""},
		{"value after equals", []string{"--section=Tools"}, map[string]string{"section": "Tools"}, nil, ""},
		{"lone dash is a word", []string{"-"}, map[string]string{}, []string{"-"}, ""},
		{"unknown long", []string{"--frob"}, nil, nil, "unknown option --frob"},
		{"unknown short", []string{"-x"}, nil, nil, "unknown option -x"},
		{"value on a flag", []string{"--json=1"}, nil, nil, "unknown option --json=1"},
		{"bare double dash", []string{"--"}, nil, nil, "unknown option --"},
		{"missing value", []string{"--description"}, nil, nil, "--description needs a value"},
	}
	for _, c := range cases {
		opts, words, err := parseArgs(c.args)
		if c.fail != "" {
			if err == nil || err.Error() != c.fail {
				t.Errorf("%s: err = %v, want %q", c.name, err, c.fail)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if !reflect.DeepEqual(opts, c.opts) {
			t.Errorf("%s: options = %v, want %v", c.name, opts, c.opts)
		}
		if len(words) != len(c.words) || (len(words) > 0 && !reflect.DeepEqual(words, c.words)) {
			t.Errorf("%s: words = %v, want %v", c.name, words, c.words)
		}
	}
}

func run(args ...string) (int, string, string) {
	var out, errs bytes.Buffer
	code := Run(args, strings.NewReader(""), &out, &errs)
	return code, out.String(), errs.String()
}

func TestRunVersionAndLicense(t *testing.T) {
	code, out, _ := run("--version")
	if code != 0 || !strings.HasPrefix(out, "wk ") {
		t.Errorf("--version: %d %q", code, out)
	}
	code, out, _ = run("-l")
	if code != 0 || !strings.Contains(out, "GNU AFFERO") {
		t.Errorf("--license: %d %q", code, out)
	}
}

func TestRunUsageErrors(t *testing.T) {
	cases := []struct {
		args []string
		code int
		msg  string
	}{
		{nil, 2, "wk: expected a command; see wk help\n"},
		{[]string{"frob"}, 2, "wk: unknown command frob\n"},
		{[]string{"--frob"}, 2, "wk: unknown option --frob\n"},
		{[]string{"help", "a", "b"}, 2, "wk: help takes at most one TOPIC\n"},
	}
	for _, c := range cases {
		code, out, errs := run(c.args...)
		if code != c.code || out != "" || errs != c.msg {
			t.Errorf("%v: %d %q %q", c.args, code, out, errs)
		}
	}
}

func TestRunJSONFailure(t *testing.T) {
	code, out, errs := run("--json", "frob")
	want := `{"error":"unknown command frob","class":"usage","code":2}` + "\n"
	if code != 2 || out != want || errs != "wk: unknown command frob\n" {
		t.Errorf("got %d %q %q", code, out, errs)
	}
	// Options that do not parse leave the mode unknown: plain text.
	code, out, _ = run("--json", "--frob")
	if code != 2 || out != "" {
		t.Errorf("unparsed options: %d %q", code, out)
	}
}

func TestPrintJSON(t *testing.T) {
	var out bytes.Buffer
	if err := printJSON(&out, map[string]any{"a": []string{}}, nil); err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"a\": []\n}\n"; out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
	out.Reset()
	errs := []errorObject{{Error: "x <y>", Class: "usage", Code: 2}}
	if err := printJSON(&out, map[string]any{"a": 1}, errs); err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"a\": 1,\n  \"errors\": [\n    {\n      \"error\": \"x <y>\",\n      \"class\": \"usage\",\n      \"code\": 2\n    }\n  ]\n}\n"
	if out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
}
