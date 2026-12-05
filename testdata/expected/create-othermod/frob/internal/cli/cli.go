// Package cli is the command line of frob.
package cli

import (
	"fmt"
	"io"
	"strings"

	project "example.net/other/frob"
)

// Exit codes follow the workspace convention.
const (
	exitOK           = 0  // success
	exitNegative     = 1  // ran correctly, the answer is no
	exitUsage        = 2  // bad command line, nothing attempted
	exitData         = 65 // content read is wrong
	exitNoInput      = 66 // a named input is missing or unreadable
	exitUnavailable  = 69 // a needed service cannot be reached
	exitInternal     = 70 // a bug, or an error nothing classified
	exitCantCreate   = 73 // output cannot be created
	exitIO           = 74 // a read or write failed part way
	exitTempFail     = 75 // retrying later may succeed
	exitNoPermission = 77 // the system refused access
	exitConfig       = 78 // a configuration file is wrong
)

const name = "frob"

const description = "A thing that frobs."

const helpText = `%{app_name}(1) user manual | version {version} {release_hash}
% {release_date}

# NAME

{app_name}

# SYNOPSIS

{app_name} [OPTIONS]

# DESCRIPTION

{description}

# OPTIONS

-h, --help
: display help

-v, --version
: display the version

-l, --license
: display the license

# EXIT STATUS

0
: success

2
: bad command line
`

/** Run carries out one command line.
 *
 * Parameters:
 *   args ([]string) — the arguments, without the program name
 *   stdout (io.Writer) — where results go
 *   stderr (io.Writer) — where errors go
 *
 * Returns:
 *   int — the exit code
 *
 * Example:
 *   code := cli.Run([]string{"--version"}, os.Stdout, os.Stderr)
 */
func Run(args []string, stdout, stderr io.Writer) int {
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, name+": "+format+"\n", a...)
		return exitUsage
	}
	long := map[string]rune{"--help": 'h', "--version": 'v', "--license": 'l'}
	set := map[rune]bool{}
	for _, arg := range args {
		switch {
		case long[arg] != 0:
			set[long[arg]] = true
		case len(arg) > 1 && arg[0] == '-' && arg[1] != '-':
			for _, c := range arg[1:] {
				if !strings.ContainsRune("hvl", c) {
					return fail("unknown option -%c", c)
				}
				set[c] = true
			}
		case strings.HasPrefix(arg, "-"):
			return fail("unknown option %s", arg)
		default:
			return fail("unexpected argument %s", arg)
		}
	}
	switch {
	case set['h']:
		text := project.FmtHelp(helpText, name, project.Version, project.ReleaseDate, project.ReleaseHash)
		fmt.Fprint(stdout, strings.Replace(text, "{description}", description, 1))
	case set['v']:
		fmt.Fprintln(stdout, strings.TrimSpace(name+" "+project.Version+" "+project.ReleaseDate+" "+project.ReleaseHash))
	case set['l']:
		fmt.Fprint(stdout, project.LicenseText)
	default:
		return fail("nothing to do; see %s --help", name)
	}
	return exitOK
}
