package latex

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/dop251/goja"
)

//go:embed mathjax/mathjax.global.js
var mathjaxJS string

// mathJax draws formulas with MathJax (https://www.mathjax.org), run in a
// JavaScript engine written in Go. It knows the most TeX, and needs the
// most memory, some 70 MB while loaded.
type mathJax struct {
	vm   *goja.Runtime
	draw goja.Callable
}

// load starts the engine with MathJax: it takes a moment.
func (e *mathJax) load() error {
	r := goja.New()
	r.Set("globalThis", r.GlobalObject())
	if _, err := r.RunString(mathjaxJS); err != nil {
		return err
	}
	fn, ok := goja.AssertFunction(r.Get("texToSVG"))
	if !ok {
		return errors.New("latex: texToSVG is not a function")
	}
	e.vm, e.draw = r, fn
	return nil
}

// viewBox reads the viewBox MathJax gives its SVG, in thousandths of an
// em, the baseline at y 0.
var viewBox = regexp.MustCompile(`viewBox="([-\d.]+) ([-\d.]+) ([-\d.]+) ([-\d.]+)"`)

func (e *mathJax) render(ctx context.Context, tex string, display bool) (Math, error) {
	if e.vm == nil {
		if err := e.load(); err != nil {
			return Math{}, err
		}
		for _, d := range defined {
			e.run(ctx, d, false) // for its macros
		}
	}
	return e.run(ctx, tex, display)
}

// run draws tex with MathJax loaded.
func (e *mathJax) run(ctx context.Context, tex string, display bool) (Math, error) {
	vm := e.vm
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { vm.Interrupt(ctx.Err()) })
	defer func() {
		stop()
		vm.ClearInterrupt()
	}()
	v, err := e.draw(goja.Undefined(), vm.ToValue(tex), vm.ToValue(display))
	if err != nil {
		return Math{}, jsError(err)
	}
	return sized(v.String())
}

// sized gives the SVG of a formula a size in DIPs, an em 16 wide, in place
// of MathJax's ex, and reads its size in ems.
func sized(svg string) (Math, error) {
	if !strings.HasPrefix(svg, "<svg") {
		return Math{}, errNoPicture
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
		return Math{}, errEmpty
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
		return errSlow
	}
	return err
}
