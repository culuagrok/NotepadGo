// Package latex draws TeX math as SVG, with no browser nor network. One of
// three engines draws a formula: go-tex/math, RaTeX or MathJax.
package latex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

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
	errNoPicture = errors.New("the formula made no picture")
	errEmpty     = errors.New("the formula is empty")
)

// engine draws formulas, one at a time. It loads what it needs with the
// first, until unload.
type engine interface {
	render(ctx context.Context, tex string, display bool) (Math, error)
	unload()
}

var (
	mu      sync.Mutex // the engines draw one formula at a time
	engines = map[string]engine{"gotex": &goTeX{}, "ratex": &raTeX{}, "ratexwasm": &raTeXWasm{}, "mathjax": &mathJax{}}
)

// order is the engines tried in turn: the first that can draw a formula
// does. NOTEPAD_MATH names others, as in "ratex,mathjax", to compare them.
var order = func() []string {
	if v := os.Getenv("NOTEPAD_MATH"); v != "" {
		return strings.Split(v, ",")
	}
	return []string{"ratex", "mathjax"}
}()

// Render returns the formula tex drawn, display math when display, or
// why it could not draw it. It is slow the first time, and safe from any
// goroutine.
func Render(ctx context.Context, tex string, display bool) (Math, error) {
	return renderWith(ctx, order, tex, display)
}

// renderWith is Render with the engines named, whose last tells what is
// wrong with a formula none can draw.
func renderWith(ctx context.Context, names []string, tex string, display bool) (m Math, err error) {
	mu.Lock()
	defer mu.Unlock()
	err = errors.New("latex: no engine")
	for _, name := range names {
		if cerr := ctx.Err(); cerr != nil {
			return Math{}, cerr
		}
		e := engines[name]
		if e == nil {
			return Math{}, fmt.Errorf("latex: no engine %q", name)
		}
		if m, err = safely(e, ctx, tex, display); err == nil {
			return m, nil
		}
	}
	return Math{}, err
}

// safely keeps a panic of an engine from the formulas after.
func safely(e engine, ctx context.Context, tex string, display bool) (m Math, err error) {
	defer func() {
		if r := recover(); r != nil {
			e.unload()
			err = fmt.Errorf("%v", r)
		}
	}()
	return e.render(ctx, tex, display)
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
