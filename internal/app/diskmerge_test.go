package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

// rewrite writes text to path as another program does, with a stamp
// that differs from the one before.
func rewrite(t *testing.T, path, text string) {
	t.Helper()
	before, _ := os.Stat(path)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if before != nil {
		later := before.ModTime().Add(2e9)
		os.Chtimes(path, later, later)
	}
}

// type edits n's text as typing does.
func typeText(n *note, text string) {
	n.code.Buffer.Set(text)
	n.syncText()
}

// A change another program makes to a file is read again into a tab
// without unsaved changes, and merged into one with them, as one step of
// undo.
func TestWatchMerges(t *testing.T) {
	dir := t.TempDir()
	w := newGroup(nil).newWorkspace()
	plain := testNote(t, filepath.Join(dir, "plain.txt"), "one\n")
	edited := testNote(t, filepath.Join(dir, "edited.txt"), "a\nb\nc\nd\ne\n")
	w.add(plain, false)
	w.add(edited, false)
	typeText(edited, "A\nb\nc\nd\ne\n")

	rewrite(t, plain.path, "two\n")
	rewrite(t, edited.path, "a\nb\nc\nd\nE\n")
	w.applyDisk(probeDisk(w.diskProbes()))

	if plain.text() != "two\n" || plain.edited {
		t.Errorf("the unedited tab: %q, edited %v", plain.text(), plain.edited)
	}
	if edited.text() != "A\nb\nc\nd\nE\n" || !edited.edited || edited.conflict || edited.notice != mergedNotice {
		t.Errorf("the edited tab: %q, edited %v, conflict %v, notice %q", edited.text(), edited.edited, edited.conflict, edited.notice)
	}
	if edited.saved.Text != "a\nb\nc\nd\nE\n" || textfile.ChangedOnDisk(edited.path, edited.stamp) {
		t.Errorf("the merge does not take the file's version as saved: %q", edited.saved.Text)
	}
	// Nothing changed since: looking again does nothing.
	w.applyDisk(probeDisk(w.diskProbes()))
	if edited.text() != "A\nb\nc\nd\nE\n" {
		t.Errorf("a second look changed the text: %q", edited.text())
	}
	edited.code.Buffer.Undo()
	edited.syncText()
	if edited.text() != "A\nb\nc\nd\ne\n" {
		t.Errorf("undo leaves %q, want the text before the merge", edited.text())
	}
}

// Changes that clash put the tab in conflict, with a banner; Merge marks
// the parts that clash, after which saving no longer asks.
func TestWatchClash(t *testing.T) {
	dir := t.TempDir()
	w := newGroup(nil).newWorkspace()
	n := testNote(t, filepath.Join(dir, "clash.txt"), "a\nb\nc\n")
	w.add(n, false)
	typeText(n, "a\nmine\nc\n")
	rewrite(t, n.path, "a\ntheirs\nc\n")
	w.applyDisk(probeDisk(w.diskProbes()))
	if !n.conflict || n.text() != "a\nmine\nc\n" || n.disk.Text != "a\ntheirs\nc\n" {
		t.Fatalf("after a clash: conflict %v, text %q, disk %q", n.conflict, n.text(), n.disk.Text)
	}
	// It does not look at the same version twice.
	if probes := probeDisk(w.diskProbes()); probes[0].changed {
		t.Errorf("the version in conflict counts as a change again")
	}

	tt := ui.NewTester(w.view, 1100, 400)
	tt.Frame()
	tt.Frame()
	for _, want := range []string{"Merge", "Keep Mine", "Revert"} {
		if !tt.HasText(want) {
			t.Fatalf("the banner lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Merge"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	want := "a\n" + textfile.MarkerMine + "\nmine\n" + textfile.MarkerSep + "\ntheirs\n" + textfile.MarkerTheirs + "\nc\n"
	if n.conflict || n.text() != want {
		t.Fatalf("after Merge: conflict %v, text %q", n.conflict, n.text())
	}
	if !strings.Contains(n.notice, "1 part clash") || !tt.HasText(n.notice) {
		t.Errorf("the notice: %q, shown %v", n.notice, tt.HasText(n.notice))
	}
	if textfile.ChangedOnDisk(n.path, n.stamp) {
		t.Errorf("after Merge, saving would still find the file changed")
	}
}

// A tab restored with unsaved changes whose file changed meanwhile does
// not know what both started from: Merge marks every difference.
func TestRestoredConflictCompares(t *testing.T) {
	dir := t.TempDir()
	sdir := filepath.Join(dir, "Session")
	w := newGroup(newSession(sdir)).newWorkspace()
	n := testNote(t, filepath.Join(dir, "r.txt"), "a\nb\n")
	w.add(n, false)
	typeText(n, "a\nmine\n")
	if err := w.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	rewrite(t, n.path, "a\ntheirs\n")
	r := newGroup(newSession(sdir)).newWorkspace()
	r.restore()
	m := r.notes[0]
	if !m.conflict || !m.baseLost {
		t.Fatalf("restored: conflict %v, base lost %v", m.conflict, m.baseLost)
	}
	m.mergeMarked()
	want := "a\n" + textfile.MarkerMine + "\nmine\n" + textfile.MarkerSep + "\ntheirs\n" + textfile.MarkerTheirs
	if !strings.HasPrefix(m.text(), want) || m.conflict {
		t.Errorf("after Merge: %q", m.text())
	}
}
