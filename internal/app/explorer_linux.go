package app

import (
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

func isLink(e fs.DirEntry) bool { return e.Type()&fs.ModeSymlink != 0 }

// Only the filesystem can move the name without replacing another entry.
// A link followed by an unlink can lose a file if either name changes.
func renameExclusive(from, to string) error {
	return renameResult(from, to, unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE))
}

func renameResult(from, to string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EOPNOTSUPP) {
		err = errNoSafeRename
	}
	return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
}
