// Package latex draws TeX math as SVG, with no browser nor network: with
// RaTeX on Windows, and with MathJax elsewhere and for what RaTeX can't draw.
package latex

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"runtime/debug"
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
	errSlow      = errors.New("the formula took too long to draw")
)

// errNoRaTeX is why RaTeX draws nothing on the systems it isn't built for.
var errNoRaTeX = errors.New("latex: RaTeX is not built for this system")

// idle is how long MathJax stays loaded after it drew a formula.
const idle = 30 * time.Second

var (
	mu      sync.Mutex // guards the engines, which draw one formula at a time
	mathjax mathJax
	unload  *time.Timer // unloads mathjax once idle
)

// Render returns the formula tex drawn, display math when display, or
// why it could not draw it. RaTeX draws it, or MathJax what RaTeX can't.
// It is safe from any goroutine.
func Render(ctx context.Context, tex string, display bool) (Math, error) {
	mu.Lock()
	defer mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Math{}, err
	}
	if !hasMacros(tex) {
		if m, err := drawRaTeX(tex, display); err == nil {
			return m, nil
		}
	}
	if unload != nil {
		unload.Stop()
	}
	defer func() { unload = time.AfterFunc(idle, unloadMathJax) }()
	m, err := mathjax.render(ctx, tex, display)
	if err != errSlow {
		keepMacros(tex)
	}
	return m, err
}

// unloadMathJax gives the memory of MathJax back to the system. The next
// formula that needs it loads it again.
func unloadMathJax() {
	mu.Lock()
	mathjax = mathJax{}
	mu.Unlock()
	debug.FreeOSMemory()
}

// At returns the SVG sized for text em DIPs large.
func (m Math) At(em float32) []byte {
	end := strings.IndexByte(m.SVG, '>')
	head := attr.ReplaceAllString(m.SVG[:end], "")
	head += fmt.Sprintf(` width="%.2f" height="%.2f"`, m.Width*em, (m.Ascent+m.Depth)*em)
	return []byte(head + m.SVG[end:])
}

// attr matches the attributes that size an <svg>, which At replaces.
var attr = regexp.MustCompile(` (width|height|style)="[^"]*"`)
