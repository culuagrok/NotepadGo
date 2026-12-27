package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

// testNote returns the note of a file holding text, as it was read.
func testNote(t *testing.T, path, text string) *note {
	t.Helper()
	f := textfile.File{Text: text, Encoding: textfile.DefaultEncoding, EOL: "lf"}
	st, err := textfile.Store(path, f)
	if err != nil {
		t.Fatal(err)
	}
	return newNote(path, f, st)
}

// The window shows a tab for each document: clicking one, or Ctrl+Tab,
// shows its text; typing marks it; + adds an untitled tab and × closes
// one. NOTEPAD_SNAPSHOT=<file.png> saves the frame.
func TestTabs(t *testing.T) {
	dir := t.TempDir()
	w := newGroup(nil).newWorkspace()
	w.add(testNote(t, filepath.Join(dir, "alpha.txt"), "first file\n"), false)
	w.add(testNote(t, filepath.Join(dir, "beta.md"), "# second\n"), false)
	w.choose(w.notes[0])
	tt := ui.NewTester(w.view, 900, 400)
	tt.Frame()
	for _, want := range []string{"alpha.txt", "beta.md", "11 characters"} {
		if !tt.HasText(want) {
			t.Fatalf("the window lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("beta.md"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if w.cur != 1 || !tt.HasText("9 characters") {
		t.Fatalf("after clicking beta.md: tab %d, %q", w.cur, tt.Texts())
	}
	tt.Key(ui.Ctrl, ui.KeyTab)
	tt.Frame()
	if w.cur != 0 {
		t.Fatalf("Ctrl+Tab showed tab %d, want 0", w.cur)
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyTab)
	tt.Frame()
	if w.cur != 1 {
		t.Fatalf("Ctrl+Shift+Tab showed tab %d, want 1", w.cur)
	}

	// Typing edits the tab shown, and only it; undoing leaves it unedited.
	tt.Frame()
	tt.Type("x")
	tt.Frame()
	tt.Frame()
	if b := w.notes[1]; !b.edited || b.text() == "# second\n" || w.notes[0].edited {
		t.Fatalf("after typing: edited %v %v, text %q", w.notes[0].edited, b.edited, b.text())
	}
	tt.MoveTo(ui.Point{X: 450, Y: 250}) // off the tab, whose close button shows × under the pointer
	tt.Frame()
	if !tt.HasText("●") {
		t.Fatalf("an edited tab has no dot: %q", tt.Texts())
	}
	tt.Key(ui.Ctrl, ui.KeyZ)
	tt.Frame()
	tt.Frame()
	if w.notes[1].edited {
		t.Fatalf("undo leaves the tab edited: %q", w.notes[1].text())
	}

	if err := tt.Click("+"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if len(w.notes) != 3 || w.cur != 2 || !tt.HasText("Untitled 1") {
		t.Fatalf("after +: %d tabs, tab %d, %q", len(w.notes), w.cur, tt.Texts())
	}
	if out := os.Getenv("NOTEPAD_SNAPSHOT"); out != "" {
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	// × closes the first tab, which has no unsaved changes.
	if err := tt.Click("×"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if len(w.notes) != 2 || tt.HasText("alpha.txt") {
		t.Fatalf("after ×: %d tabs, %q", len(w.notes), tt.Texts())
	}
	if w.active().name != "Untitled 1" {
		t.Fatalf("closing another tab changed the tab shown to %q", w.active().title())
	}
}

// Closing the last tab leaves an untitled one; a file opened in it, empty,
// takes its place.
func TestRemoveAndReplace(t *testing.T) {
	w := newGroup(nil).newWorkspace()
	w.newTab()
	w.remove(w.notes[0])
	if len(w.notes) != 1 || w.notes[0].path != "" {
		t.Fatalf("after closing the last tab: %d tabs", len(w.notes))
	}
	path := filepath.Join(t.TempDir(), "a.txt")
	w.openNow([]string{path}) // can't be read: nothing changes
	if len(w.notes) != 1 || w.notes[0].path != "" {
		t.Fatalf("a missing file opened: %d tabs", len(w.notes))
	}
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.openNow([]string{path, path})
	if len(w.notes) != 1 || w.notes[0].path != path || w.notes[0].text() != "hello" {
		t.Fatalf("the file does not replace the empty tab, once: %d tabs, %q", len(w.notes), w.notes[0].path)
	}
	w.newTab()
	w.newTab()
	if a, b := w.notes[1].name, w.notes[2].name; a != "Untitled 1" || b != "Untitled 2" {
		t.Fatalf("untitled names %q, %q", a, b)
	}
	w.cur = 1
	w.remove(w.notes[0])
	if w.active().name != "Untitled 1" {
		t.Fatalf("closing a tab before the one shown shows %q", w.active().title())
	}
}

// The session brings the tabs back as they were: files, unsaved text,
// untitled documents with theirs, and the tab shown. A file changed in
// between comes back in conflict, and the backups of closed tabs go.
func TestSession(t *testing.T) {
	dir := t.TempDir()
	sdir := filepath.Join(dir, "Session")
	w := newGroup(newSession(sdir)).newWorkspace()
	saved := testNote(t, filepath.Join(dir, "saved.txt"), "on disk\n")
	changed := testNote(t, filepath.Join(dir, "changed.txt"), "original\n")
	changed.setText("my edit\n")
	changed.setLineEnding("crlf")
	untitled := newNote("", untitledFile(), textfile.Stamp{})
	untitled.name = "Untitled 3"
	untitled.setText("scratch notes")
	untitled.updateEdited()
	empty := newNote("", untitledFile(), textfile.Stamp{})
	empty.name = "Untitled 4"
	for _, n := range []*note{saved, changed, untitled, empty} {
		w.add(n, false)
	}
	w.choose(untitled)
	if err := w.saveSessionNow(); err != nil {
		t.Fatal(err)
	}

	// Another program writes changed.txt while the app is closed.
	if err := os.WriteFile(changed.path, []byte("theirs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := newGroup(newSession(sdir)).newWorkspace()
	r.restore()
	if len(r.notes) != 3 {
		t.Fatalf("restored %d tabs, want 3 (the empty untitled one is dropped)", len(r.notes))
	}
	a, b, c := r.notes[0], r.notes[1], r.notes[2]
	if a.path != saved.path || a.text() != "on disk\n" || a.edited || a.conflict {
		t.Errorf("saved tab: %q %q edited %v conflict %v", a.path, a.text(), a.edited, a.conflict)
	}
	if b.path != changed.path || b.text() != "my edit\n" || !b.edited || !b.conflict || b.lineEnding != "crlf" || b.saved.Text != "theirs\n" {
		t.Errorf("edited tab: %q %q edited %v conflict %v eol %q saved %q", b.path, b.text(), b.edited, b.conflict, b.lineEnding, b.saved.Text)
	}
	if c.path != "" || c.name != "Untitled 3" || c.text() != "scratch notes" || !c.edited {
		t.Errorf("untitled tab: %q %q edited %v", c.name, c.text(), c.edited)
	}
	if r.active() != c {
		t.Errorf("the tab shown is %q, want Untitled 3", r.active().title())
	}
	if c.id != untitled.id {
		t.Errorf("the untitled tab's id changed")
	}

	// Saving and closing tabs removes their backups.
	if _, err := os.Stat(r.group().session.backupPath(c.id)); err != nil {
		t.Fatal(err)
	}
	r.remove(c)
	b.saved, b.stamp = b.content(), textfile.Stamp{}
	b.updateEdited()
	r.saveSessionNow()
	entries, err := os.ReadDir(r.group().session.backupDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("backups left: %v", entries)
	}
	again := newGroup(newSession(sdir)).newWorkspace()
	again.restore()
	if len(again.notes) != 2 || again.notes[1].edited {
		t.Errorf("after saving and closing: %d tabs", len(again.notes))
	}
}

// A file keeps its encoding and line endings when it is written and read
// again.
func TestStoreAndLoadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.txt")
	f := textfile.File{Text: "héllo\nwörld\n", Encoding: "utf-16le", EOL: "crlf"}
	st, err := textfile.Store(path, f)
	if err != nil {
		t.Fatal(err)
	}
	got, st2, err := textfile.Load(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if got != f || st != st2 {
		t.Fatalf("read back %+v %v, want %+v %v", got, st2, f, st)
	}
	if textfile.ChangedOnDisk(path, st) {
		t.Fatal("an unchanged file is changed")
	}
	if err := os.WriteFile(path, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !textfile.ChangedOnDisk(path, st) {
		t.Fatal("a changed file is not")
	}
	if textfile.ChangedOnDisk(filepath.Join(t.TempDir(), "gone.txt"), st) {
		t.Fatal("a missing file is changed")
	}
}

func TestFileArgs(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got := fileArgs([]string{"-psn_0_1", "a.txt", "missing.txt", dir, ""}, dir)
	if len(got) != 1 || got[0] != filepath.Join(dir, "a.txt") {
		t.Fatalf("fileArgs = %q", got)
	}
}

// Files dropped on the window open in tabs, the empty untitled tab giving
// its place to the first; a folder dropped with them opens in Explorer.
// While they are dragged over it, the window says it would open them.
func TestDropFiles(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.md")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("text of "+filepath.Base(p)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w := newGroup(nil).newWorkspace()
	w.newTab()
	tt := ui.NewTester(w.view, 900, 400)
	tt.Frame()
	if !tt.DragFiles(ui.Point{X: 450, Y: 250}) {
		t.Fatal("the window does not take files dragged over the editor")
	}
	tt.Frame()
	if !tt.HasText("Drop to open") {
		t.Fatalf("no hint while files are dragged over: %q", tt.Texts())
	}
	tt.DragFilesOut()
	tt.Frame()
	if tt.HasText("Drop to open") {
		t.Fatal("the hint stays once the files are dragged out")
	}
	if !tt.DropFiles(ui.Point{X: 450, Y: 250}, a, dir, b) {
		t.Fatal("the window did not take the dropped files")
	}
	waitFor(t, tt, "the mixed drop", func() bool { return len(w.notes) == 2 && tt.HasText("a.txt") })
	if len(w.notes) != 2 || w.notes[0].path != a || w.notes[1].path != b || w.active() != w.notes[1] {
		t.Fatalf("after the drop: %d tabs, %q", len(w.notes), tt.Texts())
	}
	if tt.HasText("Drop to open") || !tt.HasText("a.txt") || !tt.HasText("b.md") {
		t.Fatalf("after the drop the window shows %q", tt.Texts())
	}
	waitFor(t, tt, "the folder dropped with them does not show", func() bool { return w.explorer().root == dir && tt.HasText("Hide Explorer") })
	// A file open already is shown, not opened again.
	tt.DropFiles(ui.Point{X: 100, Y: 200}, a)
	tt.Frame()
	tt.Frame()
	if len(w.notes) != 2 || w.active() != w.notes[0] {
		t.Fatalf("dropping an open file: %d tabs, tab %d", len(w.notes), w.cur)
	}
}
