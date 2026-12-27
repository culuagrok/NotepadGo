package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestRenameUnsupported(t *testing.T) {
	dir := t.TempDir()
	putFiles(t, dir, "original")
	from, to := filepath.Join(dir, "original"), filepath.Join(dir, "new")
	for _, cause := range []error{unix.EINVAL, unix.ENOSYS, unix.EOPNOTSUPP} {
		if err := renameResult(from, to, cause); !errors.Is(err, errNoSafeRename) {
			t.Fatalf("unsupported rename (%v): %v", cause, err)
		}
		if _, err := os.Lstat(to); !errors.Is(err, fs.ErrNotExist) || read(t, from) != "text of original" {
			t.Fatal("unsupported rename changed a file")
		}
	}
	if err := renameResult(from, to, unix.EEXIST); !errors.Is(err, fs.ErrExist) {
		t.Errorf("lost name collision: %v", err)
	}
}
