package workerkit

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSelectProjects(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "alpha"), 0o755)
	os.MkdirAll(filepath.Join(root, "beta"), 0o755)
	w := &Workspace{Root: root, Entries: ParseList("alpha\n: A.\n\nbeta\n: B.\n\nghost\n: G.\n")}
	got, err := SelectProjects(w, nil)
	if err != nil || !reflect.DeepEqual(got, []string{"alpha", "beta"}) {
		t.Errorf("all: %v, %v", got, err)
	}
	got, err = SelectProjects(w, []string{"beta", "beta", "alpha"})
	if err != nil || !reflect.DeepEqual(got, []string{"beta", "alpha"}) {
		t.Errorf("named: %v, %v", got, err)
	}
	for _, name := range []string{"nosuch", "ghost"} {
		if _, err := SelectProjects(w, []string{name}); AsFailure(err).Code != 1 {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestFindModules(t *testing.T) {
	root := t.TempDir()
	mkfile(t, filepath.Join(root, "a", "go.mod"), "module github.com/me/a\n")
	mkfile(t, filepath.Join(root, "a", "sub", "go.mod"), "module github.com/me/a/sub\n")
	mkfile(t, filepath.Join(root, "a", "deep", "er", "go.mod"), "module github.com/me/ignored\n")
	mkfile(t, filepath.Join(root, "a", "testdata", "go.mod"), "module github.com/me/fixture\n")
	mkfile(t, filepath.Join(root, "a", ".hidden", "go.mod"), "module github.com/me/hidden\n")
	mkfile(t, filepath.Join(root, "b", "go.mod"), "module example.com/other\n")
	mkfile(t, filepath.Join(root, "c", "go.mod"), "go 1.27\n")
	w := &Workspace{Root: root}
	var failures []*Failure
	mods := FindModules(w, []string{"a", "b", "c", "d"}, "github.com/me/", &failures)
	var dirs []string
	for _, m := range mods {
		dirs = append(dirs, m.Dir)
	}
	if !reflect.DeepEqual(dirs, []string{"a", "a/sub"}) {
		t.Errorf("dirs = %v", dirs)
	}
	if len(failures) != 2 {
		t.Fatalf("failures = %+v", failures)
	}
	if failures[0].Message != "c/go.mod: no module line" || failures[0].Code != 65 {
		t.Errorf("first = %+v", failures[0])
	}
	if failures[1].Code != 66 || failures[1].Message[:2] != "d:" {
		t.Errorf("second = %+v", failures[1])
	}
}
