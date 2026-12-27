package app

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func isLink(e fs.DirEntry) bool { return e.Type()&fs.ModeSymlink != 0 }

// renameExclusive renames from to to, failing when to exists. File systems
// that can't promise that, as some network ones, get a file through a hard
// link, which never replaces one, and refuse a folder.
func renameExclusive(from, to string) error {
	err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EOPNOTSUPP) {
		info, serr := os.Lstat(from)
		if serr != nil {
			return serr
		}
		if !info.Mode().IsRegular() {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: errNoSafeRename}
		}
		return renameByLink(from, to, info)
	}
	if err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}

// renameByLink gives the file info, at from, the name to, then takes the old
// one from it.
func renameByLink(from, to string, info fs.FileInfo) error {
	if err := os.Link(from, to); err != nil {
		return err
	}
	made, err := os.Lstat(to)
	if err != nil {
		return err
	}
	if !os.SameFile(made, info) {
		// Another file had taken its place at from, and stays there.
		return errors.Join(errEntryChanged, dropName(to, made))
	}
	if err := dropName(from, made); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil // another program took the old name away already
}

// dropName removes the name path of the file want, which has another. A
// file can take its place at any moment, and to remove that would be to
// delete it: what is there is moved aside first, looked at where nothing
// else comes, and put back when it is not want.
func dropName(path string, want fs.FileInfo) error {
	aside := filepath.Join(filepath.Dir(path), fmt.Sprintf(".notepadgo-%016x", rand.Uint64()))
	if err := os.Rename(path, aside); err != nil {
		return err
	}
	info, err := os.Lstat(aside)
	if err == nil && os.SameFile(info, want) {
		return os.Remove(aside)
	}
	if err := os.Link(aside, path); err != nil {
		return fmt.Errorf("%w. What took its place is now named “%s”", errEntryChanged, filepath.Base(aside))
	}
	os.Remove(aside)
	return errEntryChanged
}
