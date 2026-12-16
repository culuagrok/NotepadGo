package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// A document whose editor comes to show in another window, made before
// the first one closes, as a sticky note made a window again or a
// window's only tab dropped on another window, shows there once the
// first one let it go, and keeps working: a change of focus then crashed
// the app.
func TestEditorMovesBetweenWindows(t *testing.T) {
	dir := t.TempDir()
	w := newGroup(nil).newWorkspace()
	n := testNote(t, filepath.Join(dir, "a.md"), "# a\n\ntext\n")
	w.add(n, false)
	w.sticky = true
	old := ui.NewTester(w.view, 340, 340)
	old.Frame()
	w.sticky = false
	w.redraw()
	nw := ui.NewTester(w.view, 900, 400)
	nw.Frame()
	if n.holder == nil {
		t.Fatal("no window shows the editor")
	}
	old.Close()
	nw.Frame()
	if n.holder == nil {
		t.Fatal("the new window did not take the editor once the old one closed")
	}
	nw.ClickAt(ui.Point{X: 450, Y: 200})
	nw.Frame()
	r, ok := nw.Find("a.md")
	if !ok {
		t.Fatalf("the window lacks its tab: %q", nw.Texts())
	}
	nw.ClickAt(ui.Point{X: r.X + 5, Y: r.Y + r.H/2}) // the editor loses the focus
	nw.Frame()
	nw.ClickAt(ui.Point{X: 450, Y: 200})
	nw.Frame()
	nw.Type("x")
	nw.Frame()
	if n.text() == "# a\n\ntext\n" {
		t.Fatalf("typing in the new window changed nothing: %q", n.text())
	}
}

// The same, with the tab dropped on another window: the window it leaves
// closes after the other one shows it.
func TestEditorMovesWithLastTab(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(nil)
	w1, w2 := g.newWorkspace(), g.newWorkspace()
	a := testNote(t, filepath.Join(dir, "a.txt"), "a")
	b := testNote(t, filepath.Join(dir, "b.txt"), "b")
	w1.add(a, false)
	w2.add(b, false)
	t1 := ui.NewTester(w1.view, 900, 400)
	t2 := ui.NewTester(w2.view, 900, 400)
	t1.Frame()
	t2.Frame()
	w1.moveTo(a, w2)
	t2.Frame()
	t1.Close()
	t2.Frame()
	if a.holder == nil || w2.active() != a {
		t.Fatalf("the window the tab moved to does not show it: %q", t2.Texts())
	}
	t2.ClickAt(ui.Point{X: 450, Y: 200})
	t2.Frame()
	r, _ := t2.Find("b.txt")
	t2.ClickAt(ui.Point{X: r.X + 5, Y: r.Y + r.H/2})
	t2.Frame()
	t2.Frame()
}

// Files the system opens, as Explorer's Open With, go to the window with
// tabs last focused, not to a sticky note focused since; with only
// sticky notes, to a new window with tabs.
func TestSystemOpensInWindowWithTabs(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(nil)
	desk, note := g.newWorkspace(), g.newWorkspace()
	desk.add(testNote(t, filepath.Join(dir, "a.txt"), "a"), false)
	note.sticky = true
	note.add(testNote(t, filepath.Join(dir, "n.txt"), "n"), false)
	g.focus(desk)
	g.focus(note)
	p := filepath.Join(dir, "c.md")
	if err := os.WriteFile(p, []byte("# c\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := g.openFiles([]string{p}); got != desk {
		t.Fatalf("opened in the wrong window")
	}
	if !slices.Equal(names(desk), []string{"a.txt", "c.md"}) || !slices.Equal(names(note), []string{"n.txt"}) {
		t.Fatalf("after opening c.md: %q and %q", names(desk), names(note))
	}

	g2 := newGroup(nil)
	only := g2.newWorkspace()
	only.sticky = true
	only.add(testNote(t, filepath.Join(dir, "m.txt"), "m"), false)
	g2.focus(only)
	nw := g2.openFiles([]string{p})
	if nw == only || nw.sticky || !slices.Equal(names(nw), []string{"c.md"}) || !slices.Equal(names(only), []string{"m.txt"}) {
		t.Fatalf("with only a sticky note: %d windows, %q and %q", len(g2.windows), names(nw), names(only))
	}
	if g2.desk() != nw {
		t.Fatal("the new window is not the one files open in next")
	}
}

// Closing the last window with tabs, while sticky notes are open, quits
// as File > Exit does, asking nothing, the untitled documents kept for the
// next launch; closing one of two windows with tabs, or a note, closes
// it, asking to save what it holds unsaved.
func TestCloseLastWindowWithTabsQuits(t *testing.T) {
	g := newGroup(nil)
	quits := 0
	g.quit = func() { quits++ }
	desk, note := g.newWorkspace(), g.newWorkspace()
	desk.newTab()
	desk.active().code.Buffer.Reset("unsaved")
	desk.active().syncText()
	note.sticky = true
	note.newTab()
	var e mygo.CloseEvent
	desk.closing(&e)
	if quits != 1 || !e.DefaultPrevented() || len(g.windows) != 2 || len(desk.notes) != 1 {
		t.Fatalf("closing the last window with tabs: %d quits, %d windows, %d tabs", quits, len(g.windows), len(desk.notes))
	}
	other := g.newWorkspace()
	other.newTab()
	var e2 mygo.CloseEvent
	other.closing(&e2)
	if quits != 1 || !other.closed || len(g.windows) != 2 {
		t.Fatalf("closing one of two windows with tabs: %d quits, closed %v", quits, other.closed)
	}
	var e3 mygo.CloseEvent
	note.closing(&e3)
	if quits != 1 || !note.closed {
		t.Fatalf("closing a sticky note: %d quits, closed %v", quits, note.closed)
	}
}
