package cli

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/rsdoiel/workerkit"
)

func TestEachKeepsOrderAndPrefixesFailures(t *testing.T) {
	names := []string{"b", "a", "c", "d"}
	results := map[string]workerkit.Outcome{
		"b": {Result: "cloned"},
		"a": {Result: "present"},
		"c": {Result: "cloned"},
		"d": {Result: "failed", Failure: workerkit.Unavailable("no route")},
	}
	r := each(names, false, "present", func(i int) (workerkit.Outcome, error) { return results[names[i]], nil })
	if want := "b\tcloned\nc\tcloned\nd\tfailed\n"; r.Text != want {
		t.Errorf("text = %q, want %q", r.Text, want)
	}
	if want := "cloned 2, present 1, failed 1"; len(r.Notes) != 1 || r.Notes[0] != want {
		t.Errorf("notes = %q, want %q", r.Notes, want)
	}
	raw, _ := json.Marshal(r.Data)
	if want := `{"repositories":[{"name":"b","result":"cloned"},{"name":"c","result":"cloned"},{"name":"d","result":"failed"}],"counts":{"cloned":2,"present":1,"failed":1}}`; string(raw) != want {
		t.Errorf("data = %s\nwant   %s", raw, want)
	}
	if len(r.Failures) != 1 || r.Failures[0].Message != "d: no route" || r.Failures[0].Code != 69 {
		t.Errorf("failures = %+v", r.Failures)
	}
}

func TestEachListsQuietResultsWhenNamed(t *testing.T) {
	r := each([]string{"a"}, true, "present", func(int) (workerkit.Outcome, error) {
		return workerkit.Outcome{Result: "present"}, nil
	})
	if r.Text != "a\tpresent\n" {
		t.Errorf("text = %q", r.Text)
	}
}

func TestEachTurnsAnErrorIntoAFailedOutcome(t *testing.T) {
	r := each([]string{"x", "y"}, false, "present", func(i int) (workerkit.Outcome, error) {
		if i == 0 {
			return workerkit.Outcome{}, workerkit.BadData("unsupported URL u")
		}
		return workerkit.Outcome{Result: "cloned"}, nil
	})
	if r.Text != "x\tfailed\ny\tcloned\n" {
		t.Errorf("text = %q", r.Text)
	}
	if len(r.Failures) != 1 || r.Failures[0].Message != "x: unsupported URL u" || r.Failures[0].Code != 65 {
		t.Errorf("failures = %+v", r.Failures)
	}
	// An error nothing classified is internal.
	r = each([]string{"z"}, false, "", func(int) (workerkit.Outcome, error) { return workerkit.Outcome{}, errors.New("boom") })
	if r.Failures[0].Code != 70 {
		t.Errorf("code = %d", r.Failures[0].Code)
	}
}
