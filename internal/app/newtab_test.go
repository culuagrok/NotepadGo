package app

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
)

// A new tab opens right after the tab shown, not after the last one.
func TestNewTabNextToCurrent(t *testing.T) {
	dir := t.TempDir()
	w := newGroup(nil).newWorkspace()
	a := testNote(t, filepath.Join(dir, "a.txt"), "a")
	b := testNote(t, filepath.Join(dir, "b.txt"), "b")
	c := testNote(t, filepath.Join(dir, "c.txt"), "c")
	w.add(a, false)
	w.add(b, false)
	w.add(c, false)
	w.choose(a)
	w.newTab()
	n := w.active()
	if got := slices.Index(w.notes, n); got != 1 || w.cur != 1 {
		t.Fatalf("new tab at %d (shown %d), want 1", got, w.cur)
	}
	if w.notes[0] != a || w.notes[2] != b || w.notes[3] != c {
		t.Fatalf("tabs out of order: %v", tabNames(w))
	}
	w.choose(c)
	w.newTab()
	if w.cur != 4 || len(w.notes) != 5 {
		t.Fatalf("a new tab from the last one goes at %d of %d", w.cur, len(w.notes))
	}
}

func tabNames(w *workspace) []string {
	var names []string
	for _, n := range w.notes {
		names = append(names, n.title())
	}
	return names
}

// File > New Note Mode chooses how new tabs and sticky notes open, and
// the session keeps it; opened files keep their own.
func TestNewNoteMode(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(newSession(filepath.Join(dir, "Session")))
	w := g.newWorkspace()
	w.newTab()
	if n := w.active(); n.preview || n.paper {
		t.Fatalf("a plain new tab: preview %v, paper %v", n.preview, n.paper)
	}
	g.setNewMode(modeMarkdown)
	w.newTab()
	if n := w.active(); !n.preview || n.paper || !n.liveOn() {
		t.Fatalf("a Markdown new tab: preview %v, paper %v", n.preview, n.paper)
	}
	g.setNewMode(modePaper)
	w.newTab()
	if n := w.active(); !n.paper || n.preview {
		t.Fatalf("a paper new tab: preview %v, paper %v", n.preview, n.paper)
	}
	nw := w.noteWith(w.untitledNote())
	if !nw.active().paper {
		t.Fatal("a new sticky note does not open on paper")
	}
	w.open([]string{writeFile(t, dir, "plain.txt", "x")})
	if n := w.active(); n.paper || n.preview {
		t.Fatalf("an opened file takes the new note mode: preview %v, paper %v", n.preview, n.paper)
	}
	if err := g.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(g.session)
	r.newWorkspace().restore()
	if r.newMode != modePaper {
		t.Fatalf("restored mode %q, want paper", r.newMode)
	}
}

func writeFile(t *testing.T, dir, name, text string) string {
	t.Helper()
	n := testNote(t, filepath.Join(dir, name), text)
	return n.path
}

// View > Sticky Note on a window with several tabs makes only the tab
// shown a sticky note; Back to tabs puts it after the tab shown there.
func TestStickyToggleMovesOnlyShownTab(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(nil)
	w := g.newWorkspace()
	a := testNote(t, filepath.Join(dir, "a.txt"), "a")
	b := testNote(t, filepath.Join(dir, "b.txt"), "b")
	c := testNote(t, filepath.Join(dir, "c.txt"), "c")
	w.add(a, false)
	w.add(b, false)
	w.add(c, false)
	w.choose(b)
	w.toggleSticky()
	if w.sticky || len(w.notes) != 2 || len(g.windows) != 2 {
		t.Fatalf("window sticky %v with %d tabs, %d windows; want a note of b alone", w.sticky, len(w.notes), len(g.windows))
	}
	note := g.windows[1]
	if !note.sticky || len(note.notes) != 1 || note.active() != b {
		t.Fatalf("the note shows %v", tabNames(note))
	}
	w.choose(a)
	g.focus(w)
	note.toggleSticky()
	if len(g.windows) != 1 || !note.closed {
		t.Fatalf("%d windows, the note closed %v", len(g.windows), note.closed)
	}
	if got := tabNames(w); !slices.Equal(got, []string{"a.txt", "b.txt", "c.txt"}) || w.active() != b || b.ws != w {
		t.Fatalf("tabs %v, shown %v", got, w.active().title())
	}
	// Alone, a window becomes the note, and back, as before.
	solo := newGroup(nil).newWorkspace()
	solo.add(testNote(t, filepath.Join(dir, "d.txt"), "d"), false)
	solo.toggleSticky()
	if !solo.sticky {
		t.Fatal("a window's only tab did not make it a note")
	}
	solo.toggleSticky()
	if solo.sticky {
		t.Fatal("a note with no window with tabs did not become one")
	}
}

// Paper Mode is in the View menu; the palette lists it once.
func TestPaletteListsPaperModeOnce(t *testing.T) {
	w := newGroup(nil).newWorkspace()
	w.newTab()
	var a actions
	w.menuCommands(&a, appMenuItems("system"), "")
	if !slices.ContainsFunc(a.items, func(c command.Item) bool { return c.Title == "Paper Mode" }) {
		t.Fatal("the View menu lacks Paper Mode")
	}
	var all actions
	all.add("view.paper", "Paper Mode", "", "", ui.KeyShortcut{Mods: ui.Cmd | ui.Alt, Key: ui.KeyP}, w.togglePaper)
	w.menuCommands(&all, appMenuItems("system"), "")
	k := 0
	for _, c := range all.items {
		if c.Title == "Paper Mode" {
			k++
		}
	}
	if k > 1 {
		t.Fatalf("the palette lists Paper Mode %d times", k)
	}
}
