package workerkit

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRootPackages(t *testing.T) {
	dir := t.TempDir()
	mkfile(t, filepath.Join(dir, "frob.go"), "// Package frob does it.\npackage frob\n")
	mkfile(t, filepath.Join(dir, "frob_test.go"), "package frob_test\n")
	mkfile(t, filepath.Join(dir, "_skipped.go"), "package skipped\n")
	mkfile(t, filepath.Join(dir, ".hidden.go"), "package hidden\n")
	mkfile(t, filepath.Join(dir, "gen.go"), "//go:build ignore\n\npackage main\n")
	mkfile(t, filepath.Join(dir, "tool.go"), "/* block\n comment */\n// line\npackage tool\n")
	mkfile(t, filepath.Join(dir, "bom.go"), "\uFEFFpackage bom\n")
	mkfile(t, filepath.Join(dir, "none.go"), "// nothing here\n")
	mkfile(t, filepath.Join(dir, "unicode.go"), "package ünï\n")
	os.MkdirAll(filepath.Join(dir, "sub.go"), 0o755)
	got, err := RootPackages(dir)
	want := []string{"bom", "frob", "tool", "ünï"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
	if got, err := RootPackages(filepath.Join(dir, "missing")); err != nil || len(got) != 0 {
		t.Errorf("missing directory: %v, %v", got, err)
	}
}

func TestPlanProgram(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  Program
	}{
		{"nothing there", nil, Program{Add: true}},
		{"our own files", map[string]string{"cmd/frob/main.go": "package main\n", "internal/cli/cli.go": "package cli\n", "internal/cli/cli_test.go": "package cli\n"}, Program{Add: true}},
		{"another's file in cmd, with main.go kept", map[string]string{"cmd/frob/main.go": "package main\n", "cmd/frob/other.go": "package main\n"}, Program{KeptMain: true}},
		{"another's file in cmd, no main.go", map[string]string{"cmd/frob/other.go": "package main\n"}, Program{}},
		{"another's file in cli", map[string]string{"internal/cli/run.go": "package cli\n"}, Program{}},
		{"main.go without cli.go is another's", map[string]string{"cmd/frob/main.go": "package main\n"}, Program{KeptMain: true}},
	}
	for _, c := range cases {
		dir := t.TempDir()
		for name, text := range c.files {
			mkfile(t, filepath.Join(dir, name), text)
		}
		got, err := PlanProgram(dir, "frob")
		if err != nil || got != c.want {
			t.Errorf("%s: got %+v, %v; want %+v", c.name, got, err, c.want)
		}
	}
}
