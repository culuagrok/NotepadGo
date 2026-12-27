package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

func TestSessionKeepsPlace(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(newSession(filepath.Join(dir, "Session")))
	desk := g.newWorkspace()
	desk.add(testNote(t, filepath.Join(dir, "a.txt"), "a"), false)
	sticky := desk.noteWith(testNote(t, filepath.Join(dir, "b.txt"), "b"))

	want := mygo.Rectangle{X: 300, Y: 200, Width: 442, Height: 504}
	sticky.keepBounds(want, false, nil)
	if err := g.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(newSession(filepath.Join(dir, "Session")))
	r.newWorkspace().restore()
	if len(r.windows) != 2 || len(r.windows[1].places) != 1 || r.windows[1].places[0].Bounds != want {
		t.Fatalf("a note was not kept at %v: %+v", want, r.windows[len(r.windows)-1].places)
	}

	sticky.closeTab(sticky.active(), nil)
	if ct := g.closedTabs[len(g.closedTabs)-1]; len(ct.places) != 1 || ct.places[0].Bounds != want {
		t.Fatalf("a note closed was not kept at %v: %v", want, ct.places)
	}
}

func TestReachable(t *testing.T) {
	primary := mygo.Display{WorkArea: mygo.Rectangle{Width: 2560, Height: 1392}, Primary: true}
	right := mygo.Display{WorkArea: mygo.Rectangle{X: 2560, Width: 1920, Height: 1032}}
	left := mygo.Display{WorkArea: mygo.Rectangle{X: -1920, Width: 1920, Height: 1032}}
	parked := mygo.Rectangle{X: -32000, Y: -32000, Width: 180, Height: 120}
	for _, tt := range []struct {
		name     string
		b        mygo.Rectangle
		sticky   bool
		i        int
		displays []mygo.Display
		want     mygo.Rectangle
	}{
		{"on the second display", mygo.Rectangle{X: 2698, Y: 127, Width: 442, Height: 504}, true, 1, []mygo.Display{primary, right}, mygo.Rectangle{X: 2698, Y: 127, Width: 442, Height: 504}},
		{"on a display to the left", mygo.Rectangle{X: -1800, Y: 100, Width: 340, Height: 340}, true, 1, []mygo.Display{primary, left}, mygo.Rectangle{X: -1800, Y: 100, Width: 340, Height: 340}},
		{"partly off the screen", mygo.Rectangle{X: -200, Y: 1300, Width: 340, Height: 340}, true, 1, []mygo.Display{primary}, mygo.Rectangle{X: -200, Y: 1300, Width: 340, Height: 340}},
		{"on a display unplugged", mygo.Rectangle{X: 2698, Y: 127, Width: 442, Height: 504}, true, 0, []mygo.Display{primary}, mygo.Rectangle{X: 1059, Y: 444, Width: 442, Height: 504}},
		{"larger than the display left", mygo.Rectangle{X: 5000, Y: 0, Width: 3000, Height: 2000}, false, 3, []mygo.Display{primary}, mygo.Rectangle{Width: 2560, Height: 1392}},
		{"a note kept minimized", parked, true, 0, []mygo.Display{right, primary}, mygo.Rectangle{X: 1110, Y: 526, Width: 340, Height: 340}},
		{"the next one", parked, true, 1, []mygo.Display{primary, right}, mygo.Rectangle{X: 1142, Y: 558, Width: 340, Height: 340}},
		{"a window with tabs kept minimized", mygo.Rectangle{X: -32000, Y: -32000, Width: 160, Height: 28}, false, 0, []mygo.Display{primary}, mygo.Rectangle{X: 830, Y: 376, Width: 900, Height: 640}},
		{"no displays", parked, true, 0, nil, parked},
	} {
		if got := reachable(tt.b, tt.sticky, tt.i, tt.displays); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestPlacesByDisplays(t *testing.T) {
	left := mygo.Display{Bounds: mygo.Rectangle{Width: 2560, Height: 1440}, WorkArea: mygo.Rectangle{Width: 2560, Height: 1392}, ScaleFactor: 1, Primary: true}
	right := mygo.Display{Bounds: mygo.Rectangle{X: 2560, Width: 1920, Height: 1080}, WorkArea: mygo.Rectangle{X: 2560, Width: 1920, Height: 1032}, ScaleFactor: 1}
	both, one := []mygo.Display{left, right}, []mygo.Display{left}
	if displaysKey(both) != displaysKey([]mygo.Display{right, left}) || displaysKey(both) == displaysKey(one) {
		t.Fatal("displaysKey does not tell sets of displays apart")
	}

	dir := t.TempDir()
	g := newGroup(newSession(filepath.Join(dir, "Session")))
	desk := g.newWorkspace()
	desk.add(testNote(t, filepath.Join(dir, "a.txt"), "a"), false)
	onRight, onLeft := mygo.Rectangle{X: 2700, Y: 100, Width: 700, Height: 500}, mygo.Rectangle{X: 40, Y: 60, Width: 700, Height: 500}
	g.displays = displaysKey(both)
	desk.keepBounds(onRight, false, both)
	desk.keepBounds(mygo.Rectangle{X: 2552, Y: -8, Width: 1936, Height: 1048}, true, both)
	g.displays = displaysKey(one)
	desk.keepBounds(onLeft, false, one)
	if err := g.saveSessionNow(); err != nil {
		t.Fatal(err)
	}

	// Started on one display, the window keeps its place on both.
	r := newGroup(newSession(filepath.Join(dir, "Session")))
	w := r.newWorkspace()
	w.restore()
	if p, known := w.placeOn(displaysKey(one)); !known || p.Bounds != onLeft || p.Maximized {
		t.Errorf("on one display: %+v, %v", p, known)
	}
	if p, known := w.placeOn(displaysKey(both)); !known || p.Bounds != onRight || !p.Maximized {
		t.Errorf("on both displays: %+v, %v", p, known)
	}
	if p, known := w.placeOn("others"); known || p.Bounds != onLeft {
		t.Errorf("on others: %+v, %v", p, known)
	}

	// Maximized where it had no place: one in the middle to restore to.
	r.displays = "others"
	w.keepBounds(mygo.Rectangle{X: 2552, Y: -8, Width: 1936, Height: 1048}, true, both)
	if p, _ := w.placeOn("others"); !p.Maximized || p.Bounds != (mygo.Rectangle{X: 3170, Y: 266, Width: 700, Height: 500}) {
		t.Errorf("maximized on another display: %+v", p)
	}
	for i := range 2 * maxPlaces {
		r.displays = string(rune('a' + i))
		w.keepBounds(onLeft, false, one)
	}
	if len(w.places) != maxPlaces || w.places[0].Displays != r.displays {
		t.Errorf("kept %d places, the last on %q", len(w.places), w.places[0].Displays)
	}
}
