package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"notepad/internal/textfile"
)

func TestStickyLegacyFont(t *testing.T) {
	dir := t.TempDir()
	legacy := `{"version":2,"fontFamily":"Consolas","fontSize":16}`
	if err := os.WriteFile(filepath.Join(dir, "session.json"), []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	g := newGroup(newSession(dir))
	w := g.newWorkspace()
	w.restore()
	if g.normal.FontFamily != "Consolas" || g.normal.FontSize != 16 || g.sticky != g.normal {
		t.Fatalf("lost legacy settings: normal %+v, sticky %+v", g.normal, g.sticky)
	}
	sticky := g.newWorkspace()
	sticky.sticky = true
	sticky.setFont("")
	sticky.resetZoom()
	if err := w.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(newSession(dir))
	r.newWorkspace().restore()
	if r.normal != g.normal || r.sticky.FontFamily != "" || r.sticky.FontSize != 0 {
		t.Fatalf("lost sticky reset: normal %+v, sticky %+v", r.normal, r.sticky)
	}
}

func TestStickyFontIsolation(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(newSession(filepath.Join(dir, "Session")))
	desk := g.newWorkspace()
	desk.add(testNote(t, filepath.Join(dir, "draft.txt"), "draft"), false)
	sticky := desk.noteWith(testNote(t, filepath.Join(dir, "todo.txt"), "todo"))
	main := ui.NewTester(desk.view, 900, 480)
	defer main.Close()
	note := ui.NewTester(sticky.view, 340, 340)
	defer note.Close()
	check := func(deskFamily string, deskSize float32, stickyFamily string, stickySize float32) {
		t.Helper()
		main.Frame()
		note.Frame()
		if f := desk.active().code.Font; f.Family != deskFamily || f.Size != deskSize {
			t.Fatalf("normal font = %v, want %q at %v", f, deskFamily, deskSize)
		}
		if f := sticky.active().code.Font; f.Family != stickyFamily || f.Size != stickySize {
			t.Fatalf("sticky font = %v, want %q at %v", f, stickyFamily, stickySize)
		}
	}
	check("", defaultTextSize, "", defaultTextSize)
	desk.setFont("Consolas")
	desk.zoomIn()
	check("Consolas", defaultTextSize+1, "", defaultTextSize)
	sticky.setFont("Arial")
	sticky.zoomOut()
	check("Consolas", defaultTextSize+1, "Arial", defaultTextSize-1)
	runPalette(t, main, "reset font")
	desk.resetZoom()
	check("", defaultTextSize, "Arial", defaultTextSize-1)
	sticky.setSticky(false)
	check("", defaultTextSize, "", defaultTextSize)
	sticky.setSticky(true)
	check("", defaultTextSize, "Arial", defaultTextSize-1)

	if err := desk.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	restored := newGroup(g.session)
	restored.newWorkspace().restore()
	if len(restored.windows) != 2 {
		t.Fatal("missing window after restore")
	}
	if l := restored.windows[0].active().look(); l.family != "" || l.size != defaultTextSize {
		t.Fatalf("normal font after restore: %+v", l)
	}
	if l := restored.windows[1].active().look(); l.family != "Arial" || l.size != defaultTextSize-1 {
		t.Fatalf("sticky font after restore: %+v", l)
	}
}

// A tab opened as a sticky note goes to a window of its own, which shows
// its text under a bar with its name and a pin, with no tabs and no status
// bar; made a window again, it has them back.
func TestStickyNote(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(nil)
	w := g.newWorkspace()
	w.add(testNote(t, filepath.Join(dir, "a.txt"), "first\n"), false)
	b := testNote(t, filepath.Join(dir, "todo.txt"), "buy milk\n")
	w.add(b, false)

	w.stickyNote(b)
	if len(g.windows) != 2 || len(w.notes) != 1 {
		t.Fatalf("%d windows, %d tabs left, want 2 and 1", len(g.windows), len(w.notes))
	}
	nw := g.windows[1]
	if !nw.sticky || nw.active() != b || b.ws != nw {
		t.Fatalf("the note is not alone in a sticky note: sticky %v", nw.sticky)
	}

	tt := ui.NewTester(nw.view, 340, 340)
	tt.Frame()
	if !tt.HasText("todo.txt") || !tt.HasText("Code editor") {
		t.Errorf("the note lacks its name or editor: %q", tt.Texts())
	}
	if tt.HasText("Saved") || tt.HasText("UTF-8") {
		t.Errorf("a sticky note shows the status bar: %q", tt.Texts())
	}
	if b.code.LineNumbers != editor.LineNumbersOff || !b.code.SoftWrap {
		t.Error("a sticky note numbers its lines, or does not wrap them")
	}
	nw.setPinned(true)
	tt.Frame()
	if !nw.pinned {
		t.Error("the pin does not keep the note on top")
	}
	nw.setSticky(false)
	tt.Frame()
	if b.code.LineNumbers != editor.LineNumbersOn {
		t.Error("the window does not number lines again")
	}
	if !tt.HasText("Saved") {
		t.Errorf("the window lacks its status bar again: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if o := tt.OwnedWrites(); len(o) > 0 {
		t.Errorf("signals written while the view is made: %v", o)
	}

	// The only tab of its window makes the window itself a note.
	w.stickyNote(w.notes[0])
	if !w.sticky || len(g.windows) != 2 {
		t.Errorf("the only tab did not make its window a note: sticky %v, %d windows", w.sticky, len(g.windows))
	}
}

// answerOpen has askOpenInNote answer c, counting the questions, for the
// rest of the test.
func answerOpen(t *testing.T, c openChoice) *int {
	asked := new(int)
	prev := askOpenInNote
	askOpenInNote = func(*workspace, []string, string) openChoice { *asked++; return c }
	t.Cleanup(func() { askOpenInNote = prev })
	return asked
}

// storeFile writes a file of text name in dir, and returns its path.
func storeFile(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if _, err := textfile.Store(path, textfile.File{Text: name + "\n", Encoding: textfile.DefaultEncoding, EOL: "lf"}); err != nil {
		t.Fatal(err)
	}
	return path
}

// Ctrl+N in a sticky note makes another note, and a file opened in a new
// note takes the place of its empty document without asking.
func TestStickyNoteNewAndEmpty(t *testing.T) {
	dir := t.TempDir()
	asked := answerOpen(t, openCancel)
	g := newGroup(nil)
	w := g.newWorkspace()
	w.add(testNote(t, filepath.Join(dir, "a.txt"), "a\n"), false)
	w.sticky, w.color = true, "green"

	w.newTab()
	if len(w.notes) != 1 || len(g.windows) != 2 {
		t.Fatalf("Ctrl+N in a note: %d tabs, %d windows", len(w.notes), len(g.windows))
	}
	nw := g.windows[1]
	if !nw.sticky || nw.color != "green" || len(nw.notes) != 1 {
		t.Fatalf("the new note: sticky %v, color %q, %d documents", nw.sticky, nw.color, len(nw.notes))
	}
	p := storeFile(t, dir, "b.txt")
	nw.open([]string{p})
	if *asked != 0 || len(nw.notes) != 1 || nw.active().path != p {
		t.Errorf("the file did not take the empty note's place: asked %d, %d documents", *asked, len(nw.notes))
	}
	// A file open already shows where it is, asking nothing.
	nw.open([]string{filepath.Join(dir, "a.txt")})
	if *asked != 0 || len(g.windows) != 2 || len(nw.notes) != 1 {
		t.Errorf("a file open already: asked %d, %d windows", *asked, len(g.windows))
	}
}

// A file opened from a note with a document asks: in a new note, the
// note's color, or in place of the document, or not at all.
func TestStickyNoteAsksHowToOpen(t *testing.T) {
	for _, tc := range []struct {
		choice            openChoice
		windows           int
		replaced, newNote bool
	}{
		{openCancel, 1, false, false},
		{openNewNote, 3, false, true},
		{openReplace, 2, true, true},
	} {
		dir := t.TempDir()
		asked := answerOpen(t, tc.choice)
		g := newGroup(nil)
		w := g.newWorkspace()
		a := testNote(t, filepath.Join(dir, "a.txt"), "a\n")
		w.add(a, false)
		w.sticky, w.color = true, "pink"
		b, c := storeFile(t, dir, "b.txt"), storeFile(t, dir, "c.txt")

		w.open([]string{b, c})
		if *asked != 1 {
			t.Errorf("choice %d: asked %d times, want once", tc.choice, *asked)
		}
		if len(g.windows) != tc.windows {
			t.Errorf("choice %d: %d windows, want %d", tc.choice, len(g.windows), tc.windows)
		}
		if replaced := w.active().path == b && w.indexOf(a) < 0; replaced != tc.replaced || len(w.notes) != 1 {
			t.Errorf("choice %d: the note shows %s of %d documents", tc.choice, w.active().path, len(w.notes))
		}
		if o, n := g.find(c); tc.newNote != (n != nil && o != w && o.sticky && o.color == "pink") {
			t.Errorf("choice %d: c.txt in a new pink note: %v", tc.choice, n != nil)
		}
	}
}

// A note holding several documents counts them on its bar.
func TestStickyNoteCountsDocuments(t *testing.T) {
	dir := t.TempDir()
	w := newGroup(nil).newWorkspace()
	w.add(testNote(t, filepath.Join(dir, "a.txt"), "a\n"), false)
	w.sticky = true
	tt := ui.NewTester(w.view, 340, 300)
	tt.Frame()
	if tt.HasText("1/1") || tt.HasText("1/2") {
		t.Errorf("a note of one document counts them: %q", tt.Texts())
	}
	w.add(testNote(t, filepath.Join(dir, "b.txt"), "b\n"), false)
	tt.Frame()
	if !tt.HasText("2/2") {
		t.Errorf("the note does not count its documents: %q", tt.Texts())
	}
	w.cycle(1)
	tt.Frame()
	if !tt.HasText("1/2") {
		t.Errorf("Ctrl+Tab in the note: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if o := tt.OwnedWrites(); len(o) > 0 {
		t.Errorf("signals written while the view is made: %v", o)
	}
}

// The session keeps a sticky note, pinned, and where it was.
func TestSessionKeepsStickyNotes(t *testing.T) {
	dir := t.TempDir()
	sess := newSession(filepath.Join(dir, "Session"))
	g := newGroup(sess)
	w := g.newWorkspace()
	w.add(testNote(t, filepath.Join(dir, "a.txt"), "a\n"), false)
	nw := g.newWorkspace()
	nw.add(testNote(t, filepath.Join(dir, "note.txt"), "n\n"), false)
	nw.sticky, nw.pinned, nw.color = true, true, "pink"
	if err := g.saveSessionNow(); err != nil {
		t.Fatal(err)
	}

	g2 := newGroup(sess)
	w2 := g2.newWorkspace()
	w2.restore()
	if len(g2.windows) != 2 {
		t.Fatalf("%d windows restored, want 2", len(g2.windows))
	}
	if a, b := g2.windows[0], g2.windows[1]; a.sticky || a.pinned || !b.sticky || !b.pinned || b.color != "pink" {
		t.Errorf("sticky, pinned, color: %v %v, %v %v %q; want false false, true true pink", a.sticky, a.pinned, b.sticky, b.pinned, b.color)
	}
}
