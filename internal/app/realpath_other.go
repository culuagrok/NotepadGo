//go:build !windows

package app

import "path/filepath"

// realPath is path without the links on the way.
func realPath(path string) (string, error) { return filepath.EvalSymlinks(path) }
