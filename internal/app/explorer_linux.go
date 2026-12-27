package app

import (
	"errors"
	"io/fs"
	"os"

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
		if err := os.Link(from, to); err != nil {
			return err
		}
		// Something else may have taken its place since.
		now, err := os.Lstat(from)
		if err != nil || !os.SameFile(now, info) {
			return err
		}
		return os.Remove(from)
	}
	if err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}
