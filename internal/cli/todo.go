package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/rsdoiel/workerkit"
	"github.com/rsdoiel/workerkit/todo"
	"github.com/rsdoiel/workerkit/todo/github"
)

func init() {
	commands = append(commands,
		Command{Noun: "todo", Verb: "sync", MaxArgs: 0, NoWorkspace: true, NoJSON: true, Run: todoSync},
		Command{Noun: "todo", Verb: "diff", MaxArgs: 0, NoWorkspace: true, NoJSON: true, Run: todoDiff},
		Command{Noun: "todo", Verb: "check", MaxArgs: 0, NoWorkspace: true, NoJSON: true, Run: todoCheck},
	)
}

/** todoFailure gives an error of the todo package or of gh the exit class it
 * has in the workspace convention. Classification is by the errors wrapped,
 * never by message text. An error that is already a Failure is left as it is.
 *
 * Parameters:
 *   err (error) — what the todo package returned, or nil
 *
 * Returns:
 *   error — nil, or a *workerkit.Failure
 *
 * Example:
 *   return workerkit.Result{}, todoFailure(err)
 */
func todoFailure(err error) error {
	if err == nil {
		return nil
	}
	var f *workerkit.Failure
	if errors.As(err, &f) {
		return err
	}
	msg := err.Error()
	var pe *todo.ParseError
	switch {
	case errors.Is(err, github.ErrNotInstalled), errors.Is(err, github.ErrNotAuthenticated),
		errors.Is(err, github.ErrUnreachable), errors.Is(err, github.ErrMissingScope):
		return workerkit.Unavailable(msg)
	case errors.Is(err, github.ErrNoRemote), errors.Is(err, todo.ErrMissing):
		return workerkit.NoInput(msg)
	case errors.Is(err, github.ErrCommand), errors.Is(err, todo.ErrWrite):
		return workerkit.IOFailure(msg)
	case errors.As(err, &pe):
		return workerkit.BadData(msg)
	}
	return err
}

func todoSync(c *Call) (workerkit.Result, error) {
	s := &todo.Syncer{Dir: ".", Client: github.New("."), In: c.Stdin, Out: c.Stdout, Err: c.Stderr}
	_, err := s.Run()
	return workerkit.Result{}, todoFailure(err)
}

func todoDiff(c *Call) (workerkit.Result, error) {
	s := &todo.Syncer{Dir: ".", Client: github.New("."), Out: c.Stdout, Err: c.Stderr, DryRun: true}
	sum, err := s.Run()
	if err != nil {
		return workerkit.Result{}, todoFailure(err)
	}
	d := todo.UnifiedDiff(todo.FileName, todo.FileName+" (after sync)", s.Before, s.After)
	if d == "" && len(s.Actions) == 0 {
		return workerkit.Result{}, nil
	}
	var b strings.Builder
	b.WriteString(d)
	for _, a := range s.Actions {
		fmt.Fprintln(&b, a)
	}
	fmt.Fprintf(&b, "diff: %d added, %d updated, %d checked, %d closed, %d created, %d failed\n",
		sum.Added, sum.Updated, sum.Checked, sum.Closed, sum.Created, sum.Failed)
	// A sync would change something: the answer is no, which is not an error.
	return workerkit.Result{Text: b.String(), Status: 1}, nil
}

func todoCheck(c *Call) (workerkit.Result, error) {
	r, err := todo.Check(".", nil)
	if err != nil {
		return workerkit.Result{}, todoFailure(err)
	}
	return workerkit.Result{Text: r.String()}, nil
}
