package main

import (
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Zoom makes the text of every tab, in every window, larger or smaller, as Notepad++'s
// does: Ctrl and the mouse wheel anywhere in the window, a touchpad's
// pinch, and View > Zoom In (Ctrl+=), Zoom Out (Ctrl+-) and Restore
// Default Zoom (Ctrl+0). The Markdown preview follows it, the status bar
// shows it while it is not 100%, and the session keeps it.

const (
	defaultTextSize = 13 // the editor's own size, in DIPs
	minTextSize     = 6
	maxTextSize     = 72
	// zoomScrollStep is how far a precise scroll, as a touchpad's or a
	// free-spinning wheel's, goes with Ctrl held for a step of zoom.
	zoomScrollStep = 50
)

// textSize is the size of the editor's text, as the zoom makes it.
func (w *workspace) textSize() float32 {
	if w == nil || w.group().fontSize == 0 {
		return defaultTextSize
	}
	return w.group().fontSize
}

// zoomPercent is the zoom as the status bar shows it.
func (w *workspace) zoomPercent() int {
	return int(math.Round(float64(w.textSize()) / defaultTextSize * 100))
}

// setTextSize sets the size of the text, within limits.
func (w *workspace) setTextSize(size float32) {
	size = min(max(size, minTextSize), maxTextSize)
	if size == w.textSize() {
		return
	}
	g := w.group()
	g.fontSize = size
	if size == defaultTextSize {
		g.fontSize = 0
	}
	g.touch()
	g.redraw()
}

// zoom makes the text steps DIPs larger, or smaller for negative steps.
func (w *workspace) zoom(steps int) {
	w.setTextSize(float32(math.Round(float64(w.textSize()))) + float32(steps))
}

func (w *workspace) zoomIn()    { w.zoom(1) }
func (w *workspace) zoomOut()   { w.zoom(-1) }
func (w *workspace) resetZoom() { w.setTextSize(defaultTextSize) }

// zoomInput zooms with Ctrl and the wheel, and with a pinch, and leaves
// the rest of the input. The editor gives it what comes to it first
// (State.OnInput), and the window what comes elsewhere, as over the
// preview.
func (w *workspace) zoomInput(ev ui.InputEvent) bool {
	g := w.group()
	switch {
	case ev.Kind == ui.InputZoom:
		g.zoomScroll = 0
		w.setTextSize(w.textSize() * ev.Scale)
		return true
	case ev.Kind == ui.InputScroll && ev.Mods&ui.Ctrl != 0 && ev.DY != 0:
		// Up, away from the user, makes it larger, as in browsers.
		if !ev.Precise {
			if ev.DY < 0 {
				w.zoomIn()
			} else {
				w.zoomOut()
			}
			return true
		}
		g.zoomScroll += ev.DY
		for ; g.zoomScroll <= -zoomScrollStep; g.zoomScroll += zoomScrollStep {
			w.zoomIn()
		}
		for ; g.zoomScroll >= zoomScrollStep; g.zoomScroll -= zoomScrollStep {
			w.zoomOut()
		}
		return true
	}
	return false
}

// syncZoom gives n's editor and preview the size of the zoom.
func (n *note) syncZoom(c *ui.Context) {
	w := n.ws
	n.code.Font.Size = w.textSize()
	if w != nil && n.code.OnInput == nil {
		n.code.OnInput = w.zoomInput
	}
	var th *markdown.Theme
	if w != nil && w.group().fontSize != 0 {
		base := c.Theme().FontSize
		if base == 0 {
			base = 14 // as markdown.DefaultTheme
		}
		size := base * w.textSize() / defaultTextSize
		if n.md.Theme != nil && n.md.Theme.FontSize == size {
			return
		}
		th = &markdown.Theme{FontSize: size}
	}
	if th != nil || n.md.Theme != nil {
		n.md.Theme = th
	}
}
