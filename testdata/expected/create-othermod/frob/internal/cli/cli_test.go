package cli

import (
	"bytes"
	"strings"
	"testing"

	project "example.net/other/frob"
)

func TestRun(t *testing.T) {
	for _, c := range []struct {
		args           []string
		code           int
		stdout, stderr string
	}{
		{[]string{"--version"}, exitOK, project.Version, ""},
		{[]string{"--help"}, exitOK, "# SYNOPSIS", ""},
		{[]string{"-l"}, exitOK, project.LicenseText, ""},
		{[]string{"-vh"}, exitOK, "# SYNOPSIS", ""},
		{[]string{"--bogus"}, exitUsage, "", "frob: unknown option --bogus"},
		{[]string{"-hx"}, exitUsage, "", "frob: unknown option -x"},
		{[]string{"extra"}, exitUsage, "", "frob: unexpected argument extra"},
		{nil, exitUsage, "", "frob: nothing to do"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(c.args, &stdout, &stderr); code != c.code {
			t.Errorf("%v: exit %d, want %d", c.args, code, c.code)
		}
		if !strings.Contains(stdout.String(), c.stdout) {
			t.Errorf("%v: stdout %q", c.args, stdout.String())
		}
		if !strings.Contains(stderr.String(), c.stderr) {
			t.Errorf("%v: stderr %q", c.args, stderr.String())
		}
	}
}
