//go:build !windows

package app

import "io/fs"

func onlineOnly(fs.FileInfo) bool { return false }
