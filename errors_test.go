package workerkit

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"testing"
)

func TestFailureClasses(t *testing.T) {
	cases := []struct {
		f    *Failure
		kind string
		code int
	}{
		{Negative("no project named x"), "negative", 1},
		{Usage("unknown option -x"), "usage", 2},
		{BadData("codemeta.json: bad JSON"), "data", 65},
		{NoInput("no workspace"), "no_input", 66},
	}
	for _, c := range cases {
		if c.f.Kind != c.kind || c.f.Code != c.code {
			t.Errorf("%q: got %s %d, want %s %d", c.f.Message, c.f.Kind, c.f.Code, c.kind, c.code)
		}
		if c.f.Error() != c.f.Message {
			t.Errorf("Error() = %q, want %q", c.f.Error(), c.f.Message)
		}
	}
}

func TestAsFailure(t *testing.T) {
	own := Usage("bad")
	cases := []struct {
		name string
		err  error
		kind string
		code int
	}{
		{"itself", own, "usage", 2},
		{"wrapped", fmt.Errorf("while x: %w", own), "usage", 2},
		{"permission", &fs.PathError{Op: "open", Path: "/x", Err: os.ErrPermission}, "no_permission", 77},
		{"not found", &fs.PathError{Op: "open", Path: "/x", Err: os.ErrNotExist}, "no_input", 66},
		{"unclassified", errors.New("boom"), "internal", 70},
	}
	for _, c := range cases {
		f := AsFailure(c.err)
		if f.Kind != c.kind || f.Code != c.code {
			t.Errorf("%s: got %s %d, want %s %d", c.name, f.Kind, f.Code, c.kind, c.code)
		}
	}
	if AsFailure(own) != own {
		t.Error("a Failure should come back as itself")
	}
}

func TestMoreFailureClasses(t *testing.T) {
	cases := []struct {
		f    *Failure
		kind string
		code int
	}{
		{BadConfig("wk.json: bad"), "config", 78},
		{Unavailable("git was not found"), "unavailable", 69},
		{IOFailure("write failed"), "io", 74},
		{CantCreate("exists"), "cant_create", 73},
	}
	for _, c := range cases {
		if c.f.Kind != c.kind || c.f.Code != c.code {
			t.Errorf("%q: got %s %d, want %s %d", c.f.Message, c.f.Kind, c.f.Code, c.kind, c.code)
		}
	}
}
