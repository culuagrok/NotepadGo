package latex

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRender(t *testing.T) {
	for _, c := range []struct {
		tex     string
		display bool
	}{
		{"x^2", false},
		{`\frac{a}{b} + \sqrt{x_1}`, false},
		{`\int_0^\infty e^{-x^2}\,dx = \frac{\sqrt{\pi}}{2}`, true},
		{`\begin{pmatrix} a & b \\ c & d \end{pmatrix}`, true},
		{`\text{Tiếng Việt } \alpha`, false},
	} {
		m, err := Render(context.Background(), c.tex, c.display)
		if err != nil {
			t.Fatalf("%q: %v", c.tex, err)
		}
		if m.Width <= 0 || m.Ascent <= 0 {
			t.Fatalf("%q: size %+v", c.tex, m)
		}
		svg, err := ui.ParseSVG([]byte(m.SVG))
		if err != nil {
			t.Fatalf("%q: parse: %v", c.tex, err)
		}
		if w, h := svg.Size(); w <= 0 || h <= 0 {
			t.Fatalf("%q: svg size %v×%v", c.tex, w, h)
		}
		if u := svg.Unsupported(); len(u) > 0 {
			t.Logf("%q: unsupported %v", c.tex, u)
		}
		if !strings.Contains(m.SVG, "currentColor") {
			t.Errorf("%q: not in currentColor", c.tex)
		}
	}
}

func TestRenderError(t *testing.T) {
	if _, err := Render(context.Background(), `\frac{a}`, false); err == nil {
		t.Fatal("no error for a fraction missing its denominator")
	}
	if _, err := Render(context.Background(), `\nosuchmacro`, false); err == nil {
		t.Fatal("no error for an undefined macro")
	}
}
