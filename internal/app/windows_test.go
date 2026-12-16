package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

// dragTab drags the tab named name to (x, y) and lets it go there.
func dragTab(t *testing.T, tt *ui.Tester, name string, x, y float32) {
	t.Helper()
	r, ok := tt.Find(name)
	if !ok {
		t.Fatalf("no tab %q: %q", name, tt.Texts())
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.MoveTo(ui.Point{X: cx + 10, Y: cy + 10})
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Release(ui.Point{X: x, Y: y})
	tt.Frame()
	tt.Frame()
}

func names(w *workspace) []string {
	var s []string
	for _, n := range w.notes {
		s = append(s, n.title())
	}
	return s
}

// A tab dropped on another takes its place; one dropped past the last
// tab goes last.
func TestTabDragReorder(t *testing.T) {
	dir := t.TempDir()
	w := newGroup(nil).newWorkspace()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		w.add(testNote(t, filepath.Join(dir, name), name), false)
	}
	w.choose(w.notes[1])
	tt := ui.NewTester(w.view, 900, 400)
	tt.Frame()
	c, _ := tt.Find("c.txt")
	dragTab(t, tt, "a.txt", c.X+c.W/2, c.Y+c.H/2)
	if got := names(w); !slices.Equal(got, []string{"b.txt", "c.txt", "a.txt"}) || w.active().title() != "a.txt" {
		t.Fatalf("after dropping a.txt on c.txt: %q, showing %q", got, w.active().title())
	}
	b, _ := tt.Find("b.txt")
	dragTab(t, tt, "b.txt", 700, b.Y+b.H/2) // the bar, past the tabs
	if got := names(w); !slices.Equal(got, []string{"c.txt", "a.txt", "b.txt"}) {
		t.Fatalf("after dropping b.txt past the tabs: %q", got)
	}
}

// A tab let go past the window's edge opens in a window of its own; the
// window's only tab stays, as its window moves; one let go within the
// window, over the text, stays where it was.
func TestTearOut(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(nil)
	w := g.newWorkspace()
	a := testNote(t, filepath.Join(dir, "a.txt"), "a")
	b := testNote(t, filepath.Join(dir, "b.txt"), "b")
	w.add(a, false)
	w.add(b, false)
	tt := ui.NewTester(w.view, 900, 400)
	tt.Frame()
	dragTab(t, tt, "b.txt", 450, 250)
	if len(g.windows) != 1 || len(w.notes) != 2 {
		t.Fatalf("a tab let go over the text: %d windows, tabs %q", len(g.windows), names(w))
	}
	dragTab(t, tt, "b.txt", 450, 600)
	if len(g.windows) != 2 {
		t.Fatalf("a tab let go past the edge: %d windows", len(g.windows))
	}
	nw := g.windows[1]
	if !slices.Equal(names(w), []string{"a.txt"}) || !slices.Equal(names(nw), []string{"b.txt"}) || b.ws != nw || g.target() != nw {
		t.Fatalf("after tearing b.txt out: %q and %q", names(w), names(nw))
	}
	if !tt.HasText("a.txt") || tt.HasText("b.txt") {
		t.Fatalf("the first window shows %q", tt.Texts())
	}
	dragTab(t, tt, "a.txt", 450, 600)
	if len(g.windows) != 2 || !slices.Equal(names(w), []string{"a.txt"}) {
		t.Fatalf("tearing out the only tab: %d windows, %q", len(g.windows), names(w))
	}
	// The torn-out tab works in its window.
	tt2 := ui.NewTester(nw.view, 900, 400)
	tt2.Frame()
	if !tt2.HasText("b.txt") || !tt2.HasText("1 characters") {
		t.Fatalf("the new window shows %q", tt2.Texts())
	}
}

// A tab moved to another window joins its tabs; a window whose last tab
// leaves closes, and one closed closes its tabs.
func TestMoveBetweenWindows(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(nil)
	w1, w2 := g.newWorkspace(), g.newWorkspace()
	a := testNote(t, filepath.Join(dir, "a.txt"), "a")
	b := testNote(t, filepath.Join(dir, "b.txt"), "b")
	c := testNote(t, filepath.Join(dir, "c.txt"), "c")
	w1.add(a, false)
	w1.add(b, false)
	w2.add(c, false)
	w1.moveTo(b, w2)
	if !slices.Equal(names(w1), []string{"a.txt"}) || !slices.Equal(names(w2), []string{"c.txt", "b.txt"}) || w2.active() != b || b.ws != w2 {
		t.Fatalf("after moving b.txt: %q and %q", names(w1), names(w2))
	}
	w1.moveTo(a, w2)
	if len(g.windows) != 1 || g.windows[0] != w2 || !w1.closed || len(w2.notes) != 3 {
		t.Fatalf("after moving the last tab: %d windows, %q", len(g.windows), names(w2))
	}
	w3 := g.newWorkspace()
	w3.newTab()
	w3.closeWindow()
	if len(g.windows) != 1 || !w3.closed {
		t.Fatalf("after closing a window: %d windows", len(g.windows))
	}
}

// A file open in another window is shown there, not opened again, and
// untitled documents are numbered across windows.
func TestOpenAcrossWindows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	g := newGroup(nil)
	w1, w2 := g.newWorkspace(), g.newWorkspace()
	w2.add(testNote(t, path, "a"), false)
	w1.newTab()
	w1.openNow([]string{path})
	if len(w1.notes) != 1 || w1.notes[0].path != "" || len(w2.notes) != 1 {
		t.Fatalf("opening a file another window has: %q and %q", names(w1), names(w2))
	}
	w2.newTab()
	if got := w2.active().name; got != "Untitled 2" {
		t.Fatalf("the second window's untitled tab is %q", got)
	}
}

// The session keeps every window with its tabs, and reads the one window
// of version 1.
func TestSessionWindows(t *testing.T) {
	dir := t.TempDir()
	sdir := filepath.Join(dir, "Session")
	g := newGroup(newSession(sdir))
	w1, w2 := g.newWorkspace(), g.newWorkspace()
	w1.add(testNote(t, filepath.Join(dir, "a.txt"), "a"), false)
	w2.add(testNote(t, filepath.Join(dir, "b.txt"), "b"), false)
	scratch := newNote("", untitledFile(), textfile.Stamp{})
	scratch.name = "Untitled 1"
	scratch.setText("scratch")
	scratch.updateEdited()
	w2.add(scratch, false)
	w2.cur = 0
	empty := g.newWorkspace()
	empty.newTab() // nothing to keep
	if err := g.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(newSession(sdir))
	rw := r.newWorkspace()
	rw.restore()
	if len(r.windows) != 2 {
		t.Fatalf("restored %d windows, want 2", len(r.windows))
	}
	if !slices.Equal(names(rw), []string{"a.txt"}) || !slices.Equal(names(r.windows[1]), []string{"b.txt", "Untitled 1"}) {
		t.Fatalf("restored %q and %q", names(rw), names(r.windows[1]))
	}
	if r2 := r.windows[1]; r2.cur != 0 || r2.notes[1].text() != "scratch" || !r2.notes[1].edited || r2.notes[1].ws != r2 {
		t.Fatalf("the second window: tab %d, %q", r2.cur, r2.notes[1].text())
	}

	v1 := filepath.Join(dir, "v1")
	if err := os.MkdirAll(v1, 0o755); err != nil {
		t.Fatal(err)
	}
	js := `{"version": 1, "active": 0, "tabs": [{"id": "x", "path": ` + quote(filepath.Join(dir, "a.txt")) + `, "encoding": "utf-8", "eol": "lf"}]}`
	if err := os.WriteFile(filepath.Join(v1, "session.json"), []byte(js), 0o644); err != nil {
		t.Fatal(err)
	}
	o := newGroup(newSession(v1)).newWorkspace()
	o.restore()
	if len(o.group().windows) != 1 || !slices.Equal(names(o), []string{"a.txt"}) {
		t.Fatalf("a version 1 session: %d windows, %q", len(o.group().windows), names(o))
	}
}

func quote(s string) string {
	b := []byte{'"'}
	for _, r := range s {
		if r == '\\' || r == '"' {
			b = append(b, '\\')
		}
		b = append(b, string(r)...)
	}
	return string(append(b, '"'))
}
