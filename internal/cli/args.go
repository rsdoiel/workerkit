package cli

import (
	"fmt"
	"strings"

	"github.com/rsdoiel/workerkit"
)

// longOptions are the options that take no value; the first letter of each is
// its short form.
var longOptions = []string{"help", "version", "license", "json", "write"}

// valueOptions are the long options followed by a value, as the next word or
// after "=". They have no short form.
var valueOptions = []string{"description", "section"}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

/** parseArgs separates options, which may appear anywhere, from words.
 *
 * Parameters:
 *   args ([]string) — the command-line arguments
 *
 * Returns:
 *   map[string]string — the options by long name, "" for those that take no
 *   value
 *   []string — the other words
 *   error — a usage Failure for an unknown option or a missing value
 *
 * Example:
 *   opts, words, err := parseArgs([]string{"repo", "-j", "status"})
 *   // opts has "json"; words is ["repo", "status"]
 */
func parseArgs(args []string) (map[string]string, []string, error) {
	options := map[string]string{}
	var words []string
	unknown := func(given string) error {
		return workerkit.Usage("unknown option " + given)
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case strings.HasPrefix(a, "--"):
			name, value, hasValue := strings.Cut(a[2:], "=")
			switch {
			case contains(valueOptions, name):
				if !hasValue {
					i++
					if i >= len(args) {
						return nil, nil, workerkit.Usage(fmt.Sprintf("--%s needs a value", name))
					}
					value = args[i]
				}
				options[name] = value
			case contains(longOptions, name) && !hasValue:
				options[name] = ""
			default:
				return nil, nil, unknown(a)
			}
		case strings.HasPrefix(a, "-") && len(a) > 1:
			for _, c := range a[1:] {
				found := ""
				for _, o := range longOptions {
					if rune(o[0]) == c {
						found = o
						break
					}
				}
				if found == "" {
					return nil, nil, unknown("-" + string(c))
				}
				options[found] = ""
			}
		default:
			words = append(words, a)
		}
	}
	return options, words, nil
}
