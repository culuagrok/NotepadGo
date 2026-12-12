package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Ctrl and the wheel zoom the text of every tab, over the editor and
// elsewhere; the wheel alone scrolls. The status bar shows the zoom, and
// clicking it restores the default.
func TestZoom(t *testing.T) {
	dir := t.TempDir()
	w := newGroup(nil).newWorkspace()
	long := ""
	for range 200 {
		long += "a line of text\n"
	}
	w.add(testNote(t, filepath.Join(dir, "a.txt"), long), false)
	w.add(testNote(t, filepath.Join(dir, "b.txt"), "b\n"), false)
	w.choose(w.notes[0])
	tt := ui.NewTester(w.view, 900, 400)
	tt.Frame()
	tt.Wheel(ui.Point{X: 450, Y: 200}, 0, 100, false, 0)
	tt.Frame()
	if w.appearance().FontSize != 0 {
		t.Fatalf("the wheel alone zoomed to %v", w.appearance().FontSize)
	}
	tt.HoldModifiers(ui.Ctrl)
	tt.Wheel(ui.Point{X: 450, Y: 200}, 0, -100, false, ui.Ctrl) // over the editor, which can scroll
	tt.Wheel(ui.Point{X: 450, Y: 200}, 0, -100, false, ui.Ctrl)
	tt.Frame()
	if w.textSize() != defaultTextSize+2 || w.active().code.Font.Size != defaultTextSize+2 {
		t.Fatalf("two notches up: size %v, editor %v", w.textSize(), w.active().code.Font.Size)
	}
	if !tt.HasText("115%") {
		t.Fatalf("the status bar lacks the zoom: %q", tt.Texts())
	}
	tt.Wheel(ui.Point{X: 450, Y: 20}, 0, 100, false, ui.Ctrl) // over the tabs
	tt.Frame()
	if w.textSize() != defaultTextSize+1 {
		t.Fatalf("a notch down over the tabs: size %v", w.textSize())
	}
	// A touchpad's scroll zooms a step per zoomScrollStep.
	tt.Wheel(ui.Point{X: 450, Y: 200}, 0, -zoomScrollStep/2, true, ui.Ctrl)
	tt.Wheel(ui.Point{X: 450, Y: 200}, 0, -zoomScrollStep/2, true, ui.Ctrl)
	tt.Frame()
	if w.textSize() != defaultTextSize+2 {
		t.Fatalf("a touchpad's scroll up: size %v", w.textSize())
	}
	tt.HoldModifiers(0)
	tt.Pinch(ui.Point{X: 450, Y: 200}, 2)
	tt.Frame()
	if w.textSize() != 2*(defaultTextSize+2) {
		t.Fatalf("a pinch: size %v", w.textSize())
	}
	// The other tab shows its text at the same size.
	w.cycle(1)
	tt.Frame()
	if got := w.active().code.Font.Size; got != w.textSize() {
		t.Fatalf("the other tab's text is %v, want %v", got, w.textSize())
	}
	w.setTextSize(1000)
	if w.textSize() != maxTextSize {
		t.Fatalf("size %v past the limit", w.textSize())
	}
	tt.Frame()
	if err := tt.Click("Restore default zoom"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if w.appearance().FontSize != 0 || tt.HasText("100%") {
		t.Fatalf("after restoring: size %v, %q", w.appearance().FontSize, tt.Texts())
	}
}

// The session keeps the zoom.
func TestZoomSession(t *testing.T) {
	sdir := filepath.Join(t.TempDir(), "Session")
	w := newGroup(newSession(sdir)).newWorkspace()
	w.add(testNote(t, filepath.Join(t.TempDir(), "a.txt"), "a"), false)
	w.zoom(3)
	if err := w.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(newSession(sdir)).newWorkspace()
	r.restore()
	if r.textSize() != defaultTextSize+3 {
		t.Fatalf("restored size %v", r.textSize())
	}
}
