//go:build !windows

package app

func useOwnTemp() (restore func()) { return func() {} }
