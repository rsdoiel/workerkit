// Package workerkit is the library behind wk, the command that keeps a
// workspace of projects. The command line is in internal/cli.
package workerkit

import (
	"errors"
	"io/fs"
)

/** Failure is an error that knows its exit class and code, per the workspace
 * exit-code convention (CODING.md).
 *
 * Fields:
 *   Message (string) — one line for standard error
 *   Kind (string) — the class name, such as "usage"
 *   Code (int) — the exit code
 *
 * Example:
 *   return workerkit.Negative("no project named x") // exit 1
 */
type Failure struct {
	Message string
	Kind    string
	Code    int
}

// Error returns the message, so a Failure is an error.
func (f *Failure) Error() string { return f.Message }

/** Negative is a command that ran and whose answer is no.
 *
 * Parameters:
 *   message (string) — one line for standard error
 *
 * Returns:
 *   *Failure — class "negative", code 1
 *
 * Example:
 *   return workerkit.Negative("no project named x")
 */
func Negative(message string) *Failure { return &Failure{message, "negative", 1} }

/** Usage is a command line that is wrong.
 *
 * Parameters:
 *   message (string) — one line for standard error
 *
 * Returns:
 *   *Failure — class "usage", code 2
 *
 * Example:
 *   return workerkit.Usage("unknown option -x")
 */
func Usage(message string) *Failure { return &Failure{message, "usage", 2} }

/** BadData is content that was read and is malformed.
 *
 * Parameters:
 *   message (string) — one line for standard error
 *
 * Returns:
 *   *Failure — class "data", code 65
 *
 * Example:
 *   return workerkit.BadData("codemeta.json: bad JSON")
 */
func BadData(message string) *Failure { return &Failure{message, "data", 65} }

/** NoInput is a needed input that is missing.
 *
 * Parameters:
 *   message (string) — one line for standard error
 *
 * Returns:
 *   *Failure — class "no_input", code 66
 *
 * Example:
 *   return workerkit.NoInput("no workspace")
 */
func NoInput(message string) *Failure { return &Failure{message, "no_input", 66} }

/** AsFailure turns any error into a Failure, classing system errors by their
 * sentinels and never by their text.
 *
 * Parameters:
 *   err (error) — the error
 *
 * Returns:
 *   *Failure — the Failure err wraps, or a classified one: no_permission
 *   (77) for a refused access, no_input (66) for a missing file, otherwise
 *   internal (70)
 *
 * Example:
 *   f := workerkit.AsFailure(os.ErrPermission) // f.Code == 77
 */
func AsFailure(err error) *Failure {
	var f *Failure
	if errors.As(err, &f) {
		return f
	}
	switch {
	case errors.Is(err, fs.ErrPermission):
		return &Failure{err.Error(), "no_permission", 77}
	case errors.Is(err, fs.ErrNotExist):
		return NoInput(err.Error())
	}
	return &Failure{err.Error(), "internal", 70}
}

/** BadConfig is a configuration file that is present but wrong.
 *
 * Parameters:
 *   message (string) — one line for standard error
 *
 * Returns:
 *   *Failure — class "config", code 78
 *
 * Example:
 *   return workerkit.BadConfig(`wk.json: it needs "modulePrefix"`)
 */
func BadConfig(message string) *Failure { return &Failure{message, "config", 78} }

/** Unavailable is a needed service or program that cannot be reached.
 *
 * Parameters:
 *   message (string) — one line for standard error
 *
 * Returns:
 *   *Failure — class "unavailable", code 69
 *
 * Example:
 *   return workerkit.Unavailable("git was not found")
 */
func Unavailable(message string) *Failure { return &Failure{message, "unavailable", 69} }

/** IOFailure is a read or write that failed part way.
 *
 * Parameters:
 *   message (string) — one line for standard error
 *
 * Returns:
 *   *Failure — class "io", code 74
 *
 * Example:
 *   return workerkit.IOFailure("write .gitignore: file too large")
 */
func IOFailure(message string) *Failure { return &Failure{message, "io", 74} }

/** CantCreate is output that cannot be created.
 *
 * Parameters:
 *   message (string) — one line for standard error
 *
 * Returns:
 *   *Failure — class "cant_create", code 73
 *
 * Example:
 *   return workerkit.CantCreate("frob/LICENSE exists")
 */
func CantCreate(message string) *Failure { return &Failure{message, "cant_create", 73} }
