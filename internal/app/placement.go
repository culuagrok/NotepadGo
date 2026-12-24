package app

import "github.com/egoist/mygo"

// Where a window is, as the session keeps it, and where it opens again.
// Windows parks a minimized window far off every display, at (-32000,
// -32000): kept as its place, the window would open there next time, in
// the taskbar but not on the screen.

// lostWidth and lostHeight are the largest a window saved while minimized
// can be: the smallest a sticky note gets. Its real size was not kept.
const lostWidth, lostHeight = 180, 120

// windowBounds returns where the window of w is, or, while it is
// minimized, where it was before. Nil when it had no window yet.
func (w *workspace) windowBounds() *mygo.Rectangle {
	if w.win != nil {
		w.keepBounds(w.win.Bounds(), w.win.IsMinimized())
	}
	return w.placed
}

// keepBounds records b as the place of the window of w, unless the window
// is minimized.
func (w *workspace) keepBounds(b mygo.Rectangle, minimized bool) {
	if !minimized && b.Width > 0 && b.Height > 0 {
		w.placed = &b
	}
}

// reachable returns where a window kept at b opens: there, when enough of
// it shows on a display to take hold of it, else in the middle of the
// primary display, as when the display it was on is gone. Each window
// moved so, the i-th of the app, goes a little below and to the right of
// the one before, so that none hides another.
func reachable(b mygo.Rectangle, sticky bool, i int, displays []mygo.Display) mygo.Rectangle {
	if len(displays) == 0 {
		return b
	}
	work := displays[0].WorkArea
	for _, d := range displays {
		a := d.WorkArea
		width := min(a.X+a.Width, b.X+b.Width) - max(a.X, b.X)
		height := min(a.Y+a.Height, b.Y+b.Height) - max(a.Y, b.Y)
		if width >= min(100, b.Width) && height >= min(50, b.Height) {
			return b
		}
		if d.Primary {
			work = a
		}
	}
	if b.Width <= lostWidth && b.Height <= lostHeight {
		b.Width, b.Height = 900, 640
		if sticky {
			b.Width, b.Height = stickyWidth, stickyHeight
		}
	}
	b.Width, b.Height = min(b.Width, work.Width), min(b.Height, work.Height)
	step := 32 * (max(i, 0) % 8)
	b.X = work.X + min((work.Width-b.Width)/2+step, work.Width-b.Width)
	b.Y = work.Y + min((work.Height-b.Height)/2+step, work.Height-b.Height)
	return b
}
