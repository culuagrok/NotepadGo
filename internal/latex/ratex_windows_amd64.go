package latex

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// raTeXDLL is RaTeX (https://github.com/erweixin/RaTeX), a library in Rust,
// built from native/ratex by scripts/build-ratex.ps1.
//
//go:embed ratex/notepad_ratex.dll.gz
var raTeXDLL []byte

// raTeXSum is the SHA-256 of the library unpacked, in hexadecimal.
//
//go:embed ratex/notepad_ratex.dll.sha256
var raTeXSum string

// raTeX is the library, loaded with the first formula, or why it wasn't when
// last tried.
var raTeX struct {
	draw, free *windows.Proc
	err        error
	tried      time.Time
}

const (
	// raTeXRetry is how long to wait before trying again to load the library:
	// an antivirus may hold it for a moment.
	raTeXRetry = time.Minute
	// raTeXMost is the longest formula given to RaTeX, in bytes. It can't be
	// interrupted, as MathJax can.
	raTeXMost = 20000
	// raTeXWidest is the largest size of a formula taken as real, in ems.
	raTeXWidest = 1e5
)

// loadRaTeX unpacks the library into the user's cache, as Windows loads
// libraries from files only, and loads it.
func loadRaTeX() error {
	if raTeX.draw != nil || raTeX.err != nil && time.Since(raTeX.tried) < raTeXRetry {
		return raTeX.err
	}
	raTeX.tried = time.Now()
	raTeX.err = func() error {
		dir, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		path, err := unpackRaTeX(filepath.Join(dir, "NotepadGo", "ratex"))
		if err != nil {
			return err
		}
		// What it needs in turn comes from Windows alone.
		h, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
		if err != nil {
			return err
		}
		dll := &windows.DLL{Name: path, Handle: h}
		draw, err := dll.FindProc("notepad_ratex_render")
		if err != nil {
			return err
		}
		free, err := dll.FindProc("notepad_ratex_free")
		if err != nil {
			return err
		}
		raTeX.draw, raTeX.free = draw, free
		return nil
	}()
	return raTeX.err
}

// unpackRaTeX returns the path of the library in dir, writing it there
// unless it is already, whole and unchanged.
func unpackRaTeX(dir string) (string, error) {
	name := "notepad_ratex-" + raTeXSum[:16] + ".dll"
	path := filepath.Join(dir, name)
	if b, err := os.ReadFile(path); err == nil && isRaTeX(b) {
		return path, nil
	}
	z, err := gzip.NewReader(bytes.NewReader(raTeXDLL))
	if err != nil {
		return "", err
	}
	b, err := io.ReadAll(z)
	if err != nil {
		return "", err
	}
	if !isRaTeX(b) {
		return "", errors.New("latex: the RaTeX library is damaged")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// Written aside, then renamed, so another NotepadGo never loads half.
	f, err := os.CreateTemp(dir, "new-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		// Another NotepadGo may have just written it, and loaded it since.
		if b, rerr := os.ReadFile(path); rerr == nil && isRaTeX(b) {
			return path, nil
		}
		return "", err
	}
	// Those of other versions go, but for one in use, which Windows keeps.
	old, _ := filepath.Glob(filepath.Join(dir, "notepad_ratex-*.dll"))
	for _, p := range old {
		if filepath.Base(p) != name {
			os.Remove(p)
		}
	}
	return path, nil
}

func isRaTeX(b []byte) bool {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]) == raTeXSum
}

// drawRaTeX draws the formula tex with RaTeX.
func drawRaTeX(tex string, display bool) (Math, error) {
	if err := loadRaTeX(); err != nil {
		return Math{}, err
	}
	if tex == "" {
		return Math{}, errEmpty
	}
	if len(tex) > raTeXMost {
		return Math{}, errors.New("latex: the formula is too long for RaTeX")
	}
	var style uintptr
	if display {
		style = 1
	}
	var size [3]float64 // width, ascent, depth
	var out *byte
	var n uintptr
	ok, _, _ := raTeX.draw.Call(uintptr(unsafe.Pointer(unsafe.StringData(tex))), uintptr(len(tex)), style,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&out)), uintptr(unsafe.Pointer(&n)))
	runtime.KeepAlive(tex)
	var text string
	if out != nil {
		text = strings.Clone(unsafe.String(out, n))
		raTeX.free.Call(uintptr(unsafe.Pointer(out)), n)
	}
	if ok != 1 {
		return Math{}, errors.New(text)
	}
	if w, h := size[0], size[1]+size[2]; w <= 0 || h <= 0 {
		return Math{}, errEmpty
	} else if !(w < raTeXWidest && h < raTeXWidest) { // nor not a number
		return Math{}, errors.New("latex: the formula is too large")
	}
	m := Math{
		SVG:    text,
		Width:  float32(size[0]),
		Ascent: float32(size[1]),
		Depth:  float32(size[2]),
	}
	m.SVG = string(m.At(16))
	return m, nil
}
