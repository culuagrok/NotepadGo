package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

func TestCheckName(t *testing.T) {
	for name, want := range map[string][3]bool{ // valid on Windows, macOS, Linux
		"a.md": {true, true, true}, ".gitignore": {true, true, true}, "Ghi chú 日本.md": {true, true, true}, " a": {true, true, true},
		"COM10": {true, true, true}, "console.txt": {true, true, true}, "..a": {true, true, true},
		"": {}, "  ": {}, ".": {}, "..": {}, "a/b": {}, `a\b`: {}, "/a": {}, `C:\a`: {}, "../a": {}, "a\x00": {}, "a\nb": {},
		"a:b": {false, false, true}, "a?": {false, true, true}, "a*": {false, true, true}, `"a"`: {false, true, true}, "a<b>|": {false, true, true},
		"a.": {false, true, true}, "a ": {false, true, true}, "nul": {false, true, true}, "Con.txt": {false, true, true},
		"lpt1.tar.gz": {false, true, true}, "COM¹": {false, true, true}, "aux .md": {false, true, true}, "CONIN$": {false, true, true},
	} {
		for i, goos := range []string{"windows", "darwin", "linux"} {
			if err := checkName(name, goos); (err == nil) != want[i] {
				t.Errorf("%q on %s: %v", name, goos, err)
			}
		}
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A rename never replaces what is there, however it came to be there.
func TestRenameExclusive(t *testing.T) {
	dir := t.TempDir()
	at := func(n string) string { return filepath.Join(dir, n) }
	putFiles(t, dir, "a", "b", "full/x", "empty/", "other/y")
	for _, tc := range [][2]string{{"a", "b"}, {"a", "empty"}, {"a", "full"}, {"other", "empty"}, {"other", "full"}, {"other", "b"}} {
		if err := renameExclusive(at(tc[0]), at(tc[1])); !errors.Is(err, fs.ErrExist) {
			t.Errorf("%s to %s: %v", tc[0], tc[1], err)
		}
	}
	if read(t, at("a")) != "text of a" || read(t, at("b")) != "text of b" || read(t, at("other/y")) != "text of other/y" {
		t.Fatal("a refused rename changed something")
	}
	if err := renameExclusive(at("a"), at("A")); err != nil {
		t.Errorf("another case: %v", err)
	}
	if err := renameExclusive(at("other"), at("Other 2")); err != nil || read(t, at("Other 2/y")) != "text of other/y" {
		t.Errorf("a folder: %v", err)
	}
	if err := renameExclusive(at("gone"), at("new")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("an entry that is gone: %v", err)
	}
	if makeLink(t, at("full"), at("link")) {
		if err := renameExclusive(at("link"), at("link2")); err != nil || read(t, at("full/x")) != "text of full/x" {
			t.Errorf("a link: %v", err)
		}
		if info, err := os.Lstat(at("link2")); err != nil || info.IsDir() {
			t.Errorf("the link renamed is %v, %v", info, err)
		}
		os.Remove(at("link2"))
	}
	in := refer(t, dir)
	for _, folder := range []bool{false, true} {
		for _, name := range []string{"b", "full"} {
			if err := in.makeIn(name, folder); !errors.Is(err, fs.ErrExist) || read(t, at("b")) != "text of b" {
				t.Errorf("making %s, which exists: %v", name, err)
			}
		}
	}
}

// refer is the entry at path, by itself.
func refer(t *testing.T, path string) entryRef {
	t.Helper()
	r := entryRef{path: path}
	if err := r.look(); err != nil {
		t.Fatal(err)
	}
	return r
}

// opsFixture opens a folder in a window whose work runs at once.
func opsFixture(t *testing.T, names ...string) (w *workspace, x *explorer, at func(string) string, errs *[]string) {
	dir := t.TempDir()
	putFiles(t, dir, names...)
	g := newGroup(nil)
	g.openFoldersIn = folderCurrent
	w = g.newWorkspace()
	w.newTab()
	x = w.explorer()
	x.trash = func(path string) error { t.Errorf("trashed %q", path); return nil }
	errs = told(t)
	x.openFolder(dir, "")
	return w, x, func(n string) string { return filepath.Join(dir, filepath.FromSlash(n)) }, errs
}

// openHere opens files in w even when the folder of another workspace holds
// them, as dragging their tabs there does.
func openHere(t *testing.T, w *workspace, paths ...string) {
	t.Helper()
	for _, p := range paths {
		f, st, err := textfile.Load(p, "")
		if err != nil {
			t.Fatal(err)
		}
		w.add(newNote(p, f, st), true)
	}
}

func (x *explorer) submit(name string) {
	x.naming.text.Set(name)
	x.submitName()
}

func TestCreateEntries(t *testing.T) {
	w, x, at, errs := opsFixture(t, "sub/old.md", "z.md")
	x.askName(newFile, at("sub"))
	if title, _ := x.naming.title(); !x.naming.open.Peek() || title != "New file in “sub”" {
		t.Fatalf("asked %q", title)
	}
	for _, bad := range []string{"", "..", "a/b", "old.md"} {
		x.submit(bad)
		if !x.naming.open.Peek() || x.naming.problem.Peek() == "" {
			t.Fatalf("%q was taken", bad)
		}
	}
	if !strings.Contains(x.naming.problem.Peek(), "exists already") || read(t, at("sub/old.md")) != "text of sub/old.md" {
		t.Fatalf("a collision: %q", x.naming.problem.Peek())
	}
	x.submit("new.md")
	if x.naming.open.Peek() || x.chosen.Peek() != at("sub/new.md") || w.active().path != at("sub/new.md") || w.active().edited {
		t.Fatalf("after New File: chose %q, shows %q", x.chosen.Peek(), w.active().path)
	}
	wantRows(t, x, "sub", " new.md", " old.md", "z.md")
	x.askName(newFolder, x.root)
	x.submit("Folder")
	wantRows(t, x, "Folder", "sub", " new.md", " old.md", "z.md")
	if x.chosen.Peek() != at("Folder") || len(w.notes) != 1 {
		t.Fatalf("after New Folder: chose %q, tabs %q", x.chosen.Peek(), names(w))
	}
	// Canceled, or with another folder open meanwhile, nothing is made.
	x.askName(newFile, x.root)
	x.naming.close()
	x.submit("canceled.md")
	x.askName(newFile, at("sub"))
	old := x.root
	putFiles(t, old, "sub/in.md")
	x.openFolder(at("sub"), "")
	if x.naming.open.Peek() {
		t.Fatal("the question stays for a folder that closed")
	}
	x.naming.open.Set(true)
	x.submit("stale.md")
	for _, name := range []string{"canceled.md", "sub/stale.md", "stale.md"} {
		if _, err := os.Stat(filepath.Join(old, name)); err == nil {
			t.Errorf("%s was made", name)
		}
	}
	// The folder to make one in went, and another took its place.
	x.openFolder(old, "")
	x.askName(newFile, filepath.Join(old, "Folder"))
	os.Rename(filepath.Join(old, "Folder"), filepath.Join(old, "moved"))
	os.Mkdir(filepath.Join(old, "Folder"), 0o755)
	x.submit("a.md")
	if !strings.Contains(x.naming.problem.Peek(), "changed on disk") {
		t.Fatalf("a folder replaced: %q", x.naming.problem.Peek())
	}
	if len(*errs) != 0 {
		t.Errorf("told %q", *errs)
	}
}

func TestRenameEntries(t *testing.T) {
	w, x, at, errs := opsFixture(t, "dir/in/deep.md", "dirt/x.md", "a.md", "b.md")
	x.setOpen(at("dir"), true)
	x.setOpen(at("dir/in"), true)
	x.askName(renameEntry, at("a.md"))
	if x.naming.text.Peek() != "a.md" {
		t.Fatalf("the name to change is %q", x.naming.text.Peek())
	}
	x.submit("b.md")
	if !strings.Contains(x.naming.problem.Peek(), "exists already") || read(t, at("b.md")) != "text of b.md" || read(t, at("a.md")) != "text of a.md" {
		t.Fatalf("a collision: %q", x.naming.problem.Peek())
	}
	x.submit("A.md") // only its case
	if x.naming.open.Peek() || x.chosen.Peek() != at("A.md") {
		t.Fatalf("another case: %q, chose %q", x.naming.problem.Peek(), x.chosen.Peek())
	}
	// A folder stays expanded under its new name.
	x.askName(renameEntry, at("dir"))
	x.submit("renamed")
	wantRows(t, x, "dirt", "renamed", " in", "  deep.md", "A.md", "b.md")
	if x.chosen.Peek() != at("renamed") {
		t.Fatalf("chose %q", x.chosen.Peek())
	}

	// A file open below a folder keeps it; one in a folder that only starts
	// with its name does not.
	g := w.group()
	note := w.noteWith(testNote(t, at("dirt/x.md"), "x")).active()
	note.setText("changed")
	note.updateEdited()
	x.askName(renameEntry, at("dirt"))
	if x.naming.open.Peek() || len(*errs) != 1 || !strings.Contains((*errs)[0], "x.md (unsaved changes, a sticky note)") {
		t.Fatalf("a folder with an open file: %q", *errs)
	}
	os.Mkdir(at("dir"), 0o755)
	x.refresh()
	x.askName(renameEntry, at("dir"))
	if !x.naming.open.Peek() {
		t.Fatalf("a file in “dirt” keeps “dir”: %q", *errs)
	}
	// One opened while the name is typed keeps it too.
	putFiles(t, at("dir"), "late.md")
	w2 := g.newWorkspace()
	openHere(t, w2, at("dir/late.md"))
	x.submit("dir2")
	if !strings.Contains(x.naming.problem.Peek(), "late.md (another window)") {
		t.Fatalf("a file opened meanwhile: %q", x.naming.problem.Peek())
	}
	x.naming.close()
	w2.remove(w2.notes[0])
	// So does the folder of another window, or one above it.
	w2.explorer().openFolder(at("renamed/in"), "")
	for _, name := range []string{"renamed", "renamed/in"} {
		*errs = nil
		x.askName(renameEntry, at(name))
		if x.naming.open.Peek() || len(*errs) != 1 || !strings.Contains((*errs)[0], "in (another window)") {
			t.Fatalf("%s, a folder open in another window: %q", name, *errs)
		}
	}
	w2.setSticky(true) // it keeps its folder
	*errs = nil
	if x.askName(renameEntry, at("renamed")); len(*errs) != 1 {
		t.Fatal("the folder a sticky note keeps was let go")
	}
}

// Links and other names of a file do not hide that it is open.
func TestGuardThroughLinks(t *testing.T) {
	w, x, at, errs := opsFixture(t, "real/sub/a.md", "z.md")
	if !makeLink(t, at("real"), at("link")) {
		t.Skip("no links here")
	}
	x.refresh()
	w.openNow([]string{at("link/sub/a.md")})
	for _, name := range []string{"real", "real/sub", "link", "real/sub/a.md"} {
		*errs = nil
		x.askName(renameEntry, at(name))
		if x.naming.open.Peek() || len(*errs) != 1 {
			t.Errorf("%s can be renamed with a.md open through a link", name)
			x.naming.close()
		}
	}
	w.remove(w.notes[0])
	w.openNow([]string{at("real/sub/a.md")})
	*errs = nil
	if x.askName(renameEntry, at("real/sub")); x.naming.open.Peek() {
		t.Error("an open file does not keep its folder")
	}
	// The link itself is not in use: renaming it moves nothing.
	if x.askName(renameEntry, at("z.md")); !x.naming.open.Peek() {
		t.Errorf("a file apart is kept: %q", *errs)
	}
	x.naming.close()
	if runtime.GOOS == "windows" {
		if !refer(t, strings.ToUpper(at("real"))).holds(strings.ToLower(at("real/sub/a.md"))) {
			t.Error("another case")
		}
	}
	gone := refer(t, at("real"))
	if !gone.holds(at("real/missing/new.md")) || gone.holds(at("really/a.md")) {
		t.Error("files that are not there")
	}
}

func TestTrashEntries(t *testing.T) {
	w, x, at, errs := opsFixture(t, "dir/a.md", "one.md", "two.md")
	var trashed, asked []string
	fail, agree := error(nil), true
	meanwhile := func() {}
	bin := t.TempDir()
	x.trash = func(path string) error {
		if fail != nil {
			return fail
		}
		trashed = append(trashed, filepath.Base(path))
		return os.Rename(path, filepath.Join(bin, filepath.Base(path)))
	}
	old := confirmTrash
	defer func() { confirmTrash = old }()
	confirmTrash = func(_ *workspace, r entryRef) bool {
		asked = append(asked, trashDetail(r))
		meanwhile()
		return agree
	}
	agree = false
	x.trashEntry(at("one.md"))
	if len(asked) != 1 || asked[0] != at("one.md") || len(trashed) != 0 {
		t.Fatalf("canceled: asked %q, trashed %q", asked, trashed)
	}
	agree = true
	x.chosen.Set(at("one.md"))
	x.trashEntry(at("one.md"))
	wantRows(t, x, "dir", "two.md")
	if x.chosen.Peek() != at("two.md") {
		t.Fatalf("chose %q", x.chosen.Peek())
	}

	// What the system refuses stays, and is never deleted instead.
	for _, err := range []error{errors.ErrUnsupported, os.ErrPermission, errors.New("too big for the recycle bin")} {
		fail = err
		*errs = nil
		x.trashEntry(at("dir"))
		if len(*errs) != 1 || !strings.Contains((*errs)[0], plainError(err)) || read(t, at("dir/a.md")) != "text of dir/a.md" {
			t.Fatalf("%v: told %q", err, *errs)
		}
	}
	if !strings.HasPrefix(asked[len(asked)-1], at("dir")) || !strings.Contains(asked[len(asked)-1], "everything in it") {
		t.Fatalf("a folder: asked %q", asked)
	}
	fail = nil

	// Open files keep it, before the question and while it shows.
	n := len(asked)
	w.openNow([]string{at("dir/a.md")})
	x.trashEntry(at("dir"))
	if len(asked) != n {
		t.Fatal("asked to trash a folder with an open file")
	}
	w.remove(w.notes[0])
	meanwhile = func() { w.openNow([]string{at("dir/a.md")}) }
	x.trashEntry(at("dir"))
	w.remove(w.notes[0])
	// So do changes on disk: gone, or something else of its name.
	// It is made before the old one goes, as Linux gives numbers again.
	meanwhile = func() {
		putFiles(t, x.root, "two.md2")
		os.Remove(at("two.md"))
		os.Rename(at("two.md2"), at("two.md"))
	}
	putFiles(t, x.root, "keep")
	x.trashEntry(at("two.md"))
	meanwhile = func() { os.Remove(at("two.md")) }
	x.trashEntry(at("two.md"))
	wantRows(t, x, "dir", "keep")
	// And another folder open in the window by then.
	meanwhile = func() { x.openFolder(at("dir"), "") }
	x.trashEntry(at("keep"))
	meanwhile = func() {}
	if !slices.Equal(trashed, []string{"one.md"}) {
		t.Fatalf("trashed %q", trashed)
	}
	x.trashEntry(x.root) // the folder of the window itself
	if len(trashed) != 1 {
		t.Fatal("trashed the open folder")
	}
}

// Another window that shows the same folder follows.
func TestOperationsReachOtherWindows(t *testing.T) {
	w, x, at, _ := opsFixture(t, "sub/a.md")
	o := w.group().newWorkspace()
	o.newTab()
	// Older sessions can have the same folder in two windows.
	o.explorer().restore(sessionWindow{Folder: x.root, Explorer: true})
	o.explorer().sync()
	o.explorer().setOpen(at("sub"), true)
	x.askName(renameEntry, at("sub"))
	// Its folder is above: that is no use of “sub”.
	x.submit("moved")
	wantRows(t, o.explorer(), "moved", " a.md")
	x.askName(newFile, at("moved"))
	x.submit("b.md")
	wantRows(t, o.explorer(), "moved", " a.md", " b.md")
}

func TestNameDialog(t *testing.T) {
	dir := t.TempDir()
	putFiles(t, dir, "report.final.md", "taken.md")
	w := newGroup(nil).newWorkspace()
	w.newTab()
	tt := ui.NewTester(w.view, 900, 500)
	defer tt.Close()
	tt.Frame()
	x := w.explorer()
	x.openFolder(dir, "")
	waitText(t, tt, "taken.md")
	if err := tt.RightClick("report.final.md"); err != nil {
		t.Fatal(err)
	}
	if m := tt.Menu(); !slices.Contains(m, "Rename…") || !slices.Contains(m, "Move to "+trashName(runtime.GOOS)) {
		t.Fatalf("the menu: %q", m)
	}
	if err := tt.ChooseMenuItem("Rename…"); err != nil {
		t.Fatal(err)
	}
	waitText(t, tt, "Rename “report.final.md”")
	tt.Type("taken") // over the name, not its extension
	tt.Key(0, ui.KeyEnter)
	waitText(t, tt, "exists already")
	tt.Advance(time.Second)
	paperSnapshot(t, tt, "explorer-rename")
	tt.Type("2")
	tt.Frame()
	if tt.HasText("exists already") {
		t.Fatal("the problem stays as the name changes")
	}
	tt.Key(0, ui.KeyEnter)
	waitFor(t, tt, "not renamed", func() bool { return !tt.HasText("Rename “") && tt.HasText("taken2.md") })
	if x.chosen.Peek() != filepath.Join(dir, "taken2.md") || !x.focused {
		t.Fatalf("chose %q, focused %v", x.chosen.Peek(), x.focused)
	}
	tt.RightClickAt(ui.Point{X: 100, Y: 400})
	if err := tt.ChooseMenuItem("New File…"); err != nil {
		t.Fatal(err)
	}
	waitText(t, tt, "New file in")
	tt.Type("fresh.md")
	if err := tt.Click("Create"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "not made", func() bool { return w.active().path == filepath.Join(dir, "fresh.md") })
	tt.Type("hello")
	tt.Frame()
	if w.active().text() != "hello" {
		t.Fatalf("typing after New File: %q", w.active().text())
	}
	if u, o := tt.Untracked(), tt.OwnedWrites(); len(u)+len(o) > 0 {
		t.Errorf("untracked %v, writes %v", u, o)
	}
}

// A tab whose file is gone may have the only copy of its text: nothing
// takes the file's place, to be loaded over it.
func TestNamesOfOpenTabs(t *testing.T) {
	w, x, at, _ := opsFixture(t, "notes.md", "draft.md", "dir/in.md", "other/in.md")
	o := w.group().newWorkspace()
	openHere(t, o, at("notes.md"), at("dir/in.md"))
	notes, in := o.notes[0], o.notes[1]
	os.Remove(at("notes.md"))
	os.RemoveAll(at("dir"))
	x.refresh()
	try := func(action nameAction, from, name string) {
		t.Helper()
		x.askName(action, from)
		x.submit(name)
		if p := x.naming.problem.Peek(); !x.naming.open.Peek() || !strings.Contains(p, "only copy") {
			t.Errorf("%q was taken: %q", name, p)
		}
		x.naming.close()
	}
	try(newFile, x.root, "notes.md")
	try(newFolder, x.root, "notes.md")
	try(renameEntry, at("draft.md"), "notes.md")
	try(renameEntry, at("other"), "dir")
	if runtime.GOOS == "windows" {
		try(newFile, x.root, "NOTES.md")
	}
	o.applyDisk(probeDisk(o.diskProbes()))
	if notes.text() != "text of notes.md" || in.text() != "text of dir/in.md" || !notes.missing {
		t.Fatalf("the tabs have %q and %q", notes.text(), in.text())
	}
	// The folder can be made again, for the tab to be saved in.
	x.askName(newFolder, x.root)
	x.submit("dir")
	if x.naming.open.Peek() {
		t.Errorf("a folder for the tab: %q", x.naming.problem.Peek())
	}
}

func TestRenameFolderCase(t *testing.T) {
	_, x, at, _ := opsFixture(t, "dir/in/a.md")
	x.setOpen(at("dir"), true)
	x.setOpen(at("dir/in"), true)
	x.askName(renameEntry, at("dir"))
	x.submit("Dir")
	wantRows(t, x, "Dir", " in", "  a.md")
	if runtime.GOOS == "windows" { // another program does it
		if err := os.Rename(at("Dir"), at("DIR")); err != nil {
			t.Fatal(err)
		}
		x.refresh()
		wantRows(t, x, "DIR", " in", "  a.md")
	}
}
