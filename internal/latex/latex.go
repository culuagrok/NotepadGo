// Package latex draws TeX math as SVG with MathJax
// (https://www.mathjax.org), run in a JavaScript engine written in Go, as
// package mermaid runs Pele: no browser nor network is needed.
package latex

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
)

//go:embed mathjax/mathjax.global.js
var mathjaxJS string

// Timeout is how long a formula may take to draw.
const Timeout = 5 * time.Second

// Math is a formula drawn: its SVG, whose paths are in currentColor, and
// its size in ems of the text around it: Width wide, Ascent above the
// baseline and Depth below it.
type Math struct {
	SVG                  string
	Width, Ascent, Depth float32
}

var (
	mu     sync.Mutex // the engine draws one formula at a time
	vm     *goja.Runtime
	render goja.Callable
	setup  error
)

// load starts the engine with MathJax, once: it takes a moment.
func load() error {
	if vm != nil || setup != nil {
		return setup
	}
	r := goja.New()
	r.Set("globalThis", r.GlobalObject())
	if _, err := r.RunString(mathjaxJS); err != nil {
		setup = err
		return err
	}
	fn, ok := goja.AssertFunction(r.Get("texToSVG"))
	if !ok {
		setup = errors.New("latex: texToSVG is not a function")
		return setup
	}
	vm, render = r, fn
	return nil
}

// viewBox reads the viewBox MathJax gives its SVG, in thousandths of an
// em, the baseline at y 0.
var viewBox = regexp.MustCompile(`viewBox="([-\d.]+) ([-\d.]+) ([-\d.]+) ([-\d.]+)"`)

// Render returns the formula tex drawn, display math when display, or
// why it could not draw it. It is slow the first time, and safe from any
// goroutine.
func Render(ctx context.Context, tex string, display bool) (Math, error) {
	mu.Lock()
	defer mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Math{}, err
	}
	if err := load(); err != nil {
		return Math{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { vm.Interrupt(ctx.Err()) })
	defer func() {
		stop()
		vm.ClearInterrupt()
	}()
	v, err := render(goja.Undefined(), vm.ToValue(tex), vm.ToValue(display))
	if err != nil {
		return Math{}, jsError(err)
	}
	return sized(v.String())
}

// sized gives the SVG of a formula a size in DIPs, an em 16 wide, in place
// of MathJax's ex, and reads its size in ems.
func sized(svg string) (Math, error) {
	if !strings.HasPrefix(svg, "<svg") {
		return Math{}, errors.New("MathJax made no picture")
	}
	m := viewBox.FindStringSubmatch(svg)
	if m == nil {
		return Math{}, errors.New("MathJax made a picture of no size")
	}
	var f [4]float64
	for i := range f {
		x, err := strconv.ParseFloat(m[i+1], 64)
		if err != nil {
			return Math{}, err
		}
		f[i] = x
	}
	minY, w, h := f[1], f[2], f[3]
	if w <= 0 || h <= 0 {
		return Math{}, errors.New("the formula is empty")
	}
	// MathJax shows an error of its own, in a red box, for TeX it can't
	// read; say it instead.
	if i := strings.Index(svg, `data-mjx-error="`); i >= 0 {
		msg := svg[i+len(`data-mjx-error="`):]
		if j := strings.IndexByte(msg, '"'); j >= 0 {
			msg = msg[:j]
		}
		return Math{}, errors.New(unescape(msg))
	}
	end := strings.IndexByte(svg, '>')
	head := svg[:end]
	head = attr.ReplaceAllString(head, "")
	head += fmt.Sprintf(` width="%.2f" height="%.2f"`, w/1000*16, h/1000*16)
	return Math{
		SVG:    head + svg[end:],
		Width:  float32(w / 1000),
		Ascent: float32(-minY / 1000),
		Depth:  float32((h + minY) / 1000),
	}, nil
}

// At returns the SVG sized for text em DIPs large.
func (m Math) At(em float32) []byte {
	end := strings.IndexByte(m.SVG, '>')
	head := attr.ReplaceAllString(m.SVG[:end], "")
	head += fmt.Sprintf(` width="%.2f" height="%.2f"`, m.Width*em, (m.Ascent+m.Depth)*em)
	return []byte(head + m.SVG[end:])
}

// attr matches the attributes of MathJax's <svg> that sized replaces.
var attr = regexp.MustCompile(` (width|height|style)="[^"]*"`)

func unescape(s string) string {
	return strings.NewReplacer("&quot;", "\"", "&lt;", "<", "&gt;", ">", "&#39;", "'", "&amp;", "&").Replace(s)
}

// jsError is the message of an error MathJax threw, without the engine's
// stack.
func jsError(err error) error {
	var ex *goja.Exception
	if errors.As(err, &ex) {
		if o, ok := ex.Value().(*goja.Object); ok {
			if m := o.Get("message"); m != nil && !goja.IsUndefined(m) {
				return errors.New(m.String())
			}
		}
		return errors.New(ex.Value().String())
	}
	var in *goja.InterruptedError
	if errors.As(err, &in) {
		return errors.New("the formula took too long to draw")
	}
	return err
}
