package app

import (
	"io/fs"
	"syscall"
)

// onlineOnly reports whether reading a file would download it, as one that
// OneDrive keeps online only.
func onlineOnly(info fs.FileInfo) bool {
	const offline, recallOnOpen, recallOnDataAccess = 0x1000, 0x40000, 0x400000
	d, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&(offline|recallOnOpen|recallOnDataAccess) != 0
}
