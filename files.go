package workerkit

import (
	"crypto/rand"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
)

// Writing a file puts the text into a temporary file beside the target, which
// is then moved into place, so that a run that dies partway leaves none cut
// short. A run that is killed may leave the temporary file, ending .tmp.

// place writes text beside a path and moves it there in one step. A mode of 0
// leaves the permissions as the file system gives them.
func place(path, text string, mode fs.FileMode) error {
	var suffix [16]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	next := path + "." + hex.EncodeToString(suffix[:]) + ".tmp"
	file, err := os.OpenFile(next, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	fail := func(err error) error {
		file.Close()
		os.Remove(next)
		return err
	}
	if _, err := file.WriteString(text); err != nil {
		return fail(err)
	}
	if mode != 0 {
		if err := file.Chmod(mode); err != nil {
			return fail(err)
		}
	}
	if err := file.Close(); err != nil {
		return fail(err)
	}
	if err := os.Rename(next, path); err != nil {
		os.Remove(next)
		return err
	}
	return nil
}

/** Written says what WriteNew did.
 *
 * Example:
 *   var w workerkit.Written = workerkit.Created
 */
type Written string

const (
	// Created means the file was written.
	Created Written = "created"
	// Kept means something was already there and was left alone.
	Kept Written = "kept"
)

/** WriteNew writes a file unless something is already there, making the
 * directories above it.
 *
 * Parameters:
 *   path (string) — the file
 *   text (string) — its contents
 *
 * Returns:
 *   Written — Kept when the path was taken
 *   error — what the file system reports
 *
 * Example:
 *   got, err := workerkit.WriteNew("/lab/frob/README.md", "# frob\n") // Created
 */
func WriteNew(path, text string) (Written, error) {
	taken, err := Exists(path)
	if err != nil || taken {
		return Kept, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := place(path, text, 0); err != nil {
		return "", err
	}
	return Created, nil
}

/** ReplaceFile gives a file new contents, or writes it when it is not there. A
 * symbolic link stays one, and its target is rewritten. The file keeps its
 * permissions, and one that may not be written is refused. Other hard links to
 * it keep the old contents.
 *
 * Parameters:
 *   path (string) — the file, in a directory that is there
 *   text (string) — its new contents
 *
 * Returns:
 *   error — what the file system reports
 *
 * Example:
 *   err := workerkit.ReplaceFile("/lab/.gitignore", "/frob\n")
 */
func ReplaceFile(path, text string) error {
	taken, err := Exists(path)
	if err != nil {
		return err
	}
	if !taken {
		return place(path, text, 0)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	// A rename would get past a file's own permissions, so ask for them first.
	f, err := os.OpenFile(real, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	f.Close()
	info, err := os.Stat(real)
	if err != nil {
		return err
	}
	return place(real, text, info.Mode()&(fs.ModePerm|fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky))
}
