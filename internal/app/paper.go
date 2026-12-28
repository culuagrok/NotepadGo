package app

import (
	"embed"
	"image"
	"image/color"
	"image/draw"
	"log"
	"math"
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
	for _, file := range []string{"PatrickHand-Regular.ttf", "DancingScript.ttf"} {
		data, err := stationery.ReadFile("fonts/" + file)
		if err == nil {
			err = ui.RegisterFont(data, "")
		}
		if err != nil {
			log.Println("register handwriting font:", file, err)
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
	syncMenus(n)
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
	post := w.posting(ui.Current().Post)
	sheet := ui.Column().Key("sheet").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr {
			n.ver.Get()
			if !n.paper {
				return s.Padding(0)
			}
			return s.Padding(paperTop, 6, 0, n.ws.trackedAppearance().Paper.left())
		}))
	// The editor's ScrollY is a layout value, not a signal. Invalidate the
	// sheet on scroll, drag, and key events, then read the final scroll at paint.
	scroll := ui.NewSignal[uint64](0)
	dragging := false
	lastScrollY := math.NaN()
	n.code.OnInput = func(ev editor.InputEvent) bool {
		switch ev.Kind {
		case editor.InputPointerDown:
			dragging = true
			if n.paper {
				scroll.Update(inc)
			}
		case editor.InputPointerUp:
			dragging = false
		case editor.InputPointerMove:
			if n.paper && (dragging || n.code.ScrollY() != lastScrollY) {
				scroll.Update(inc)
			}
		case editor.InputScroll, editor.InputKeyDown:
			if n.paper {
				scroll.Update(inc)
			}
		}
		taken := n.editorInput(ev)
		n.syncStripes(-1) // the lines shown before this event: the margin covers its scroll
		return taken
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
		sy := n.code.ScrollY()
		lastScrollY = sy
		baseline := paperTop + (step+metrics.Ascent-metrics.Descent)/2 + 1
		baseline -= float32(math.Mod(sy, float64(step)))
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
			tile := paperDashTile(v.Strength, p.Scale())
			for y := start; y < r.H+step; y += step {
				at := y
				if v.Pattern == "practice" {
					// Solid baseline, a light cap line and a dashed x-height.
					rule(0, y, r.W, 1, major)
					rule(0, y-step*0.60, r.W, 1, minor)
					at -= step * 0.30
				}
				for x := float32(0); x < r.W; x += tile.w {
					p.Image(tile.bmp, ui.Rect{X: r.X + x, Y: r.Y + at, W: tile.w, H: tile.h}, ui.FillBox)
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
			if tile, ok := paperDotTile(cell, d, v.Strength, p.Scale()); ok {
				for y := start - cell/2; y < r.H; y += tile.h {
					for x := origin - cell/2; x < r.W; x += tile.w {
						p.Image(tile.bmp, ui.Rect{X: r.X + x, Y: r.Y + y, W: tile.w, H: tile.h}, ui.FillBox)
					}
				}
			} else {
				dotCol := blue.Alpha(min(1, opacity*1.45))
				for y := start; y < r.H; y += cell {
					for x := origin; x < r.W; x += cell {
						p.Fill(ui.Rect{X: r.X + x - d/2, Y: r.Y + y - d/2, W: d, H: d}, dotCol, d/2)
					}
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

type paperTile struct {
	bmp  *ui.Bitmap
	w, h float32
}

type paperTileKey struct {
	kind     uint8 // 1 = dash, 2 = dot
	cellPx   int
	dotQ     int
	strength int
	scaleQ   int
}

var paperTiles = map[paperTileKey]paperTile{}

// paperDashTile returns a cached horizontal strip of 26 dashes (6 DIPs on, 4
// off) so dashed and practice rows draw in a handful of blits instead of
// hundreds of rectangles per line.
func paperDashTile(strength int, scale float32) paperTile {
	if scale <= 0 {
		scale = 1
	}
	scaleQ := int(math.Round(float64(scale * 100)))
	key := paperTileKey{kind: 1, strength: strength, scaleQ: scaleQ}
	if t, ok := paperTiles[key]; ok {
		return t
	}
	const periods = 26
	const periodDIP = 10
	const dashDIP = 6
	wDIP := float32(periods * periodDIP)
	pw := max(1, int(math.Round(float64(wDIP*scale))))
	ph := max(1, int(math.Round(float64(scale))))
	alpha := uint8(math.Round(float64(strength) * 2.55))
	col := color.NRGBA{R: 0x58, G: 0x95, B: 0xca, A: alpha}
	img := image.NewNRGBA(image.Rect(0, 0, pw, ph))
	for i := range periods {
		x0 := int(math.Round(float64(float32(i*periodDIP) * scale)))
		x1 := min(pw, int(math.Round(float64(float32(i*periodDIP+dashDIP)*scale))))
		for y := range ph {
			for x := x0; x < x1; x++ {
				img.SetNRGBA(x, y, col)
			}
		}
	}
	t := paperTile{bmp: ui.NewBitmap(img), w: wDIP, h: 1}
	if len(paperTiles) >= 32 {
		clear(paperTiles)
	}
	paperTiles[key] = t
	return t
}

// paperDotTile returns a cached block of antialiased dots tiled over ~256 DIPs
// so dot grids render in a few dozen image draws instead of thousands of fills.
func paperDotTile(cell, d float32, strength int, scale float32) (paperTile, bool) {
	if scale <= 0 {
		scale = 1
	}
	cellPx := int(math.Round(float64(cell * scale)))
	if cellPx < 4 {
		return paperTile{}, false
	}
	dotQ := int(math.Round(float64(d * scale * 10)))
	scaleQ := int(math.Round(float64(scale * 100)))
	key := paperTileKey{kind: 2, cellPx: cellPx, dotQ: dotQ, strength: strength, scaleQ: scaleQ}
	if t, ok := paperTiles[key]; ok {
		return t, true
	}
	cols := max(1, int(math.Ceil(256*float64(scale)/float64(cellPx))))
	cols = min(cols, 32)
	side := cols * cellPx
	block := image.NewNRGBA(image.Rect(0, 0, side, side))
	radius := float64(d*scale) / 2
	cx, cy := float64(cellPx)/2, float64(cellPx)/2
	maxAlpha := min(1.0, float64(strength)/100*1.45)
	for y := range cellPx {
		dy := float64(y) + 0.5 - cy
		for x := range cellPx {
			dx := float64(x) + 0.5 - cx
			dist := math.Hypot(dx, dy)
			cov := radius + 0.5 - dist
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			a := uint8(math.Round(cov * maxAlpha * 255))
			block.SetNRGBA(x, y, color.NRGBA{R: 0x58, G: 0x95, B: 0xca, A: a})
		}
	}
	for x := cellPx; x < side; x *= 2 {
		draw.Draw(block, image.Rect(x, 0, min(2*x, side), cellPx), block, image.Point{}, draw.Src)
	}
	for y := cellPx; y < side; y *= 2 {
		draw.Draw(block, image.Rect(0, y, side, min(2*y, side)), block, image.Point{}, draw.Src)
	}
	spanDIP := float32(side) / scale
	t := paperTile{bmp: ui.NewBitmap(block), w: spanDIP, h: spanDIP}
	if len(paperTiles) >= 32 {
		clear(paperTiles)
	}
	paperTiles[key] = t
	return t, true
}
