package latex

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// privateBytes is the memory only this process has, committed.
func privateBytes() int64 {
	var c struct {
		cb, faults                                                                    uint32
		peakWS, ws, peakPaged, paged, peakNonPaged, nonPaged, page, peakPage, private uintptr
	}
	c.cb = uint32(unsafe.Sizeof(c))
	windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo").Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&c)), uintptr(c.cb))
	return int64(c.private)
}
