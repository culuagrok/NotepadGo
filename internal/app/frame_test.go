package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// labels are the names of the workspaces of the window of w.
func labels(w *workspace) []string {
	var list []string
	for _, o := range w.group().spaces(w.frame) {
		list = append(list, o.label())
	}
	return list
}

// A folder opened beside other work gets a workspace of the same window,
// whose bar switches between the two; each keeps its tabs and folder.
func TestFolderOpensWorkspace(t *testing.T) {
	notes, at := planFolder(t)
	g := newGroup(nil)
	w := g.newWorkspace()
	w.newTab()
	tt := ui.NewTester(w.view, 1000, 600)
	tt.Frame()
	tt.Type("draft")
	tt.Frame()
	if _, ok := tt.Find("Add workspace"); ok {
		t.Fatal("one workspace shows the bar")
	}
	w.explorer().openFolder(notes, "")
	waitFor(t, tt, "the folder did not open", func() bool { return len(g.windows) == 2 })
	nw := g.target()
	if nw == w || nw.frame != w.frame || len(g.frames()) != 1 || nw.explorer().root != notes || !nw.fronts() || w.fronts() {
		t.Fatalf("opened in %q, %d windows", labels(nw), len(g.frames()))
	}
	if got := labels(w); !slices.Equal(got, []string{"Drafts", "Notes"}) {
		t.Fatalf("the bar has %q", got)
	}
	if w.explorer().root != "" || w.active().text() != "draft" {
		t.Fatalf("the draft changed: %q", w.active().text())
	}
	nw.openNow([]string{at("Notes/Projects/app.md")})
	tt.Frame()
	if !tt.HasText("app.md") || !tt.HasText("Drafts") {
		t.Fatalf("the window shows %q", tt.Texts())
	}

	// The bar shows the draft again, with the keyboard in its editor.
	if err := tt.Click("Drafts, unsaved changes"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if g.target() != w || tt.HasText("app.md") {
		t.Fatalf("the window shows %q", tt.Texts())
	}
	tt.Type("!")
	tt.Frame()
	if got := w.active().text(); got != "draft!" {
		t.Fatalf("typed into %q", got)
	}

	// Opened again, the folder comes back rather than opening twice.
	w.explorer().openFolder(notes, "")
	waitFor(t, tt, "the folder did not come back", func() bool { return g.target() == nw })
	if len(g.windows) != 2 {
		t.Fatalf("%d workspaces", len(g.windows))
	}

	g.openFoldersIn = folderNew
	nw.explorer().openFolder(at("Elsewhere"), "")
	waitFor(t, tt, "no new window", func() bool { return len(g.windows) == 3 })
	if len(g.frames()) != 2 || len(labels(w)) != 2 {
		t.Fatalf("%d windows, the first with %q", len(g.frames()), labels(w))
	}
}

// A file opens in the workspace whose folder holds it, whichever asked: the
// innermost folder, unless the one asked from holds it too.
func TestFileOpensInWorkspaceOfItsFolder(t *testing.T) {
	notes, at := planFolder(t)
	putFiles(t, filepath.Dir(notes), "Notes2/other.md", "Notes/Projects/more.md", "Notes/top.md")
	g := newGroup(nil)
	drafts := g.newWorkspace()
	drafts.newTab()
	drafts.active().code.Buffer.Reset("draft")
	drafts.active().syncText()
	outer, inner := drafts.newSpace(), drafts.newSpace()
	outer.explorer().root = notes
	inner.explorer().root = at("Notes/Projects")
	open := func(from *workspace, name string, want *workspace) {
		t.Helper()
		g.focus(from)
		from.open([]string{at(name)})
		if o, n := g.find(at(name)); n == nil || o != want || want.active() != n || g.target() != want || !want.fronts() {
			t.Fatalf("%s: drafts %q, Notes %q, Projects %q", name, names(drafts), names(outer), names(inner))
		}
	}
	open(drafts, "Notes/top.md", outer)
	open(drafts, "Notes/Projects/app.md", inner)
	open(outer, "Notes/Projects/more.md", outer)
	open(drafts, "Notes2/other.md", drafts) // only starts like Notes
	open(inner, "Elsewhere/far.md", inner)
	// Opened again, a file shows where it is.
	open(drafts, "Notes/Projects/more.md", outer)
	if got := names(outer); !slices.Equal(got, []string{"top.md", "more.md"}) {
		t.Fatalf("Notes has %q", got)
	}

	// Files the system opens, several at once, each go to their own.
	g.focus(drafts)
	g.openFiles([]string{at("Elsewhere/near-far.md"), at("Notes/Archive/ideas.md")})
	if g.target() != outer || outer.active().title() != "ideas.md" || drafts.active().title() != "near-far.md" {
		t.Fatalf("drafts %q, Notes %q", names(drafts), names(outer))
	}

	// A folder in another window counts too; a sticky note's does not.
	other := g.newWorkspace()
	other.newTab()
	open(other, "Notes/.hidden/secret.md", outer)
	outer.explorer().root = ""
	other.explorer().root, other.sticky = notes, true
	open(drafts, "Notes/node_modules/dep.md", drafts)
}

func TestCycleAndCloseWorkspaces(t *testing.T) {
	g := newGroup(nil)
	a := g.newWorkspace()
	a.newTab()
	b, c := a.newSpace(), a.newSpace()
	if got := labels(a); !slices.Equal(got, []string{"Drafts", "Drafts 2", "Drafts 3"}) || g.target() != c {
		t.Fatalf("the bar has %q", got)
	}
	c.cycleSpace(1)
	if g.target() != a {
		t.Fatal("the last did not go round to the first")
	}
	a.cycleSpace(-1)
	if g.target() != c {
		t.Fatal("the first did not go round to the last")
	}
	g.focus(b)
	a.closeSpace() // not the one shown
	if g.target() != b || !a.closed || len(g.windows) != 2 {
		t.Fatal("closing another workspace changed the one shown")
	}
	b.closeSpace()
	if g.target() != c || !c.fronts() || len(g.windows) != 1 {
		t.Fatal("closing the one shown does not show the one beside it")
	}
	c.closeSpace()
	if c.closed {
		t.Fatal("the only workspace closed")
	}
}

// Closing one of two windows closes all its workspaces; closing the last
// keeps them.
func TestCloseWindowOfWorkspaces(t *testing.T) {
	g := newGroup(newSession(filepath.Join(t.TempDir(), "Session")))
	a := g.newWorkspace()
	a.newTab()
	b := a.newSpace()
	other := g.newWorkspace()
	other.newTab()
	quits := 0
	g.quit = func() { quits++ }
	b.closing(&mygo.CloseEvent{})
	if !a.closed || !b.closed || other.closed || !slices.Equal(g.windows, []*workspace{other}) {
		t.Fatalf("%d workspaces left", len(g.windows))
	}
	other.newSpace().closing(&mygo.CloseEvent{})
	if len(g.windows) != 2 || quits != 0 {
		t.Fatalf("closing the last window left %d workspaces, quit %d times", len(g.windows), quits)
	}
	note := g.newWorkspace()
	note.newTab()
	note.sticky = true
	other.closing(&mygo.CloseEvent{})
	if len(g.windows) != 3 || quits != 1 {
		t.Fatalf("closing the last window with tabs left %d workspaces, quit %d times", len(g.windows), quits)
	}
}

// The session keeps which workspaces share a window, and which one shows.
func TestSessionWorkspaces(t *testing.T) {
	dir := t.TempDir()
	sdir := filepath.Join(dir, "Session")
	g := newGroup(newSession(sdir))
	tab := func(w *workspace, name string) {
		w.add(testNote(t, filepath.Join(dir, name), name), true)
	}
	a, x := g.newWorkspace(), g.newWorkspace()
	tab(a, "a.txt")
	tab(x, "x.txt")
	b := a.newSpace()
	tab(b, "b.txt")
	tab(a.newSpace(), "c.txt")
	g.focus(b)
	g.focus(x)
	if err := g.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(newSession(sdir))
	r.newWorkspace().restore()
	fs := r.frames()
	if len(fs) != 2 || len(r.windows) != 4 {
		t.Fatalf("restored %d windows, %d workspaces", len(fs), len(r.windows))
	}
	var got []string
	for _, w := range r.spaces(fs[0]) {
		got = append(got, names(w)...)
	}
	if !slices.Equal(got, []string{"a.txt", "b.txt", "c.txt"}) || !slices.Equal(names(r.front(fs[0])), []string{"b.txt"}) {
		t.Fatalf("restored %q, showing %q", got, names(r.front(fs[0])))
	}
	if d := r.desk(); d != r.front(fs[0]) {
		t.Fatalf("files would open in %q", names(d))
	}
}

// A note made of a workspace leaves its window, and goes back to it.
func TestStickyWorkspace(t *testing.T) {
	notes, _ := planFolder(t)
	g := newGroup(nil)
	a := g.newWorkspace()
	a.newTab()
	b := a.newSpace()
	b.explorer().openFolder(notes, "")
	home := a.frame
	b.toggleSticky()
	if !b.sticky || b.frame == home || a.shared() || !a.fronts() {
		t.Fatal("the note still shares the window")
	}
	b.toggleSticky()
	if b.sticky || b.frame != home || !b.fronts() || b.explorer().root != notes {
		t.Fatal("the note did not go back to its window")
	}
	// With that window gone, it gets one of its own.
	b.toggleSticky()
	a.dispose()
	b.toggleSticky()
	if b.sticky || b.frame == home || len(g.windows) != 1 {
		t.Fatal("the note went back to a window that closed")
	}
}

func TestWorkspaceLeavesWindow(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(nil)
	a := g.newWorkspace()
	a.newTab()
	b := a.newSpace()
	n := testNote(t, filepath.Join(dir, "b.txt"), "b")
	b.add(n, true)
	b.moveToOwnWindow(nil)
	if b.frame == a.frame || !a.fronts() || g.target() != b || len(g.frames()) != 2 {
		t.Fatal("the workspace did not move")
	}
	// The only tab of a workspace, dragged out of a window that has others,
	// takes a window along with it.
	c := a.newSpace()
	m := testNote(t, filepath.Join(dir, "c.txt"), "c")
	c.add(m, true)
	c.tearOut(m, mygo.Point{X: 5000, Y: 5000})
	if !c.closed || m.ws.frame == a.frame || a.shared() || g.target() != m.ws {
		t.Fatal("the tab did not tear out")
	}
	// A file open in a workspace that doesn't show is brought.
	d := a.newSpace()
	d.add(testNote(t, filepath.Join(dir, "d.txt"), "d"), true)
	g.focus(a)
	a.openNow([]string{filepath.Join(dir, "d.txt")})
	if !d.fronts() || g.target() != d {
		t.Fatal("the workspace that has the file does not show")
	}
}

// The menu of a button acts on its workspace, not on the one shown.
func TestWorkspaceMenu(t *testing.T) {
	g := newGroup(nil)
	a := g.newWorkspace()
	a.newTab()
	b, c := a.newSpace(), a.newSpace()
	tt := ui.NewTester(a.view, 900, 500)
	tt.Frame()
	choose := func(button, item string) {
		t.Helper()
		if err := tt.RightClick(button); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.ChooseMenuItem(item); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
	}
	choose("Drafts 2", "Close Workspace")
	if !b.closed || !c.fronts() || len(g.windows) != 2 {
		t.Fatal("the menu closed another workspace")
	}
	choose("Drafts", "Move to New Window")
	if a.frame == c.frame || !c.fronts() || g.target() != a {
		t.Fatal("the menu moved another workspace")
	}
	if _, ok := tt.Find("Add workspace"); ok {
		t.Fatal("the bar shows with one workspace left")
	}
}

// A tab let go over a workspace while closing it asks to save is asked about
// too, rather than going with it.
func TestDropWhileClosing(t *testing.T) {
	g := newGroup(nil)
	a := g.newWorkspace()
	a.newTab()
	b := a.newSpace()
	other := g.newWorkspace()
	other.newTab()
	draft := func(w *workspace, text string) *note {
		n := w.active()
		n.setText(text)
		n.updateEdited()
		return n
	}
	draft(b, "one")
	late := draft(other, "two")
	old := askToSave
	t.Cleanup(func() { askToSave = old })
	asked := make(chan string)
	answers := make(chan answer)
	askToSave = func(_ *workspace, name string, _ bool) answer {
		asked <- name
		return <-answers
	}
	b.closeSpace()
	<-asked
	other.moveTo(late, b)
	answers <- answerDiscard
	if name := <-asked; name != late.name || late.text() != "two" {
		t.Fatalf("asked about %q, want %q", name, late.name)
	}
	answers <- answerCancel
	for deadline := time.Now().Add(5 * time.Second); late.closing && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	if b.closed || b.active() != late {
		t.Fatal("the tab dropped went with the workspace")
	}
}

// A folder still opening goes on while another workspace shows.
func TestSwitchWhileFolderOpens(t *testing.T) {
	notes, _ := planFolder(t)
	g := newGroup(nil)
	a := g.newWorkspace()
	a.newTab()
	a.active().setText("draft")
	b := a.newSpace()
	b.active().setText("other")
	g.focus(a)
	tt := ui.NewTester(a.view, 900, 500)
	tt.Frame()
	x := a.explorer()
	read, release := x.read, make(chan struct{})
	x.read = func(ctx context.Context, dir string, root bool) ([]treeItem, error) {
		<-release
		return read(ctx, dir, root)
	}
	x.openFolder(notes, "")
	g.focus(b)
	tt.Frame()
	close(release)
	waitFor(t, tt, "the folder was given up", func() bool { return g.target().explorer().root == notes })

	// Opening for a window the user left, it doesn't become the one files
	// open in.
	other := g.newWorkspace()
	other.newTab()
	g.focus(other)
	if nw := a.newSpace(); !nw.fronts() || g.target() != other || g.desk() != other {
		t.Fatal("a window in the background took the place of the one in use")
	}
}

// A folder restored in a workspace not shown yet is known by another path.
func TestUnreadFolderByAnotherPath(t *testing.T) {
	notes, _ := planFolder(t)
	g := newGroup(nil)
	a := g.newWorkspace()
	a.newTab()
	b := a.newSpace()
	x := b.explorer()
	x.root, x.shown = notes, true // as restore leaves it
	g.focus(a)
	link := filepath.Join(t.TempDir(), "link")
	if !makeLink(t, notes, link) {
		t.Skip("no links here")
	}
	a.explorer().openFolder(link, "")
	if g.target() != b || len(g.windows) != 2 || x.root != notes {
		t.Fatalf("the folder opened again: %q", labels(a))
	}
}

// Taking away a workspace that doesn't show leaves the one that does.
func TestDisposeHiddenFocused(t *testing.T) {
	g := newGroup(nil)
	a := g.newWorkspace()
	b, c := g.newWorkspace(), g.newWorkspace()
	b.frame, c.frame = a.frame, a.frame
	c.showing = c
	a.dispose() // g.focused, as the first made
	if !c.fronts() || g.target() != c {
		t.Fatal("another workspace shows")
	}
}

// A button dropped on another takes its place, one dropped past them goes
// last, and one let go past the window's edge gets a window.
func TestDragWorkspaces(t *testing.T) {
	notes, _ := planFolder(t)
	sdir := filepath.Join(t.TempDir(), "Session")
	g := newGroup(newSession(sdir))
	a := g.newWorkspace()
	a.newTab()
	other := g.newWorkspace() // between them in the list of all
	other.newTab()
	g.focus(a)
	b, c := a.newSpace(), a.newSpace()
	a.active().setText("one")
	b.active().setText("two")
	c.explorer().openFolder(notes, "")
	tt := ui.NewTester(a.view, 900, 600)
	tt.Frame()
	want := func(what string, list ...string) {
		t.Helper()
		if got := labels(a); !slices.Equal(got, list) {
			t.Fatalf("%s: %q, want %q", what, got, list)
		}
	}
	want("at first", "Drafts", "Drafts 2", "Notes")
	place := func(name string) (x, y float32) {
		t.Helper()
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no button %q: %q", name, tt.Texts())
		}
		return r.X + r.W/2, r.Y + r.H/2
	}
	x, y := place("Drafts")
	dragTab(t, tt, "Drafts 2", x, y)
	want("dropped on the first", "Drafts 2", "Drafts", "Notes")
	if !c.fronts() || g.windows[1] != other {
		t.Fatal("changing the order changed the workspace shown, or another window")
	}
	dragTab(t, tt, "Drafts 2", x, 560)
	want("dropped past the others", "Drafts", "Notes", "Drafts 2")
	dragTab(t, tt, "Drafts 2", 500, 300)
	want("let go over the text", "Drafts", "Notes", "Drafts 2")

	// The names and the order come back.
	for _, w := range []*workspace{a, b} {
		w.active().updateEdited()
	}
	if err := g.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(newSession(sdir))
	r.newWorkspace().restore()
	if got := labels(r.windows[0]); !slices.Equal(got, []string{"Drafts", "Notes", "Drafts 2"}) {
		t.Fatalf("restored %q", got)
	}

	dragTab(t, tt, "Notes", 1200, 300)
	want("let go past the edge", "Drafts", "Drafts 2")
	if c.frame == a.frame || c.explorer().root != notes || g.target() != c || len(g.frames()) != 3 {
		t.Fatal("the workspace has no window of its own")
	}
}

func TestMergeWindows(t *testing.T) {
	notes, at := planFolder(t)
	g := newGroup(nil)
	a := g.newWorkspace()
	a.newTab()
	a.active().setText("one")
	b := g.newWorkspace()
	b.newTab()
	b.explorer().openFolder(notes, "")
	c := b.newSpace()
	c.active().setText("two")
	empty := g.newWorkspace()
	empty.newTab()
	note := g.newWorkspace()
	note.newTab()
	note.sticky, note.home = true, b.frame // made of a workspace beside b
	busy := g.newWorkspace()
	busy.newTab()
	busy.active().setText("three")
	busy.active().closing = true // its window asks whether to save
	reading := g.newWorkspace()
	reading.newTab()
	path := at("Elsewhere/app.md")
	os.WriteFile(path, []byte("read"), 0o644)
	land := reading.readForOpen(g, path, reading.openRead) // a file still being read

	g.focus(a)
	a.mergeWindows()
	if got := g.spaces(a.frame); !slices.Equal(got, []*workspace{a, b, c, reading}) || !a.fronts() || g.target() != a {
		t.Fatalf("merged into %q", labels(a))
	}
	if !empty.closed || note.closed || note.frame == a.frame || busy.frame == a.frame || len(g.frames()) != 3 {
		t.Fatalf("%d windows left", len(g.frames()))
	}
	if b.explorer().root != notes || c.active().text() != "two" {
		t.Fatal("merging changed a workspace")
	}
	if land(); reading.active().text() != "read" {
		t.Fatal("the file being read as the windows merged did not open")
	}
	if note.home != a.frame {
		t.Fatal("the note can't go back to the window that took its place")
	}
	busy.active().closing = false
	note.mergeWindows() // from a note, into the window last used
	if got := g.spaces(a.frame); len(got) != 5 || len(g.frames()) != 2 {
		t.Fatalf("merged into %q", labels(a))
	}
}

func TestInitials(t *testing.T) {
	for name, want := range map[string]string{"mygo-notepad": "MN", "Notes": "NO", ".github": "GI", "x": "X", "Ảnh cưới": "ẢC", "C:\\": "C", "__": "__"} {
		if got := initials(name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}
