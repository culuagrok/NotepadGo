package app

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestReopenClosedTab(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(nil)
	w := g.newWorkspace()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		w.add(testNote(t, filepath.Join(dir, name), name), false)
	}
	tt := ui.NewTester(w.view, 900, 400)
	defer tt.Close()
	tt.Frame()
	b := w.notes[1]
	w.choose(b)
	tt.Frame()
	tt.Type("typed ")
	tt.Frame()
	text := b.text()
	if !b.edited {
		t.Fatal("not edited")
	}
	w.remove(b) // as Don't Save does
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	tt.Frame()
	if len(w.notes) != 3 || w.active() != b || w.cur != 1 || b.text() != text || !b.edited {
		t.Fatalf("tabs=%d cur=%d text=%q", len(w.notes), w.cur, b.text())
	}
	if !b.code.Buffer.Undo() || b.text() != "b.txt" {
		t.Fatalf("undo gave %q", b.text())
	}
	tt.Frame()
	// The last closed comes back first, and with none left nothing happens.
	c, a := w.notes[2], w.notes[0]
	w.remove(a)
	w.remove(c)
	w.reopenClosed()
	if w.active() != c {
		t.Fatal("not the last one closed")
	}
	w.reopenClosed()
	w.reopenClosed()
	if len(w.notes) != 3 || w.notes[0] != a {
		t.Fatalf("%d tabs", len(w.notes))
	}
}

func TestReopenClosedOpenAgain(t *testing.T) {
	dir := t.TempDir()
	w := newGroup(nil).newWorkspace()
	path := filepath.Join(dir, "a.txt")
	old := testNote(t, path, "saved")
	w.add(old, false)
	w.add(testNote(t, filepath.Join(dir, "b.txt"), "b"), false)
	old.setText("unsaved")
	old.updateEdited()
	w.remove(old)
	w.openNow([]string{path})
	w.reopenClosed()
	n := w.active()
	if n.path != "" || n.text() != "unsaved" || !n.edited || n.title() != "a.txt (unsaved copy)" || len(w.notes) != 3 {
		t.Fatalf("%q %q edited=%v tabs=%d", n.title(), n.text(), n.edited, len(w.notes))
	}
}

func TestReopenClosedPlaces(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(nil)
	w := g.newWorkspace()
	w.add(testNote(t, filepath.Join(dir, "a.txt"), "a"), false)
	sticky := w.noteWith(testNote(t, filepath.Join(dir, "s.txt"), "s"))
	sticky.color, sticky.pinned = "pink", true
	sn := sticky.active()
	sticky.closeWindow()
	if len(g.windows) != 1 {
		t.Fatalf("%d windows", len(g.windows))
	}
	w.reopenClosed()
	if len(g.windows) != 2 {
		t.Fatalf("the note did not come back")
	}
	if nw := g.windows[1]; !nw.sticky || !nw.pinned || nw.color != "pink" || nw.active() != sn {
		t.Fatalf("%+v", nw)
	}
	// A document closed in a note still open goes back to that note.
	nw := g.windows[1]
	nw.closeTab(sn, nil)
	if len(nw.notes) != 1 || nw.active() == sn {
		t.Fatal("the note did not stay open")
	}
	nw.reopenClosed()
	if len(g.windows) != 2 || len(nw.notes) != 1 || nw.active() != sn {
		t.Fatalf("%d windows, %d documents", len(g.windows), len(nw.notes))
	}
	// An empty document is not kept, and only so many are.
	w.remove(w.untitledNote())
	for range maxClosedTabs + 5 {
		n := w.untitledNote()
		n.setText("x")
		w.add(n, false)
		w.remove(n)
	}
	e := w.untitledNote()
	w.add(e, false)
	w.remove(e)
	if len(g.closedTabs) != maxClosedTabs || slices.ContainsFunc(g.closedTabs, func(c closedTab) bool { return c.n == e }) {
		t.Fatalf("%d kept", len(g.closedTabs))
	}
}

// A shortcut chosen before these commands had default keys stays, and the
// rest of the file still loads.
func TestLateDefaultKeysYield(t *testing.T) {
	m := newKeymap()
	key := func(id string) string {
		if ks := m.active[id]; len(ks) > 0 {
			return ks[0].text()
		}
		return ""
	}
	search, reopen := key("find.allNotes"), key("file.reopenClosed")
	if search == "" || reopen == "" {
		t.Fatal("no default keys")
	}
	file := keyFile{Version: 1, Bindings: []keyEntry{{Command: "view.paper", Keys: []string{search}}}}
	got, err := m.resolve(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.active["find.allNotes"]) != 0 || len(got.active["file.reopenClosed"]) != 1 || got.active["view.paper"][0].text() != search {
		t.Fatalf("%v %v", got.active["find.allNotes"], got.active["view.paper"])
	}
	// Two commands given one key in the file are still an error.
	file.Bindings = append(file.Bindings, keyEntry{Command: "find.allNotes", Keys: []string{search}})
	if _, err := m.resolve(file); err == nil {
		t.Fatal("a conflict in the file passed")
	}
}
