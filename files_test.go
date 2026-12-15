package workerkit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteNew(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a", "b", "f.txt")
	if got, err := WriteNew(path, "one\n"); err != nil || got != Created {
		t.Fatalf("first: %v %v", got, err)
	}
	if got, err := WriteNew(path, "two\n"); err != nil || got != Kept {
		t.Fatalf("second: %v %v", got, err)
	}
	if b, _ := os.ReadFile(path); string(b) != "one\n" {
		t.Errorf("contents = %q", b)
	}
	// A dangling link counts as something being there.
	link := filepath.Join(dir, "dangling")
	os.Symlink("nowhere", link)
	if got, _ := WriteNew(link, "x"); got != Kept {
		t.Errorf("dangling link: %v", got)
	}
	assertNoTemp(t, dir)
}

func assertNoTemp(t *testing.T, dir string) {
	t.Helper()
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && filepath.Ext(p) == ".tmp" {
			t.Errorf("left behind: %s", p)
		}
		return nil
	})
}

func TestReplaceFile(t *testing.T) {
	dir := t.TempDir()
	// Not there: written.
	path := filepath.Join(dir, "new.txt")
	if err := ReplaceFile(path, "fresh\n"); err != nil {
		t.Fatal(err)
	}
	// There: replaced, keeping its mode.
	os.Chmod(path, 0o600)
	if err := ReplaceFile(path, "again\n"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "again\n" {
		t.Errorf("contents = %q", b)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", info.Mode())
	}
	// A symbolic link stays one and its target is rewritten.
	os.Symlink("new.txt", filepath.Join(dir, "link"))
	if err := ReplaceFile(filepath.Join(dir, "link"), "via link\n"); err != nil {
		t.Fatal(err)
	}
	if target, _ := os.Readlink(filepath.Join(dir, "link")); target != "new.txt" {
		t.Errorf("link now points at %q", target)
	}
	if b, _ := os.ReadFile(path); string(b) != "via link\n" {
		t.Errorf("target = %q", b)
	}
	// A read-only file is refused and left as it was.
	ro := filepath.Join(dir, "ro.txt")
	os.WriteFile(ro, []byte("kept\n"), 0o400)
	err := ReplaceFile(ro, "changed\n")
	if err == nil || AsFailure(err).Code != 77 {
		t.Errorf("read-only: err = %v", err)
	}
	if b, _ := os.ReadFile(ro); string(b) != "kept\n" {
		t.Errorf("read-only file = %q", b)
	}
	assertNoTemp(t, dir)
}
