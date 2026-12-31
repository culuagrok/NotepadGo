package latex

import (
	"bufio"
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// formulasOf reads a file of formulas, one a line, display math after "D ",
// in text after "T ".
func formulasOf(t *testing.T, path string) (tex []string, display []bool) {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for sc := bufio.NewScanner(f); sc.Scan(); {
		if kind, src, ok := strings.Cut(sc.Text(), " "); ok && (kind == "D" || kind == "T") {
			tex, display = append(tex, src), append(display, kind == "D")
		}
	}
	return tex, display
}

// TestCompareEngines draws the formulas of testdata/formulas.txt, or of
// NOTEPAD_MATH_FORMULAS, with each engine and saves them side by side as
// sheets in NOTEPAD_MATH_SHEETS.
func TestCompareEngines(t *testing.T) {
	dir := os.Getenv("NOTEPAD_MATH_SHEETS")
	if dir == "" {
		t.Skip("NOTEPAD_MATH_SHEETS is not set")
	}
	path := os.Getenv("NOTEPAD_MATH_FORMULAS")
	if path == "" {
		path = "testdata/formulas.txt"
	}
	tex, display := formulasOf(t, path)
	names := []string{"mathjax", "gotex", "ratex"}
	type drawn struct {
		m   Math
		svg *ui.SVG
		err error
	}
	all := make([][]drawn, len(tex))
	for i := range tex {
		var fails []string
		for _, name := range names {
			var d drawn
			if d.m, d.err = renderWith(context.Background(), []string{name}, tex[i], display[i]); d.err == nil {
				if d.svg, d.err = ui.ParseSVG(d.m.At(22)); d.err == nil && len(d.svg.Unsupported()) > 0 {
					fails = append(fails, fmt.Sprintf("%s: SVG has %v", name, d.svg.Unsupported()))
				}
			}
			if d.err != nil {
				fails = append(fails, name+": "+strings.ReplaceAll(d.err.Error(), "\n", " "))
			}
			all[i] = append(all[i], d)
		}
		if len(fails) > 0 {
			t.Logf("%s\n\t%s", tex[i], strings.Join(fails, "\n\t"))
		}
	}
	const per = 16
	for at := 0; at < len(tex); at += per {
		end := min(at+per, len(tex))
		tt := ui.NewTester(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Padding(8), s.Gap(4)).Children(func() {
				row := func(cells ...func()) {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						for _, c := range cells {
							ui.Column().Style(s.Width(300)).Children(c)
						}
					})
				}
				text := func(v string) func() { return func() { ui.Text(v).Style(s.FontSize(11)) } }
				row(text("TeX"), text("MathJax"), text("go-tex/math"), text("RaTeX"))
				for i := at; i < end; i++ {
					cells := []func(){text(tex[i])}
					for _, d := range all[i] {
						cells = append(cells, func() {
							if d.err != nil {
								ui.Text("✗ "+d.err.Error()).Style(s.FontSize(10), s.TextColor(s.Palette.Danger))
								return
							}
							w, h := d.svg.Size()
							k := min(1, 290/w, 90/h)
							ui.Image(d.svg).Style(s.Width(w*k), s.Height(h*k), s.Shrink(0), s.TextColor(s.Palette.Text))
						})
					}
					row(cells...)
				}
			})
		}, 1260, 1000)
		tt.Frame()
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("sheet%d.png", at/per+1)))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

// TestEngineCost says what the engine NOTEPAD_MATH_COST takes to draw the
// formulas, in a process of its own.
func TestEngineCost(t *testing.T) {
	name := os.Getenv("NOTEPAD_MATH_COST")
	if name == "" {
		t.Skip("NOTEPAD_MATH_COST is not set")
	}
	path := os.Getenv("NOTEPAD_MATH_FORMULAS")
	if path == "" {
		path = "testdata/formulas.txt"
	}
	tex, display := formulasOf(t, path)
	runtime.GC()
	before := privateBytes()
	start := time.Now()
	renderWith(context.Background(), []string{name}, "x", false)
	first := time.Since(start)
	start = time.Now()
	drawn := 0
	for i := range tex {
		if _, err := renderWith(context.Background(), []string{name}, tex[i], display[i]); err == nil {
			drawn++
		}
	}
	all := time.Since(start)
	after := privateBytes()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	t.Logf("%s: first %v, then %d of %d formulas in %v; process memory +%.1f MB, Go heap in use %.1f MB",
		name, first.Round(100*time.Microsecond), drawn, len(tex), all.Round(100*time.Microsecond), float64(after-before)/(1<<20), float64(m.HeapAlloc)/(1<<20))
}
