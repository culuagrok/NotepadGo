package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// Where a window is, as the session keeps it, and where it opens again.
// Each window has a place for every set of displays it was shown on: when
// a display is unplugged the system moves its windows to one that is left,
// and when it is back they return to where they were, whether NotepadGo
// ran all along or was started anew in between.
//
// Windows parks a minimized window far off every display, at (-32000,
// -32000): kept as its place, the window would open there next time, in
// the taskbar but not on the screen.

// lostWidth and lostHeight are the largest a window saved while minimized
// can be: the smallest a sticky note gets. Its real size was not kept.
const lostWidth, lostHeight = 180, 120

// deskWidth and deskHeight are the size of a new window with tabs.
const deskWidth, deskHeight = 900, 640

// maxPlaces is how many sets of displays a window keeps its place on.
const maxPlaces = 8

// displaysDelay is how long the displays must stay unchanged before the
// windows are put back: they come and go one by one, and the system moves
// windows as they do.
const displaysDelay = 700 * time.Millisecond

// place is where a window was, while the displays were those Displays
// tells (displaysKey), "" when that is not known.
type place struct {
	Displays  string         `json:"displays"`
	Bounds    mygo.Rectangle `json:"bounds"` // while not maximized
	Maximized bool           `json:"maximized,omitempty"`
}

// displaysKey tells one set of displays from another: by their places,
// sizes and scales, which a window's place depends on, in any order.
func displaysKey(displays []mygo.Display) string {
	var keys []string
	for _, d := range displays {
		b := d.Bounds
		keys = append(keys, fmt.Sprintf("%d,%d %dx%d@%g", b.X, b.Y, b.Width, b.Height, d.ScaleFactor))
	}
	slices.Sort(keys)
	return strings.Join(keys, "; ")
}

// placeOn returns the place of w on the displays of key, and whether it
// has one. Without one it is the last place w had.
func (w *workspace) placeOn(key string) (place, bool) {
	for _, p := range w.places {
		if p.Displays == key {
			return p, true
		}
	}
	if len(w.places) > 0 {
		return w.places[0], false
	}
	return place{}, false
}

// keepPlace records where the window of w is. Not while it is minimized or
// full screen, or waits to be put back, nor while the displays change: the
// system then moves windows, which is no place of theirs.
func (w *workspace) keepPlace() {
	if w.win == nil || w.returning || w.win.IsMinimized() || w.win.IsFullScreen() {
		return
	}
	g := w.group()
	displays := mygo.Screen.Displays()
	if displaysKey(displays) != g.displays {
		// A change of scale alone may come with no word of the displays.
		if g.settling == nil {
			g.displaysChanging()
		}
		return
	}
	w.keepBounds(w.win.Bounds(), w.win.IsMaximized(), displays)
}

// keepBounds records b as the place of w on the displays its group knows.
// A maximized window keeps the bounds it had on the same display, to be
// restored to, or gets some there.
func (w *workspace) keepBounds(b mygo.Rectangle, maximized bool, displays []mygo.Display) {
	if b.Width <= 0 || b.Height <= 0 {
		return
	}
	key := w.group().displays
	last, _ := w.placeOn(key)
	if maximized {
		on := displayOf(b, displays)
		if last.Bounds.Width > 0 && displayOf(last.Bounds, displays) == on {
			b = last.Bounds
		} else if on >= 0 {
			b = mygo.Rectangle{Width: deskWidth, Height: deskHeight}
			if last.Bounds.Width > 0 {
				b = last.Bounds
			}
			b = centered(b, displays[on].WorkArea, 0)
		}
	}
	w.places = slices.DeleteFunc(w.places, func(p place) bool { return p.Displays == key || p.Displays == "" })
	w.places = slices.Insert(w.places, 0, place{Displays: key, Bounds: b, Maximized: maximized})
	w.places = w.places[:min(len(w.places), maxPlaces)]
}

// displayOf returns the index of the display that shows the most of b, -1
// when none shows any.
func displayOf(b mygo.Rectangle, displays []mygo.Display) int {
	on, most := -1, 0
	for i, d := range displays {
		a := d.Bounds
		width := min(a.X+a.Width, b.X+b.Width) - max(a.X, b.X)
		height := min(a.Y+a.Height, b.Y+b.Height) - max(a.Y, b.Y)
		if width > 0 && height > 0 && width*height > most {
			on, most = i, width*height
		}
	}
	return on
}

// followDisplays puts the windows of g back as displays come and go. It is
// called before g has windows.
func (g *group) followDisplays() {
	g.displays = displaysKey(mygo.Screen.Displays())
	mygo.Screen.OnDisplaysChanged(g.displaysChanging)
}

// displaysChanging puts the windows back once the displays settled.
func (g *group) displaysChanging() {
	if g.settling != nil {
		g.settling.Stop()
	}
	var t *time.Timer
	t = time.AfterFunc(displaysDelay, func() {
		mygo.RunOnMain(func() {
			if g.settling == t { // not started again meanwhile
				g.displaysSettled()
			}
		})
	})
	g.settling = t
}

// displaysSettled puts each window where it was on the displays there are
// now. One never shown on them stays where the system has it, unless that
// is out of reach.
func (g *group) displaysSettled() {
	g.settling = nil
	displays := mygo.Screen.Displays()
	if len(displays) == 0 || g.quitting {
		return
	}
	g.displays = displaysKey(displays)
	for i, f := range g.frames() {
		w := g.front(f)
		if w.win == nil {
			continue
		}
		w.returning = false
		p, known := w.placeOn(g.displays)
		if !known {
			if w.win.IsMinimized() || w.win.IsFullScreen() {
				continue
			}
			b := w.win.Bounds()
			if maximized := w.win.IsMaximized(); !maximized {
				p = place{Bounds: reachable(b, w.sticky, i, displays)}
			} else if displayOf(b, displays) < 0 {
				p = place{Bounds: reachable(p.Bounds, w.sticky, i, displays), Maximized: true}
			} else {
				w.keepPlace()
				continue
			}
		}
		w.putBack(p)
	}
	g.touch()
}

// putBack moves the window of w to p. A minimized or full screen one goes
// there when it no longer is (restored).
func (w *workspace) putBack(p place) {
	if w.win.IsMinimized() || w.win.IsFullScreen() {
		w.returning = true
		return
	}
	b, maximized := w.win.Bounds(), w.win.IsMaximized()
	switch {
	case p.Maximized && maximized:
		displays := mygo.Screen.Displays()
		if displayOf(b, displays) != displayOf(p.Bounds, displays) {
			w.win.SetBounds(p.Bounds)
			w.win.Maximize()
		}
	case p.Maximized:
		w.win.SetBounds(p.Bounds)
		w.win.Maximize()
	case maximized || b != p.Bounds:
		w.win.SetBounds(p.Bounds)
	}
	w.keepPlace()
}

// restored puts the window of w back if the displays changed while it was
// minimized or full screen: on a later turn, as the system is still
// restoring it.
func (w *workspace) restored() {
	if !w.returning {
		return
	}
	win := w.win
	time.AfterFunc(0, func() {
		mygo.RunOnMain(func() {
			if w.win != win || w.closed || !w.returning || win.IsMinimized() || win.IsFullScreen() {
				return
			}
			w.returning = false
			g := w.group()
			if p, known := w.placeOn(g.displays); known {
				w.putBack(p)
			}
		})
	})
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
		b.Width, b.Height = deskWidth, deskHeight
		if sticky {
			b.Width, b.Height = stickyWidth, stickyHeight
		}
	}
	return centered(b, work, 32*(max(i, 0)%8))
}

// centered returns b in the middle of work, or step below and to the right
// of it, no larger than work.
func centered(b, work mygo.Rectangle, step int) mygo.Rectangle {
	b.Width, b.Height = min(b.Width, work.Width), min(b.Height, work.Height)
	b.X = work.X + min((work.Width-b.Width)/2+step, work.Width-b.Width)
	b.Y = work.Y + min((work.Height-b.Height)/2+step, work.Height-b.Height)
	return b
}
