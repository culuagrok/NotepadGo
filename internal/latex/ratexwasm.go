package latex

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// raTeXWasm draws formulas with RaTeX built for WebAssembly, the same file
// on every system: notepad_ratex.wasm, beside the app or where
// NOTEPAD_RATEX_WASM says.
type raTeXWasm struct {
	run               wazero.Runtime
	mod               api.Module
	alloc, draw, free api.Function
}

func (e *raTeXWasm) load(ctx context.Context) error {
	if e.run != nil {
		return nil
	}
	path := os.Getenv("NOTEPAD_RATEX_WASM")
	if path == "" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		path = filepath.Join(filepath.Dir(exe), "notepad_ratex.wasm")
	}
	code, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	run := wazero.NewRuntime(ctx)
	if _, err = wasi_snapshot_preview1.Instantiate(ctx, run); err == nil {
		e.mod, err = run.InstantiateWithConfig(ctx, code, wazero.NewModuleConfig().WithStartFunctions("_initialize"))
	}
	if err != nil {
		run.Close(ctx)
		return err
	}
	e.run = run
	e.alloc, e.draw, e.free = e.mod.ExportedFunction("notepad_ratex_alloc"), e.mod.ExportedFunction("notepad_ratex_render"), e.mod.ExportedFunction("notepad_ratex_free")
	return nil
}

func (e *raTeXWasm) render(_ context.Context, tex string, display bool) (_ Math, err error) {
	ctx := context.Background()
	if err := e.load(ctx); err != nil {
		return Math{}, err
	}
	if tex == "" {
		return Math{}, errEmpty
	}
	// A trap leaves the module unfit for the next formula.
	defer func() {
		if err != nil && errors.Is(err, errTrap) {
			e.unload()
		}
	}()
	// The answer goes first: size, where the text is and how long.
	const answer = 32
	call := func(f api.Function, args ...uint64) (uint64, error) {
		r, err := f.Call(ctx, args...)
		if err != nil {
			return 0, errTrap
		}
		if len(r) == 0 {
			return 0, nil
		}
		return r[0], nil
	}
	size := uint64(answer + len(tex))
	p, err := call(e.alloc, size)
	if err != nil {
		return Math{}, err
	}
	mem := e.mod.Memory()
	mem.WriteString(uint32(p)+answer, tex)
	var style uint64
	if display {
		style = 1
	}
	ok, err := call(e.draw, p+answer, uint64(len(tex)), style, p, p+24, p+28)
	if err != nil {
		return Math{}, err
	}
	a, _ := mem.Read(uint32(p), answer)
	f := func(i int) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(a[i*8:])) }
	w, asc, dep := f(0), f(1), f(2)
	at, n := binary.LittleEndian.Uint32(a[24:]), binary.LittleEndian.Uint32(a[28:])
	b, _ := mem.Read(at, n)
	text := string(b)
	call(e.free, uint64(at), uint64(n))
	call(e.free, p, size)
	if ok != 1 {
		return Math{}, errors.New(text)
	}
	return made(strings.ReplaceAll(text, "rgba(0,0,0,1)", "currentColor"), w, asc, dep)
}

var errTrap = errors.New("RaTeX failed on this formula")

func (e *raTeXWasm) unload() {
	if e.run != nil {
		e.run.Close(context.Background())
	}
	*e = raTeXWasm{}
}
