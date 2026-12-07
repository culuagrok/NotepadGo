package main

import (
	"math"

	"github.com/egoist/mygo/ui"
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

// zoomed reports whether the text is not at its default size, following
// the zoom.
func (g *group) zoomed() bool {
	g.ver.Get()
	return g.fontSize != 0
}

// previewTextSize is the size of the Markdown preview's text, base at
// 100%: 0, its default, while the text is not zoomed.
func (w *workspace) previewTextSize(base float32) float32 {
	if w == nil || w.group().fontSize == 0 {
		return 0
	}
	if base == 0 {
		base = 14 // as markdown.DefaultTheme
	}
	return base * w.textSize() / defaultTextSize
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

// wheelZoom zooms with Ctrl and the wheel, or a touchpad's scroll, and
// reports whether it took the scroll, which otherwise scrolls.
func (w *workspace) wheelZoom(ev ui.ScrollEvent) bool {
	if ev.Mods&ui.Ctrl == 0 || ev.DY == 0 {
		return false
	}
	// Up, away from the user, makes it larger, as in browsers.
	if !ev.Precise {
		if ev.DY < 0 {
			w.zoomIn()
		} else {
			w.zoomOut()
		}
		return true
	}
	g := w.group()
	g.zoomScroll += ev.DY
	for ; g.zoomScroll <= -zoomScrollStep; g.zoomScroll += zoomScrollStep {
		w.zoomIn()
	}
	for ; g.zoomScroll >= zoomScrollStep; g.zoomScroll -= zoomScrollStep {
		w.zoomOut()
	}
	return true
}

// pinchZoom zooms with a touchpad's pinch.
func (w *workspace) pinchZoom(p ui.Pinch) {
	w.group().zoomScroll = 0
	w.setTextSize(w.textSize() * p.Scale)
}
