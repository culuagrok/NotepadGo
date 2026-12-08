// Package mermaid draws Mermaid diagrams as SVG with Pele
// (https://pele.run), run in a JavaScript engine written in Go, so no
// browser nor network is needed.
package mermaid

import (
	"context"
	_ "embed"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
)

//go:embed pele/pele.global.js
var peleJS string

// Timeout is how long a diagram may take to draw.
const Timeout = 5 * time.Second

// darkStyle colors a diagram for the dark color scheme, as Pele's site
// does; a viewer drawing the SVG in the light one keeps Pele's colors.
const darkStyle = "<style>@media (prefers-color-scheme: dark){.pele{" +
	"--pele-bg:#100f0f;--pele-fg:#cecdc3;--pele-muted:#878580;--pele-line:#b7b5ac;" +
	"--pele-surface:#1c1b1a;--pele-surface-alt:#282726;--pele-border:#575653;" +
	"--pele-accent:#4385be;--pele-fg-on-light:#100f0f;--pele-fg-on-dark:#fffcf0}}</style>"

var (
	mu     sync.Mutex // the engine runs one diagram at a time
	vm     *goja.Runtime
	render goja.Callable
	setup  error
)

// load starts the engine with Pele, once: it takes a few hundred
// milliseconds.
func load() error {
	if vm != nil || setup != nil {
		return setup
	}
	r := goja.New()
	r.Set("globalThis", r.GlobalObject())
	if _, err := r.RunString(peleJS); err != nil {
		setup = err
		return err
	}
	v, err := r.RunString("(function (src) { return pele.render(src).svg })")
	if err != nil {
		setup = err
		return err
	}
	fn, ok := goja.AssertFunction(v)
	if !ok {
		setup = errors.New("mermaid: pele.render is not a function")
		return setup
	}
	vm, render = r, fn
	return nil
}

// Render returns the SVG of the Mermaid diagram src, colored for the
// light and the dark color schemes, or why it could not draw it. It is
// slow the first time, and safe from any goroutine.
func Render(ctx context.Context, src string) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := load(); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { vm.Interrupt(ctx.Err()) })
	defer func() {
		stop()
		vm.ClearInterrupt()
	}()
	v, err := render(goja.Undefined(), vm.ToValue(src))
	if err != nil {
		return "", jsError(err)
	}
	svg := v.String()
	if i := strings.Index(svg, ">"); strings.HasPrefix(svg, "<svg") && i > 0 {
		svg = svg[:i+1] + darkStyle + svg[i+1:]
	}
	return svg, nil
}

// jsError is the message of an error Pele threw, without the engine's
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
		return errors.New("the diagram took too long to draw")
	}
	return err
}
