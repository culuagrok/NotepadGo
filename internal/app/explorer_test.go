package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// putFiles makes files below dir, and folders for names ending in "/".
func putFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("text of "+name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// waitFor runs frames until ok.
func waitFor(t *testing.T, tt *ui.Tester, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); {
		if time.Now().After(deadline) {
			t.Fatalf("%s: %q", what, tt.Texts())
		}
		time.Sleep(2 * time.Millisecond)
		tt.Frame()
	}
	tt.Frame()
	tt.Frame()
}

// rowNames are the names of the rows that show, indented by their depth.
func rowNames(x *explorer) []string {
	var out []string
	for _, it := range x.rows() {
		depth := 0
		for p := parentOf(it.path); p != x.root; p = parentOf(p) {
			depth++
		}
		out = append(out, strings.Repeat(" ", depth)+it.name)
	}
	return out
}

func wantRows(t *testing.T, x *explorer, want ...string) {
	t.Helper()
	if got := rowNames(x); !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
}

// told records what the user would be told.
func told(t *testing.T) *[]string {
	var list []string
	old := tellUser
	t.Cleanup(func() { tellUser = old })
	tellUser = func(_ *workspace, message, detail string) { list = append(list, message+"\n"+detail) }
	return &list
}

func pickFolder(t *testing.T, path string) {
	old := askFolder
	t.Cleanup(func() { askFolder = old })
	askFolder = func(*workspace) (string, error) { return path, nil }
}

// ---- The window's folder ----

func TestOpenAndCloseFolder(t *testing.T) {
	dir := t.TempDir()
	putFiles(t, dir, "notes/a.md", "other/b.md")
	notes, other := filepath.Join(dir, "notes"), filepath.Join(dir, "other")
	g := newGroup(nil)
	g.openFoldersIn = folderCurrent
	w, w2 := g.newWorkspace(), g.newWorkspace()
	w.newTab()
	w.active().setText("scratch")
	w.active().updateEdited()
	w2.newTab()
	x := w.explorer()
	errs := told(t)

	pickFolder(t, "") // canceled
	w.toggleExplorer()
	if x.root != "" || x.shown {
		t.Fatalf("a canceled picker opened %q, shown %v", x.root, x.shown)
	}
	pickFolder(t, notes)
	w.toggleExplorer()
	if x.root != notes || !x.shown {
		t.Fatalf("the picker opened %q, shown %v", x.root, x.shown)
	}
	wantRows(t, x, "a.md")
	pickFolder(t, "")
	w.openFolderDialog()
	x.openFolder(filepath.Join(dir, "missing"), "")
	x.openFolder(filepath.Join(notes, "a.md"), "")
	if x.root != notes || len(*errs) != 2 {
		t.Fatalf("a failed choice left %q, told %q", x.root, *errs)
	}
	wantRows(t, x, "a.md")

	// Hiding keeps the folder; closing forgets it. Neither touches the other
	// window or a tab.
	w2.explorer().openFolder(other, "")
	w.toggleExplorer()
	if x.shown || x.root != notes {
		t.Fatal("hiding closed the folder")
	}
	x.openFolder(other, "")
	if g.target() != w2 || x.root != notes {
		t.Fatal("the folder already open did not come to the front")
	}
	wantRows(t, w2.explorer(), "b.md")
	w.closeFolder()
	if x.root != "" || x.shown || len(x.dirs) != 0 {
		t.Fatalf("after closing: %q %v %v", x.root, x.shown, x.dirs)
	}
	if o := w2.explorer(); o.root != other || !o.shown {
		t.Fatalf("the other window has %q", o.root)
	}
	if len(w.notes) != 1 || w.notes[0].text() != "scratch" || !w.notes[0].edited {
		t.Fatalf("the tab changed: %q", names(w))
	}
}

func TestAutomaticFolderWindows(t *testing.T) {
	notes, at := planFolder(t)
	for _, tc := range []struct {
		name    string
		prepare func(*workspace)
		reuse   bool
	}{
		{"empty", func(*workspace) {}, true},
		{"unsaved", func(w *workspace) { w.active().setText("draft") }, false},
		{"file", func(w *workspace) { w.openNow([]string{at("Elsewhere/far.md")}) }, false},
		{"several tabs", func(w *workspace) { w.newTab() }, false},
		{"hidden folder", func(w *workspace) { w.explorer().openFolder(at("Elsewhere"), ""); w.toggleExplorer() }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newGroup(nil)
			w := g.newWorkspace()
			w.newTab()
			tc.prepare(w)
			initial, tab, text := w.explorer().root, w.active(), w.active().text()
			pickFolder(t, notes)
			w.openFolderDialog()
			dst := g.target()
			if (dst == w) != tc.reuse || dst.explorer().root != notes || !dst.explorer().shown {
				t.Fatalf("reuse %v, opened %q", dst == w, dst.explorer().root)
			}
			if !tc.reuse && (len(g.windows) != 2 || w.explorer().root != initial || w.active() != tab || tab.text() != text) {
				t.Fatal("opening a folder disturbed the source window")
			}
			dst.toggleExplorer()
			g.focus(w)
			count := len(g.windows)
			w.openDropped([]string{notes})
			if g.target() != dst || len(g.windows) != count || !dst.explorer().shown {
				t.Fatal("a repeated drop did not reveal the existing folder")
			}
		})
	}
}

func TestFolderWindowPreference(t *testing.T) {
	w, p := prefFixture(t)
	g := w.group()
	notes, at := planFolder(t)
	if g.openFoldersIn != folderAutomatic {
		t.Fatal(g.openFoldersIn)
	}
	set := func(mode string) {
		t.Helper()
		if err := p.save(0, jsonBytes(values{"version": 1, "files.openFoldersIn": mode})); err != nil {
			t.Fatal(err)
		}
	}
	set(folderNew)
	w.remove(w.active())
	errs := told(t)
	w.explorer().openFolder(at("missing"), "")
	if len(g.windows) != 1 || len(*errs) != 1 {
		t.Fatal("failed selection left a new window")
	}
	w.openDropped([]string{at("Notes/Projects/app.md"), notes, at("Notes/Archive/ideas.md")})
	dst := g.target()
	if dst == w || len(g.windows) != 2 || dst.explorer().root != notes || !slices.Equal(names(dst), []string{"app.md", "ideas.md"}) || w.active().path != "" {
		t.Fatalf("mixed drop: %q and %q", names(w), names(dst))
	}
	w.openDropped([]string{notes})
	if len(g.windows) != 2 || g.target() != dst {
		t.Fatal("duplicated an open folder")
	}
	set(folderCurrent)
	p2 := newPreferences(newGroup(nil), p.dir)
	p2.initialize()
	if p2.g.openFoldersIn != folderCurrent {
		t.Fatal("lost preference on restart")
	}
	dst.openDropped([]string{at("Elsewhere")})
	if len(g.windows) != 2 || dst.explorer().root != at("Elsewhere") || len(dst.notes) != 2 {
		t.Fatal("current window lost its tabs")
	}
	if err := p.save(0, []byte(`{"version":1,"files.openFoldersIn":"invalid"}`)); err == nil || g.openFoldersIn != folderCurrent {
		t.Fatal("accepted invalid mode")
	}
}

// The last folder asked for opens, whichever is read first.
func TestOpenFolderSuperseded(t *testing.T) {
	w := newGroup(nil).newWorkspace()
	w.newTab()
	x := w.explorer()
	posted := make(chan func())
	x.post = func(fn func()) { posted <- fn }
	base := t.TempDir()
	slow, fast := filepath.Join(base, "slow"), filepath.Join(base, "fast")
	release := make(chan struct{})
	x.read = func(ctx context.Context, dir string, _ bool) ([]treeItem, error) {
		if dir == slow {
			<-release
		}
		return []treeItem{{filepath.Join(dir, "f"), "f", kindFile}}, nil
	}
	x.openFolder(slow, "")
	x.openFolder(fast, "")
	(<-posted)()
	close(release)
	(<-posted)()
	if x.root != fast {
		t.Fatalf("opened %q", x.root)
	}
}

func TestDropFolders(t *testing.T) {
	dir := t.TempDir()
	putFiles(t, dir, "one/in.md", "two/", "a.txt", "b.txt")
	at := func(n string) string { return filepath.Join(dir, n) }
	w := newGroup(nil).newWorkspace()
	w.group().openFoldersIn = folderCurrent
	w.newTab()
	tt := ui.NewTester(w.view, 900, 500)
	defer tt.Close()
	tt.Frame()
	drop := func(paths ...string) {
		t.Helper()
		if !tt.DropFiles(ui.Point{X: 600, Y: 250}, paths...) {
			t.Fatal("the drop was not taken")
		}
		tt.Frame()
	}
	x := w.explorer()
	drop(at("two"))
	waitFor(t, tt, "the folder dropped does not show", func() bool { return x.root == at("two") && tt.HasText("Empty folder") })
	if len(w.notes) != 1 || w.notes[0].path != "" {
		t.Fatalf("a folder alone changed the tabs: %q", names(w))
	}
	drop(at("a.txt"), at("one"), at("b.txt"), at("two"))
	waitFor(t, tt, "the first folder of several does not show", func() bool { return x.root == at("one") && tt.HasText("in.md") })
	if got := names(w); !slices.Equal(got, []string{"a.txt", "b.txt"}) {
		t.Fatalf("a mixed drop opened %q", got)
	}
	if !tt.HasText("Opened “one”") {
		t.Fatalf("nothing tells which folder opened: %q", tt.Texts())
	}
	// A sticky note leaves folders.
	s := w.noteWith(testNote(t, at("s.txt"), "s"))
	s.openDropped([]string{at("two")})
	if s.explorer().root != "" {
		t.Fatal("a sticky note opened a folder")
	}
}

// ---- Commands ----

func TestFolderCommands(t *testing.T) {
	w, p := prefFixture(t)
	w.group().openFoldersIn = folderCurrent
	x := w.explorer()
	dir := t.TempDir()
	putFiles(t, dir, "a.md")
	syncMenus(w.active())
	item := func(id string) *mygo.MenuItem { return menu.ItemByID(id) }
	if item("close-folder").IsEnabled() || item("explorer").IsChecked() || !item("open-folder").IsEnabled() {
		t.Fatal("the menu with no folder")
	}
	key := shortcut{first: ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyB}}
	for _, id := range []string{"file.openFolder", "file.closeFolder", "view.explorer"} {
		c, ok := p.keys.info[id]
		if !ok || c.scope != "window" {
			t.Fatalf("%s is not a window command: %+v", id, c)
		}
		if keys := p.keys.active[id]; id == "view.explorer" && !slices.Equal(keys, []shortcut{key}) || id != "view.explorer" && len(keys) != 0 {
			t.Errorf("%s has the keys %v", id, keys)
		}
	}
	if o := p.keys.conflicts("view.explorer", key); len(o) != 0 {
		t.Errorf("Ctrl+B is also %v", o)
	}
	if keys := p.keys.active["view.outline"]; len(keys) != 1 || keys[0].first != (ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyO}) {
		t.Errorf("the outline has the keys %v", keys)
	}

	tt := ui.NewTester(w.view, 900, 500)
	defer tt.Close()
	tt.Frame()
	pickFolder(t, dir)
	tt.Key(ui.Cmd, ui.KeyB)
	waitFor(t, tt, "Ctrl+B does not open a folder", func() bool { return tt.HasText("a.md") })
	if !item("close-folder").IsEnabled() || !item("explorer").IsChecked() {
		t.Fatal("the menu does not follow the folder")
	}
	// One press toggles once, wherever the keys are.
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if x.shown || item("explorer").IsChecked() || !w.active().code.Focused() {
		t.Fatalf("Ctrl+B in the tree: shown %v, editor focused %v", x.shown, w.active().code.Focused())
	}
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if !x.shown {
		t.Fatal("Ctrl+B in the editor does not show Explorer")
	}
	runPalette(t, tt, "close folder")
	tt.Frame()
	if x.root != "" || item("close-folder").IsEnabled() || item("explorer").IsChecked() {
		t.Fatalf("the palette did not close the folder %q", x.root)
	}

	// A key the user gave another command stays theirs.
	f := keyFile{Version: 1, Bindings: []keyEntry{{Command: "file.revert", Keys: []string{"CmdOrCtrl+B"}}}}
	m, err := newKeymap().resolve(f)
	if err != nil || len(m.active["view.explorer"]) != 0 {
		t.Fatalf("Ctrl+B taken by the user: %v, %v", m, err)
	}
	f.Bindings = []keyEntry{{Command: "view.explorer", Keys: []string{"CmdOrCtrl+Alt+B"}}}
	if m, err = newKeymap().resolve(f); err != nil || m.active["view.explorer"][0].first.Mods != ui.Cmd|ui.Alt {
		t.Fatalf("rebinding Explorer: %v", err)
	}
}

// ---- The tree ----

func TestReadFolder(t *testing.T) {
	dir := t.TempDir()
	putFiles(t, dir, "b.txt", "Ánh.md", "a.txt", ".gitignore", "node_modules/", ".git/", "Zoo/", "alpha/", "日本/")
	link := filepath.Join(dir, "loop")
	linked := makeLink(t, dir, link)
	items, err := readFolder(context.Background(), dir, true)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		if it.path != filepath.Join(dir, it.name) {
			t.Errorf("%q has the path %q", it.name, it.path)
		}
		if it.kind == kindLink != (it.name == "loop") || it.kind == kindDir != slices.Contains([]string{".git", "alpha", "node_modules", "Zoo", "日本"}, it.name) {
			t.Errorf("%q has the kind %d", it.name, it.kind)
		}
		if it.kind != kindLink {
			got = append(got, it.name)
		}
	}
	if want := []string{".git", "alpha", "node_modules", "Zoo", "日本", ".gitignore", "a.txt", "b.txt", "Ánh.md"}; !slices.Equal(got, want) {
		t.Fatalf("read %q, want %q", got, want)
	}
	if linked {
		if len(items) != 10 {
			t.Fatalf("the link is not listed: %v", items)
		}
		if _, err := readFolder(context.Background(), link, false); !errors.Is(err, errNotFolder) {
			t.Errorf("reading a link: %v", err)
		}
		// The folder opened itself may be a link.
		if in, err := readFolder(context.Background(), link, true); err != nil || len(in) != 10 {
			t.Errorf("opening a link: %d entries, %v", len(in), err)
		}
	}
	names := []treeItem{{"3", "a", kindFile}, {"1", "B", kindFile}, {"2", "A", kindFile}}
	sortItems(names)
	if names[0].path != "2" || names[1].path != "3" || names[2].path != "1" {
		t.Errorf("sorted %v", names)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := readFolder(ctx, dir, true); !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled read: %v", err)
	}
}

// makeLink makes link a link to the folder target: a junction on Windows,
// which needs no rights.
func makeLink(t *testing.T, target, link string) bool {
	t.Helper()
	var err error
	if runtime.GOOS == "windows" {
		err = exec.Command("cmd", "/c", "mklink", "/J", link, target).Run()
	} else {
		err = os.Symlink(target, link)
	}
	if err != nil {
		t.Log("no links here:", err)
		return false
	}
	t.Cleanup(func() { os.Remove(link) })
	return true
}

func TestTreeRefresh(t *testing.T) {
	dir := t.TempDir()
	putFiles(t, dir, "a/deep/x.md", "a/x.md", "b/x.md", "c.md")
	at := func(n string) string { return filepath.Join(dir, filepath.FromSlash(n)) }
	w := newGroup(nil).newWorkspace()
	w.newTab()
	x := w.explorer()
	x.openFolder(dir, "")
	wantRows(t, x, "a", "b", "c.md")
	x.setOpen(at("a"), true)
	x.setOpen(at("a/deep"), true)
	x.setOpen(at("b"), true)
	wantRows(t, x, "a", " deep", "  x.md", " x.md", "b", " x.md", "c.md")

	// Collapsing takes the choice along; what was expanded inside stays so.
	x.chosen.Set(at("a/deep/x.md"))
	x.setOpen(at("a"), false)
	if x.chosen.Peek() != at("a") {
		t.Fatalf("collapsing chose %q", x.chosen.Peek())
	}
	x.setOpen(at("a"), true)
	x.chosen.Set(at("a/deep/x.md"))

	// A refresh shows what changed and keeps the rest expanded. The choice
	// goes to the folder around what is gone.
	putFiles(t, dir, "a/new.md", "0/")
	os.RemoveAll(at("a/deep"))
	x.refresh()
	wantRows(t, x, "0", "a", " new.md", " x.md", "b", " x.md", "c.md")
	if x.chosen.Peek() != at("a") || x.open.PeekHas(at("a/deep")) || x.dirs[at("a/deep")] != nil {
		t.Fatalf("after a refresh: chose %q, dirs %d", x.chosen.Peek(), len(x.dirs))
	}
	x.chosen.Set(at("b/x.md"))
	x.refresh()
	if x.chosen.Peek() != at("b/x.md") {
		t.Fatalf("a refresh moved the choice to %q", x.chosen.Peek())
	}
	os.RemoveAll(at("b"))
	x.refresh()
	if x.chosen.Peek() != at("c.md") {
		t.Fatalf("with its folder gone, the choice is %q", x.chosen.Peek())
	}

	// A folder that can't be read says so, and can be tried again.
	good, fail := x.read, true
	x.read = func(ctx context.Context, d string, root bool) ([]treeItem, error) {
		if d == at("a") && fail {
			return nil, &os.PathError{Op: "open", Path: d, Err: os.ErrPermission}
		}
		return good(ctx, d, root)
	}
	x.refresh()
	wantRows(t, x, "0", "a", " You don't have permission.", "c.md")
	fail = false
	x.activate(x.rows()[2])
	wantRows(t, x, "0", "a", " new.md", " x.md", "c.md")
	x.setOpen(at("0"), true)
	wantRows(t, x, "0", " Empty folder", "a", " new.md", " x.md", "c.md")

	// The folder itself goes, and comes back.
	x.read = good
	os.RemoveAll(dir)
	x.refresh()
	if d := x.dirs[dir]; x.root != dir || d.err == nil {
		t.Fatalf("a folder that went: %q %v", x.root, d.err)
	}
	putFiles(t, dir, "back.md")
	x.refresh()
	wantRows(t, x, "back.md")
}

// Reads answer in any order: only the last of a folder that still shows
// counts.
func TestTreeStaleReads(t *testing.T) {
	root := filepath.Join(t.TempDir(), "r")
	sub := filepath.Join(root, "sub")
	w := newGroup(nil).newWorkspace()
	w.newTab()
	x := w.explorer()
	type answer struct {
		items []treeItem
		err   error
	}
	type call struct {
		ctx context.Context
		dir string
		ans chan answer
	}
	calls, posted := make(chan call), make(chan func())
	x.post = func(fn func()) { posted <- fn }
	x.read = func(ctx context.Context, dir string, _ bool) ([]treeItem, error) {
		c := call{ctx, dir, make(chan answer)}
		calls <- c
		a := <-c.ans
		return a.items, a.err
	}
	reply := func(c call, a answer) { c.ans <- a; (<-posted)() }
	file := func(name string) answer { return answer{items: []treeItem{{filepath.Join(sub, name), name, kindFile}}} }
	x.openFolder(root, "")
	reply(<-calls, answer{items: []treeItem{{sub, "sub", kindDir}}})
	x.setOpen(sub, true)
	first := <-calls
	wantRows(t, x, "sub", " Loading…")
	x.refresh()
	again := map[string]call{}
	for range 2 {
		c := <-calls
		again[c.dir] = c
	}
	if first.ctx.Err() == nil {
		t.Error("a refresh leaves the read before it going")
	}
	reply(again[sub], file("new"))
	reply(first, file("old"))
	reply(again[root], answer{items: []treeItem{{sub, "sub", kindDir}}})
	wantRows(t, x, "sub", " new")

	// Collapsed while it is read: the answer is not taken, and it is read
	// again when it is next expanded.
	x.setOpen(sub, false)
	x.setOpen(sub, true)
	late := <-calls
	x.setOpen(sub, false)
	if late.ctx.Err() == nil {
		t.Error("collapsing leaves the read going")
	}
	reply(late, file("late"))
	x.setOpen(sub, true)
	c := <-calls
	wantRows(t, x, "sub", " new")
	reply(c, file("last"))
	wantRows(t, x, "sub", " last")

	// Another folder, closing the folder and closing the window drop them.
	x.refresh()
	a, b := <-calls, <-calls
	w.closeFolder()
	if a.ctx.Err() == nil || b.ctx.Err() == nil {
		t.Error("closing the folder leaves its reads going")
	}
	reply(a, file("x"))
	reply(b, file("x"))
	if len(x.dirs) != 0 || len(x.rows()) != 0 {
		t.Fatalf("a read came back to a closed folder: %q", rowNames(x))
	}
	x.openFolder(root, "")
	reply(<-calls, answer{items: []treeItem{{sub, "sub", kindDir}}})
	x.refresh()
	d := <-calls
	w.group().newWorkspace().newTab()
	w.closeWindow()
	if d.ctx.Err() == nil {
		t.Error("closing the window leaves its reads going")
	}
	reply(d, answer{})
}

func TestExplorerPaths(t *testing.T) {
	sep := string(filepath.Separator)
	abs := t.TempDir()
	if !within(abs, abs) || !within(abs, filepath.Join(abs, "a", "b")) || within(filepath.Join(abs, "note"), filepath.Join(abs, "notes")) || within(filepath.Join(abs, "a"), abs) {
		t.Error("within")
	}
	top := filepath.VolumeName(abs) + sep
	if !isVolumeRoot(top) || isVolumeRoot(abs) || !within(top, abs) || folderName(top) != top || folderName(abs) != filepath.Base(abs) {
		t.Error("volume roots")
	}
	if runtime.GOOS == "windows" {
		share, err := folderPath(`\\srv\share`)
		if err != nil || share != `\\srv\share\` || !isVolumeRoot(share) || parentOf(filepath.Join(share, "a")) != share {
			t.Errorf("a share: %q %v", share, err)
		}
		if !within(`C:\Notes`, `c:\notes\A.md`) {
			t.Error("case on Windows")
		}
	}
}

// ---- The pane ----

func TestExplorerPane(t *testing.T) {
	dir := t.TempDir()
	putFiles(t, dir, "Notes/Archive/ideas.md", "Notes/Projects/app.md", "Notes/README.md", "Notes/z.txt")
	notes := filepath.Join(dir, "Notes")
	at := func(n string) string { return filepath.Join(notes, filepath.FromSlash(n)) }
	g := newGroup(nil)
	g.openFoldersIn = folderCurrent
	w, w2 := g.newWorkspace(), g.newWorkspace()
	readme := testNote(t, at("README.md"), "# Title\n\n"+strings.Repeat("line\n", 200))
	w.add(readme, false)
	mine := testNote(t, at("z.txt"), "z")
	w2.add(mine, false)
	mine.setText("edited there")
	mine.updateEdited()
	tt := ui.NewTester(w.view, 1000, 600)
	defer tt.Close()
	tt.Frame()
	if tt.HasText("Hide Explorer") {
		t.Fatal("a new window shows Explorer")
	}
	x := w.explorer()
	x.openFolder(notes, "")
	waitFor(t, tt, "the folder does not show", func() bool { return tt.HasText("Archive") && tt.HasText("Projects") })
	for _, name := range []string{"Refresh", "Hide Explorer", "Notes", "OUTLINE"} {
		if !tt.HasText(name) {
			t.Errorf("no %q: %q", name, tt.Texts())
		}
	}
	paperSnapshot(t, tt, "explorer-light")
	tt.SetDark(true)
	tt.Frame()
	paperSnapshot(t, tt, "explorer-dark")
	tt.SetDark(false)

	// The keys are in the tree; none of them types in the editor.
	key := func(k ui.Key) { t.Helper(); tt.Key(0, k); tt.Frame() }
	text := readme.text()
	if x.chosen.Peek() != at("README.md") || !x.focused {
		t.Fatalf("the tree has not the keys, on the file shown: %q %v", x.chosen.Peek(), x.focused)
	}
	key(ui.KeyHome)
	key(ui.KeyDown)
	key(ui.KeyRight)
	waitFor(t, tt, "Right does not expand", func() bool { return tt.HasText("app.md") })
	key(ui.KeyRight)
	if x.chosen.Peek() != at("Projects/app.md") {
		t.Fatalf("Right again chose %q", x.chosen.Peek())
	}
	key(ui.KeyLeft)
	key(ui.KeyLeft)
	if x.chosen.Peek() != at("Projects") || tt.HasText("app.md") {
		t.Fatalf("Left twice: %q", x.chosen.Peek())
	}
	key(ui.KeyEnter)
	waitFor(t, tt, "Enter does not expand", func() bool { return tt.HasText("app.md") })
	key(ui.KeyA) // finds by name
	key(ui.KeyR)
	if x.chosen.Peek() != at("Archive") || readme.text() != text {
		t.Fatalf("typing chose %q", x.chosen.Peek())
	}
	key(ui.KeyEscape)
	if !readme.code.Focused() || x.focused {
		t.Fatal("Escape does not go back to the editor")
	}

	// Hiding, showing and resizing leave the editor as it was.
	readme.code.Select(3, 7)
	readme.code.SetScrollY(300)
	tt.Frame()
	top := readme.code.CursorPos()
	first, _ := readme.code.VisibleLines()
	for i := range 3 {
		if err := tt.Click("Hide Explorer"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if tt.HasText("Hide Explorer") || !readme.code.Focused() {
			t.Fatal("hiding by the button")
		}
		if i == 0 {
			tt.Key(ui.Cmd, ui.KeyB)
		} else {
			w.toggleExplorer() // as from the menu
		}
		tt.Frame()
		tt.Frame()
		if !x.focused {
			t.Fatal("Explorer shows without taking the keys")
		}
		key(ui.KeyEscape)
		tt.Resize(380, 600)
		tt.Frame()
		if tt.HasText("Hide Explorer") || !x.shown || !readme.code.Focused() {
			t.Fatalf("in a narrow window: shown %v focused %v %q", x.shown, readme.code.Focused(), tt.Texts())
		}
		tt.Resize(1000, 600)
		tt.Frame()
		if !tt.HasText("Hide Explorer") {
			t.Fatal("Explorer does not come back with the room")
		}
	}
	if now, _ := readme.code.VisibleLines(); readme.code.SelectedText() != "itl" && readme.code.SelectedText() != "itle" || readme.code.CursorPos() != top || now != first {
		t.Fatalf("the editor moved: %q, line %d from %d", readme.code.SelectedText(), now, first)
	}
	tt.Type("X")
	tt.Key(ui.Ctrl, ui.KeyZ)
	tt.Frame()
	if readme.text() != text {
		t.Fatal("undo after hiding")
	}

	// The divider sets the width, within bounds, and narrow windows keep it.
	tt.Drag(ui.Point{X: explorerWidth + 0.5, Y: 300}, ui.Point{X: explorerWidth + 60.5, Y: 300})
	tt.Frame()
	if v := x.width.Peek(); v != explorerWidth+60 {
		t.Fatalf("dragged by 60: %v", v)
	}
	tt.Resize(640, 600)
	tt.Frame()
	tt.Resize(1000, 600)
	tt.Frame()
	if v := x.width.Peek(); v != explorerWidth+60 {
		t.Fatalf("a narrow window made it %v", v)
	}
	paperSnapshot(t, tt, "explorer-wide")

	// A click opens a file, once; one open elsewhere shows there, edited.
	if err := tt.Click("app.md"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "app.md does not open", func() bool { return w.active().path == at("Projects/app.md") })
	if !x.open.PeekHas(at("Projects")) || !w.active().code.Focused() {
		t.Fatal("changing tabs collapsed the tree, or the editor lacks the keys")
	}
	if err := tt.Click("z.txt"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "z.txt", func() bool { return x.chosen.Peek() == at("z.txt") })
	time.Sleep(20 * time.Millisecond)
	tt.Frame()
	if len(w.notes) != 2 || len(w2.notes) != 1 || mine.text() != "edited there" {
		t.Fatalf("a file open elsewhere: %q and %q", names(w), names(w2))
	}
	if err := tt.Click("Projects"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(tt.Untracked()) > 0 || len(tt.OwnedWrites()) > 0 {
		t.Errorf("untracked %v, writes %v", tt.Untracked(), tt.OwnedWrites())
	}

	// Menus.
	var shown string
	old := revealPath
	defer func() { revealPath = old }()
	revealPath = func(p string) { shown = p }
	if err := tt.RightClick("Archive"); err != nil {
		t.Fatal(err)
	}
	if m := tt.Menu(); !slices.Contains(m, "Copy Path") || !slices.Contains(m, "New File…") || x.chosen.Peek() != at("Archive") {
		t.Fatalf("the menu of a folder: %q, chose %q", m, x.chosen.Peek())
	}
	if err := tt.ChooseMenuItem("Copy Path"); err != nil || tt.Clipboard() != at("Archive") {
		t.Fatalf("Copy Path: %q %v", tt.Clipboard(), err)
	}
	tt.RightClick("README.md")
	if m := tt.Menu(); slices.Contains(m, "New File…") {
		t.Fatalf("the menu of a file: %q", m)
	}
	tt.CloseMenu()
	tt.RightClickAt(ui.Point{X: 100, Y: 500}) // past the rows
	if m := tt.Menu(); !slices.Contains(m, "Close Folder") {
		t.Fatalf("the menu of the folder: %q", m)
	}
	if err := tt.ChooseMenuItem("Reveal in " + fileManager(runtime.GOOS)); err != nil || shown != notes {
		t.Fatalf("revealed %q, %v", shown, err)
	}

	// A sticky note has none of it, and the window has it back.
	w.setSticky(true)
	tt.Frame()
	if tt.HasText("Hide Explorer") || x.root != notes {
		t.Fatal("a sticky note shows Explorer, or lost the folder")
	}
	w.toggleExplorer()
	w.closeFolder()
	w.setSticky(false)
	waitFor(t, tt, "Explorer does not come back", func() bool { return tt.HasText("Hide Explorer") && tt.HasText("Archive") })
}

// The tree follows the tab shown: its file is chosen and in view, in folders
// expanded for it.
func TestExplorerFollowsTab(t *testing.T) {
	dir := t.TempDir()
	putFiles(t, dir, "in/deep/er/z.md", "in/b.md", "a.md")
	for i := range 60 {
		putFiles(t, dir, fmt.Sprintf("in/deep/f%02d.md", i))
	}
	out := t.TempDir()
	putFiles(t, out, "far.md")
	at := func(n string) string { return filepath.Join(dir, filepath.FromSlash(n)) }
	w := newGroup(nil).newWorkspace()
	w.group().openFoldersIn = folderCurrent
	w.openNow([]string{at("a.md"), filepath.Join(out, "far.md"), at("in/deep/er/z.md")})
	z := w.active()
	tt := ui.NewTester(w.view, 900, 400)
	defer tt.Close()
	tt.Frame()
	x := w.explorer()
	chosen := func(what, path string) {
		t.Helper()
		waitFor(t, tt, what, func() bool { return x.seeking == "" && x.chosen.Peek() == path })
		if path != "" && !x.showsRow(path) {
			t.Fatalf("%s: no row of %s in %q", what, path, rowNames(x))
		}
	}

	x.openFolder(dir, "")
	waitFor(t, tt, "the folder does not open", func() bool { return x.root == dir })
	chosen("the file open already", z.path)

	// Other tabs, by any way to them; a file elsewhere has no row.
	w.cycle(-1)
	chosen("a file outside the folder", "")
	w.cycle(-1)
	chosen("a file at the top", at("a.md"))
	w.openNow([]string{at("in/deep/f59.md")})
	chosen("a file opened", at("in/deep/f59.md"))
	// Only rows in view are made: twice, as the tab has the name too.
	waitFor(t, tt, "the row is not scrolled into view", func() bool {
		return len(slices.DeleteFunc(tt.Texts(), func(s string) bool { return s != "f59.md" })) >= 2
	})
	w.newTab()
	chosen("an untitled tab", "")

	// A folder the user collapses stays so until another tab shows.
	w.choose(z)
	chosen("back to the first", z.path)
	x.setOpen(at("in"), false)
	z.changed()
	x.refresh()
	for range 5 {
		tt.Frame()
	}
	if x.open.PeekHas(at("in")) || x.chosen.Peek() != at("in") {
		t.Fatalf("the folder collapsed: open %v, chosen %q", x.open.PeekKeys(), x.chosen.Peek())
	}

	// Hidden, it reads nothing, and catches up as it shows.
	w.toggleExplorer()
	tt.Frame()
	w.openNow([]string{at("in/b.md")})
	tt.Frame()
	if x.open.PeekHas(at("in")) {
		t.Fatal("a hidden tree expanded")
	}
	w.toggleExplorer()
	chosen("a tree shown again", at("in/b.md"))

	// A file the tree has not heard of, as after Save As.
	putFiles(t, dir, "in/new.md")
	w.openNow([]string{at("in/new.md")})
	chosen("a new file", at("in/new.md"))

	// One that is gone ends the search.
	w.choose(z)
	chosen("a file before it goes", z.path)
	w.openNow([]string{at("a.md")})
	chosen("another file", at("a.md"))
	if err := os.Remove(z.path); err != nil {
		t.Fatal(err)
	}
	x.refresh()
	waitFor(t, tt, "the tree is not read again", func() bool { return !slices.Contains(rowNames(x), "   z.md") })
	w.choose(z)
	chosen("a file that is gone", "")
}

// Moving tabs leaves the folders of both windows, and a window with one.
func TestFolderStaysWithWindow(t *testing.T) {
	dir := t.TempDir()
	putFiles(t, dir, "one/a.md", "two/b.md")
	g := newGroup(nil)
	g.openFoldersIn = folderCurrent
	w1, w2 := g.newWorkspace(), g.newWorkspace()
	a := testNote(t, filepath.Join(dir, "one", "a.md"), "a")
	w1.add(a, false)
	w2.newTab()
	w1.explorer().openFolder(filepath.Join(dir, "one"), "")
	w2.explorer().openFolder(filepath.Join(dir, "two"), "")
	w1.moveTo(a, w2)
	if len(g.windows) != 2 || w1.closed || len(w1.notes) != 1 || w1.explorer().root != filepath.Join(dir, "one") || w2.explorer().root != filepath.Join(dir, "two") {
		t.Fatalf("after moving a tab: %d windows, %q and %q", len(g.windows), w1.explorer().root, w2.explorer().root)
	}
	// A window with a folder that was a sticky note for a while comes back.
	w1.toggleSticky()
	w1.toggleSticky()
	if len(g.windows) != 2 || w1.sticky || w1.explorer().root == "" {
		t.Fatalf("back from a sticky note: %d windows, %q", len(g.windows), w1.explorer().root)
	}
}

func TestVolumeRootFolder(t *testing.T) {
	top := filepath.VolumeName(t.TempDir()) + string(filepath.Separator)
	w := newGroup(nil).newWorkspace()
	w.newTab()
	x := w.explorer()
	x.read = func(_ context.Context, dir string, _ bool) ([]treeItem, error) {
		return []treeItem{{filepath.Join(dir, "work"), "work", kindDir}}, nil
	}
	tt := ui.NewTester(w.view, 900, 500)
	defer tt.Close()
	x.openFolder(top, "")
	waitFor(t, tt, "a whole drive", func() bool { return tt.HasText("work") && tt.HasText("Searches leave out files here") })
	if h := w.searchHint(); !strings.Contains(h.quickOpen, "not all of") || !strings.Contains(h.files, "whole drive") {
		t.Fatalf("hints %+v", h)
	}
}
