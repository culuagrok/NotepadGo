package app

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

func isLink(e fs.DirEntry) bool { return e.Type()&fs.ModeSymlink != 0 }

// renameExclusive renames from to to, failing when to exists, unless both are
// the same entry in another case.
func renameExclusive(from, to string) error {
	err := unix.RenamexNp(from, to, unix.RENAME_EXCL)
	if errors.Is(err, unix.EEXIST) && strings.EqualFold(from, to) {
		a, aerr := os.Lstat(from)
		b, berr := os.Lstat(to)
		if aerr == nil && berr == nil && os.SameFile(a, b) {
			return os.Rename(from, to)
		}
	}
	if errors.Is(err, unix.ENOTSUP) {
		err = errNoSafeRename
	}
	if err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}
