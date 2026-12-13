package app

import (
	"embed"
	"log"
	"math"
	"runtime"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Include both fonts and their SIL licenses in the portable app.
//
//go:embed fonts/*.ttf fonts/*-OFL.txt
var stationery embed.FS

var registerPaperFonts = sync.OnceFunc(func() {
	for _, font := range []struct{ file, family string }{
		{"PatrickHand-Regular.ttf", "Patrick Hand"},
		{"DancingScript.ttf", "Dancing Script"},
	} {
		data, err := stationery.ReadFile("fonts/" + font.file)
		if err == nil {
			// Android assigns a generated name to an unnamed font.
			family := ""
			if runtime.GOOS == "android" {
				family = font.family
			}
			err = ui.RegisterFont(data, family)
		}
		if err != nil {
			log.Println("register handwriting font:", font.file, err)
		}
	}
})

// The appearance belongs to the session. Only the mode is per document.
type paperStyle struct {
	Pattern    string     `json:"pattern"`
	Sheet      string     `json:"sheet"`
	Ink        string     `json:"ink"`
	Font       string     `json:"font"`
	Size       int        `json:"size"`
	Spacing    int        `json:"spacing"`
	Strength   int        `json:"strength"`
	Margin     bool       `json:"margin"`
	Background background `json:"background,omitzero"` // legacy sessions and paint only
}

var paperPatterns = []struct{ id, label string }{
	{"ruled", "Ruled"}, {"dashed", "Dashed"}, {"practice", "Practice"},
	{"school4", "4 ô ly"}, {"school5", "5 ô ly"}, {"seyes", "Seyès"},
	{"graph", "Grid"}, {"dots", "Dots"}, {"blank", "Blank"},
}

func defaultPaper() paperStyle {
	return paperStyle{Pattern: "ruled", Sheet: "#fffdf5", Ink: "#254792", Font: "Patrick Hand", Size: 23, Spacing: 155, Strength: 45, Margin: true}
}

func (p paperStyle) normalized() paperStyle {
	d := defaultPaper()
	if p.Size == 0 {
		return d
	}
	found := false
	for _, pat := range paperPatterns {
		if pat.id == p.Pattern {
			found = true
			break
		}
	}
	if !found {
		p.Pattern = d.Pattern
	}
	if _, err := s.ParseHex(p.Sheet); err != nil {
		p.Sheet = d.Sheet
	}
	if _, err := s.ParseHex(p.Ink); err != nil {
		p.Ink = d.Ink
	}
	p.Size = min(40, max(12, p.Size))
	p.Spacing = min(220, max(125, p.Spacing))
	p.Strength = min(100, max(10, p.Strength))
	p.Background = p.Background.normalized()
	return p
}

func (p paperStyle) lineHeight() float32 { return float32(p.Spacing) / 100 }

func (p paperStyle) theme() *editor.Theme {
	ink := s.Hex(p.Ink)
	t := &editor.Theme{
		Background: s.Transparent, Text: ink, Cursor: ink,
		Selection: s.Hex("#578edf").Alpha(0.29), InactiveSelection: s.Hex("#8296b3").Alpha(0.22),
		Occurrence: ink.Alpha(0.08), MatchingBracket: ink.Alpha(0.48),
	}
	// Highlighting remains attached to the buffer for editing and folding.
	for i := range t.Tokens {
		t.Tokens[i].Color = ink
	}
	return t
}

func (w *workspace) togglePaper() {
	if n := w.active(); n != nil {
		n.setPaper(!n.paper, !n.paper)
	}
}

func (n *note) setPaper(on, panel bool) {
	if on {
		registerPaperFonts()
	}
	n.paper, n.settingsOpen = on, on && panel
	n.movingBackground = false
	n.touchView()
	n.ws.touch()
}

func (w *workspace) setPaperFont(family string) {
	v := w.appearance().Paper
	v.Font = family
	w.setPaperStyle(v)
}

func (w *workspace) setPaperStyle(v paperStyle) {
	a := w.appearance()
	v = v.normalized()
	if a.Paper == v {
		return
	}
	a.Paper = v
	g := w.group()
	g.touch()
	g.redraw()
}

const paperTop = 20

func (p paperStyle) left() float32 {
	if p.Margin {
		return 50
	}
	return 10
}

// Paint behind the existing editor. The buffer, selection and undo stack
// stay attached even when the paper or the settings panel changes.
func (n *note) paperSheet(content func()) {
	w := n.ws
	post := ui.Current().Post
	sheet := ui.Column().Key("sheet").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr {
			n.ver.Get()
			if !n.paper {
				return s.Padding(0)
			}
			return s.Padding(paperTop, 6, 0, n.ws.trackedAppearance().Paper.left())
		}))
	// The editor's ScrollY is a layout value, not a signal. Invalidate the
	// sheet on wheel and drag events, then read the final scroll at paint.
	scroll := ui.NewSignal[uint64](0)
	n.code.OnInput = func(ev editor.InputEvent) bool {
		if n.paper && (ev.Kind == editor.InputScroll || ev.Kind == editor.InputPointerMove || ev.Kind == editor.InputPointerDown || ev.Kind == editor.InputKeyDown) {
			scroll.Update(inc)
		}
		return n.editorInput(ev)
	}
	ui.OnCleanup(func() { n.code.OnInput = nil })
	sheet.Draw(func(p *ui.Painter, r ui.Rect) {
		if w == nil {
			return
		}
		b := n.background()
		img := w.group().picture(b.Path)
		if !n.paper {
			if b.Path != "" {
				base := p.Theme().Background
				p.Fill(r, base, 0)
				b.draw(p, r, img, base)
			}
			return
		}
		style := w.appearance().Paper
		style.Background = b
		font := ui.Font{Family: n.code.Font.Family, Size: n.code.Font.Size}
		metrics := font.Metrics()
		// Match editor/view.go: each visual row is rounded to device pixels.
		scale := p.Scale()
		step := float32(math.Round(float64(font.Size*style.lineHeight()*scale))) / scale
		baseline := paperTop + (step+metrics.Ascent-metrics.Descent)/2 + 1
		baseline -= float32(math.Mod(n.code.ScrollY(), float64(step)))
		style.draw(p, r, step, baseline, style.left(), img)
	})
	sheet.Children(func() {
		content()
		if w == nil {
			return
		}
		ui.DynamicOn(func() string { return n.trackedBackground().Path }, func(path string) {
			w.group().watchPicture(path, post)
		})
		ui.Show(func() bool {
			n.ver.Get()
			return n.movingBackground && n.trackedBackground().Path != ""
		}, n.moveBackgroundView)
	})
	ui.Effect(func() {
		n.trackedBackground()
		if n.paper {
			n.code.Selection()
			scroll.Get()
		}
		sheet.Repaint()
	})
}

// draw is shared by the notebook and the miniature pattern samples.
func (v paperStyle) draw(p *ui.Painter, r ui.Rect, step, base, left float32, picture backgroundPicture) {
	if step <= 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	sheet := s.Hex(v.Sheet)
	p.Fill(r, sheet, 0)
	if picture.bitmap != nil {
		v.Background.draw(p, r, picture, sheet)
	}
	if v.Pattern == "blank" && !v.Margin {
		return
	}
	opacity := float32(v.Strength) / 100
	blue := s.Hex("#5895ca")
	major, minor := blue.Alpha(opacity), blue.Alpha(opacity*0.40)
	rule := func(x, y, w, h float32, c s.Color) {
		p.Fill(ui.Rect{X: r.X + x, Y: r.Y + y, W: w, H: h}, c, 0)
	}
	p.Clip(r, 0, func() {
		// Align a major rule just under each baseline. The two school
		// grids subdivide a writing line into four or five small squares.
		div := 1
		switch v.Pattern {
		case "school4", "seyes":
			div = 4
		case "school5":
			div = 5
		case "graph", "dots":
			div = 2
		}
		cell := step / float32(div)
		start := base - float32(math.Ceil(float64(base/step)))*step
		origin := left - float32(math.Ceil(float64(left/step)))*step
		color := func(i int) s.Color {
			if v.Pattern == "graph" {
				return blue.Alpha(opacity * 0.68)
			}
			if i%div == 0 {
				return major
			}
			return minor
		}
		switch v.Pattern {
		case "blank":
		case "dashed", "practice":
			for y := start; y < r.H+step; y += step {
				at := y
				if v.Pattern == "practice" {
					// Solid baseline, a light cap line and a dashed x-height.
					rule(0, y, r.W, 1, major)
					rule(0, y-step*0.60, r.W, 1, minor)
					at -= step * 0.30
				}
				for x := float32(0); x < r.W; x += 10 {
					rule(x, at, 6, 1, major)
				}
			}
		case "seyes":
			for y := start; y < r.H; y += step {
				rule(0, y, r.W, 1, s.Hex("#785fa3").Alpha(opacity))
				for i := 1; i < 4; i++ {
					rule(0, y+float32(i)*cell, r.W, 1, minor)
				}
			}
			for x := origin; x < r.W; x += step {
				rule(x, 0, 1, r.H, major)
			}
		case "dots":
			d := min(2.1, cell*0.12)
			for y := start; y < r.H; y += cell {
				for x := origin; x < r.W; x += cell {
					p.Fill(ui.Rect{X: r.X + x - d/2, Y: r.Y + y - d/2, W: d, H: d}, blue.Alpha(min(1, opacity*1.45)), d/2)
				}
			}
		default:
			for i := 0; start+float32(i)*cell < r.H; i++ {
				rule(0, start+float32(i)*cell, r.W, 1, color(i))
			}
			if div > 1 {
				for i := 0; origin+float32(i)*cell < r.W; i++ {
					rule(origin+float32(i)*cell, 0, 1, r.H, color(i))
				}
			}
		}
		if v.Margin {
			red := s.Hex("#d65562")
			rule(left, 0, 1, r.H, red.Alpha(0.68))
			rule(left-3, 0, 1, r.H, red.Alpha(0.28))
		}
	})
}
