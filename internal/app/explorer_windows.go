package app

import (
	"io/fs"
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// isLink reports whether e is a symlink or a junction. A OneDrive file kept
// online is a reparse point too, and no link.
func isLink(e fs.DirEntry) bool {
	if e.Type()&fs.ModeSymlink != 0 {
		return true
	}
	if e.Type()&fs.ModeIrregular == 0 || e.IsDir() {
		return false
	}
	info, err := e.Info()
	if err != nil {
		return true
	}
	d, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY != 0
}

// realPath is the path the system has for path, without links, junctions,
// mapped folders and short names. filepath.EvalSymlinks leaves junctions.
func realPath(path string) (string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	// No access is asked for, so that nothing is locked or downloaded.
	h, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", &os.PathError{Op: "open", Path: path, Err: err}
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 512)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if err != nil {
			return "", &os.PathError{Op: "resolve", Path: path, Err: err}
		}
		if int(n) < len(buf) {
			break
		}
		buf = make([]uint16, n+1)
	}
	p := windows.UTF16ToString(buf)
	if share, ok := strings.CutPrefix(p, `\\?\UNC\`); ok {
		return `\\` + share, nil
	}
	return strings.TrimPrefix(p, `\\?\`), nil
}

// renameExclusive renames from to to, failing when to exists: MoveFile, unlike
// os.Rename, never replaces a file.
func renameExclusive(from, to string) error {
	a, err := syscall.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	b, err := syscall.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	if err := syscall.MoveFile(a, b); err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}
