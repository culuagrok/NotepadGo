package latex

import (
	"context"
	"strings"

	texmath "github.com/go-tex/math"
)

// goTeX draws formulas with go-tex/math, in Go: it needs little memory, but
// knows less TeX than MathJax (no \ce, \cancel, \color nor \tag).
type goTeX struct{ r *texmath.Renderer }

// goTeXSize is the size formulas are laid out at, in units per em.
const goTeXSize = 1000

func (g *goTeX) render(_ context.Context, tex string, display bool) (Math, error) {
	if g.r == nil {
		r, err := texmath.New(texmath.DefaultFont())
		if err != nil {
			return Math{}, err
		}
		g.r = r
	}
	draw := g.r.RenderSVGMetrics
	if display {
		draw = g.r.RenderDisplaySVGMetrics
	}
	svg, m, err := draw(tex, goTeXSize)
	if err != nil {
		return Math{}, err
	}
	return made(svg, m.Width/goTeXSize, m.Height/goTeXSize, m.Depth/goTeXSize)
}

func (g *goTeX) unload() { g.r = nil }

// made is the formula an engine drew as svg, of a size in ems.
func made(svg string, width, ascent, depth float64) (Math, error) {
	if i := strings.Index(svg, "<svg"); i > 0 {
		svg = svg[i:]
	}
	if !strings.HasPrefix(svg, "<svg") {
		return Math{}, errNoPicture
	}
	if width <= 0 || ascent+depth <= 0 {
		return Math{}, errEmpty
	}
	m := Math{SVG: svg, Width: float32(width), Ascent: float32(ascent), Depth: float32(depth)}
	m.SVG = string(m.At(16))
	return m, nil
}
