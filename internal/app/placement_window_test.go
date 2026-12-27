//go:build testbuild

package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// Windows the system moves as a display goes keep their place, and go
// back to it as the display returns.
func TestDisplaysSettled(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(nil)
	desk, sticky := g.newWorkspace(), g.newWorkspace()
	desk.add(testNote(t, filepath.Join(dir, "a.txt"), "a"), false)
	sticky.add(testNote(t, filepath.Join(dir, "b.txt"), "b"), false)
	sticky.sticky = true
	home := mygo.Rectangle{X: 200, Y: 150, Width: 400, Height: 300}
	moved := mygo.Rectangle{X: 500, Y: 300, Width: 420, Height: 320}
	var now string
	mygo.RunOnMain(func() { // where t.Fatal would end the event loop
		now = displaysKey(mygo.Screen.Displays())
		g.displays = now
		for _, w := range g.windows {
			// Last on other displays, but these have a place too.
			w.places = []place{{Displays: "others", Bounds: moved}, {Displays: now, Bounds: home}}
			showWindow(w, nil, 0, 0)
			if b := w.win.Bounds(); b != home || !w.win.IsVisible() {
				t.Errorf("sticky %v opened at %v, visible %v, want %v", w.sticky, b, w.win.IsVisible(), home)
			}

			// The displays change: where the system moves it is not kept.
			g.displays = "others"
			w.win.SetBounds(moved)
			if p, known := w.placeOn(now); !known || p.Bounds != home || g.settling == nil {
				t.Errorf("sticky %v kept %+v while the displays changed", w.sticky, p)
			}
			if g.settling != nil {
				g.settling.Stop()
			}
			g.displaysSettled()
			if b := w.win.Bounds(); b != home || g.displays != now || g.settling != nil {
				t.Errorf("sticky %v back at %v, want %v", w.sticky, b, home)
			}

			// Moved by the user, that is its place.
			w.win.SetBounds(moved)
			if p, _ := w.placeOn(now); p.Bounds != moved {
				t.Errorf("sticky %v kept %v, want %v", w.sticky, p.Bounds, moved)
			}

			// Maximized there, it is so again.
			w.places = []place{{Displays: now, Bounds: home, Maximized: true}}
			g.displaysSettled()
			if p, _ := w.placeOn(now); !w.win.IsMaximized() || p.Bounds != home || !p.Maximized {
				t.Errorf("sticky %v maximized %v, kept %+v", w.sticky, w.win.IsMaximized(), p)
			}
			w.win.Unmaximize()

			// Full screen, it waits, and leaving that is no move of the user's.
			w.places = []place{{Displays: now, Bounds: home}}
			w.win.SetFullScreen(true)
			g.displaysSettled()
			w.win.SetFullScreen(false)
			w.win.SetBounds(moved)
			if p, _ := w.placeOn(now); !w.returning || p.Bounds != home {
				t.Errorf("sticky %v kept %v leaving full screen, want %v", w.sticky, p.Bounds, home)
			}
			w.returning = false

			// Minimized, it waits until it is restored.
			w.win.SetBounds(moved)
			w.places = []place{{Displays: now, Bounds: home}}
			w.win.Minimize()
			g.displaysSettled()
			if !w.returning || w.win.Bounds() != moved {
				t.Errorf("sticky %v moved minimized", w.sticky)
			}
			w.win.Restore()
		}
	})
	for _, w := range g.windows {
		back := false
		for range 100 {
			mygo.RunOnMain(func() { back = !w.returning && w.win.Bounds() == home })
			if back {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if !back {
			t.Errorf("sticky %v did not go back once restored", w.sticky)
		}
		mygo.RunOnMain(func() { w.win.Destroy() })
	}
}
