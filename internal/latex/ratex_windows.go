package latex

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// raTeX draws formulas with RaTeX (https://github.com/erweixin/RaTeX), in
// Rust: notepad_ratex.dll, built from native/ratex, beside the app or
// where NOTEPAD_RATEX says.
type raTeX struct {
	draw, free *windows.Proc
}

const raTeXDLL = "notepad_ratex.dll"

func (e *raTeX) load() error {
	if e.draw != nil {
		return nil
	}
	path := os.Getenv("NOTEPAD_RATEX")
	if path == "" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		path = filepath.Join(filepath.Dir(exe), raTeXDLL)
	}
	dll, err := windows.LoadDLL(path)
	if err != nil {
		return err
	}
	draw, err := dll.FindProc("notepad_ratex_render")
	if err != nil {
		return err
	}
	free, err := dll.FindProc("notepad_ratex_free")
	if err != nil {
		return err
	}
	e.draw, e.free = draw, free
	return nil
}

func (e *raTeX) render(_ context.Context, tex string, display bool) (Math, error) {
	if err := e.load(); err != nil {
		return Math{}, err
	}
	if tex == "" {
		return Math{}, errEmpty
	}
	var style uintptr
	if display {
		style = 1
	}
	var size [3]float64 // width, ascent, depth
	var out *byte
	var n uintptr
	ok, _, _ := e.draw.Call(uintptr(unsafe.Pointer(unsafe.StringData(tex))), uintptr(len(tex)), style,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&out)), uintptr(unsafe.Pointer(&n)))
	runtime.KeepAlive(tex)
	var text string
	if out != nil {
		text = strings.Clone(unsafe.String(out, n))
		e.free.Call(uintptr(unsafe.Pointer(out)), n)
	}
	if ok != 1 {
		return Math{}, errors.New(text)
	}
	return made(strings.ReplaceAll(text, "rgba(0,0,0,1)", "currentColor"), size[0], size[1], size[2])
}

// unload leaves the DLL: it keeps little.
func (e *raTeX) unload() {}
