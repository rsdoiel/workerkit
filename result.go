package workerkit

import "strings"

/** Result is what a command hands back to be printed.
 *
 * Fields:
 *   Text (string) — standard output in plain mode
 *   Data (any) — standard output in --json mode, a struct or map that
 *   marshals to a JSON object
 *   Failures ([]*Failure) — what went wrong, the first deciding the exit code
 *   Notes ([]string) — lines for standard error that are not failures
 *   Status (int) — the exit code when nothing failed; 0 if unset
 *
 * Example:
 *   r := workerkit.Result{Text: "a\n", Data: map[string]any{"projects": []string{"a"}}}
 */
type Result struct {
	Text     string
	Data     any
	Failures []*Failure
	Notes    []string
	Status   int
}

/** Lines ends each row with a newline.
 *
 * Parameters:
 *   rows ([]string) — the lines
 *
 * Returns:
 *   string — the rows joined, each followed by a newline
 *
 * Example:
 *   workerkit.Lines([]string{"a", "b"}) // "a\nb\n"
 */
func Lines(rows []string) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(r)
		b.WriteByte('\n')
	}
	return b.String()
}

/** Dash writes an absent value as "-".
 *
 * Parameters:
 *   v (string) — the value
 *
 * Returns:
 *   string — v, or "-" when v is empty
 *
 * Example:
 *   workerkit.Dash("") // "-"
 */
func Dash(v string) string {
	if v == "" {
		return "-"
	}
	return v
}
