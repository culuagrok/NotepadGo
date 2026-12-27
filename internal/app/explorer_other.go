//go:build !windows && !linux && !darwin

package app

import (
	"io/fs"
	"os"
)

func isLink(e fs.DirEntry) bool { return e.Type()&fs.ModeSymlink != 0 }

func renameExclusive(from, to string) error {
	return &os.LinkError{Op: "rename", Old: from, New: to, Err: errNoSafeRename}
}
