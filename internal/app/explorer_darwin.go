package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

func isLink(e fs.DirEntry) bool { return e.Type()&fs.ModeSymlink != 0 }

// pcCaseSensitive is _PC_CASE_SENSITIVE of unistd.h, which x/sys leaves out.
const pcCaseSensitive = 11

// renameExclusive renames from to to, failing when to exists, unless both are
// the same entry in another case.
func renameExclusive(from, to string) error {
	err := unix.RenamexNp(from, to, unix.RENAME_EXCL)
	if errors.Is(err, unix.EEXIST) && sameEntry(from, to) {
		return os.Rename(from, to)
	}
	if errors.Is(err, unix.ENOTSUP) {
		err = errNoSafeRename
	}
	if err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}

// sameEntry reports whether from and to, of one folder, can only be one
// entry: they differ by case, which the file system does not look at. So a
// plain rename has nothing to replace, whatever other programs do. Where case
// counts, or can't be told to, they may be two.
func sameEntry(from, to string) bool {
	if !strings.EqualFold(from, to) {
		return false
	}
	if sensitive, err := unix.Pathconf(filepath.Dir(from), pcCaseSensitive); err != nil || sensitive != 0 {
		return false
	}
	a, aerr := os.Lstat(from)
	b, berr := os.Lstat(to)
	return aerr == nil && berr == nil && os.SameFile(a, b)
}
