package app

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/command"
)

// A folder of the tree that another program replaced with a link takes
// nothing out of the folder opened.
func TestNothingLeavesTheFolder(t *testing.T) {
	for _, swap := range []string{"sub", "sub/in"} {
		for _, when := range []string{"before the question", "while it shows"} {
			_, x, at, _ := opsFixture(t, "sub/in/a.md")
			x.setOpen(at("sub"), true)
			x.setOpen(at("sub/in"), true)
			out := t.TempDir()
			putFiles(t, out, "in/a.md", "a.md")
			replace := func() {
				if err := os.Rename(at(swap), at("aside")); err != nil {
					t.Fatal(err)
				}
				if !makeLink(t, out, at(swap)) {
					t.Skip("no links here")
				}
			}
			for _, act := range []struct {
				action nameAction
				path   string
			}{{newFile, "sub/in"}, {newFolder, "sub/in"}, {renameEntry, "sub/in/a.md"}} {
				if when == "while it shows" {
					x.askName(act.action, at(act.path))
					if !x.naming.open.Peek() {
						t.Fatal("not asked")
					}
				}
				replace()
				if when == "before the question" {
					x.askName(act.action, at(act.path))
				}
				x.submit("made")
				x.naming.close()
				filepath.WalkDir(out, func(p string, _ os.DirEntry, _ error) error {
					if filepath.Base(p) == "made" {
						t.Errorf("%s replaced %s: action %d reached %s", swap, when, act.action, p)
						os.RemoveAll(p)
					}
					return nil
				})
				putFiles(t, out, "in/a.md", "a.md")
				if err := os.Remove(at(swap)); err != nil {
					t.Fatal(err)
				}
				os.Rename(at("aside"), at(swap))
				x.refresh()
			}
			old := confirmTrash
			confirmTrash = func(*workspace, entryRef) bool {
				if when == "while it shows" {
					replace()
				}
				return true
			}
			if when != "while it shows" {
				replace()
			}
			x.trashEntry(at("sub/in/a.md")) // the fixture fails when it trashes
			confirmTrash = old
		}
	}
}

// What an operation works on opens nowhere until it ended.
func TestOpenDuringTrash(t *testing.T) {
	w, x, at, _ := opsFixture(t, "dir/a.md", "z.md")
	old := confirmTrash
	defer func() { confirmTrash = old }()
	confirmTrash = func(*workspace, entryRef) bool { return true }
	o := w.group().newWorkspace()
	o.newTab()
	has := func() bool {
		_, n := w.group().find(at("dir/a.md"))
		return n != nil
	}
	x.toast = func(string) {
		o.openNow([]string{at("dir/a.md")})
		o.explorer().openFolder(at("dir"), "")
	}
	bin := filepath.Join(t.TempDir(), "dir")
	trashed := false
	x.trash = func(path string) error {
		trashed = true
		if has() || o.explorer().root != "" {
			t.Error("trashed while a file or the folder was open")
		}
		return os.Rename(path, bin)
	}
	x.trashEntry(at("dir"))
	if !trashed || has() {
		t.Fatalf("trashed %v, open %v", trashed, has())
	}
	// One that stays opens after all.
	putFiles(t, x.root, "dir/a.md")
	x.refresh()
	x.trash = func(string) error { return os.ErrPermission }
	x.trashEntry(at("dir"))
	if !has() || o.explorer().root != at("dir") {
		t.Fatalf("after a refusal: open %v, folder %q", has(), o.explorer().root)
	}
}

// A folder that another one replaced is not what the tree shows: the tree is
// read again before anything is made in it.
func TestFolderReplaced(t *testing.T) {
	_, x, at, errs := opsFixture(t, "sub/a.md")
	x.setOpen(at("sub"), true)
	os.Rename(at("sub"), at("aside"))
	putFiles(t, x.root, "sub/b.md")
	x.askName(newFile, at("sub"))
	if x.naming.open.Peek() || len(*errs) != 1 || !strings.Contains((*errs)[0], "changed on disk") {
		t.Fatalf("told %q", *errs)
	}
	wantRows(t, x, "aside", "sub", " b.md")
	x.askName(newFile, at("sub"))
	x.submit("c.md")
	if read(t, at("sub/c.md")) != "" {
		t.Fatal("not made")
	}
}

// Operations of two windows, and saves, keep out of each other's way.
func TestClaims(t *testing.T) {
	w, x, at, errs := opsFixture(t, "dir/in/a.md", "dir2/b.md", "z.md")
	old := confirmTrash
	defer func() { confirmTrash = old }()
	confirmTrash = func(*workspace, entryRef) bool { return true }
	g := w.group()
	o := g.newWorkspace()
	openHere(t, o, at("dir/in/a.md"))
	o.remove(o.notes[0])
	ox := o.explorer()
	ox.trash = x.trash
	ox.restore(sessionWindow{Folder: x.root, Explorer: true})
	ox.sync()
	bin := filepath.Join(t.TempDir(), "dir")
	x.trash = func(path string) error {
		for _, a := range []struct {
			action nameAction
			path   string
			name   string
			busy   bool
		}{
			{newFile, at("dir/in"), "new.md", true}, {newFolder, at("dir"), "new", true}, {renameEntry, at("dir/in"), "in2", true},
			{renameEntry, at("dir"), "dir3", true}, {newFolder, at("dir2"), "sub", false}, {renameEntry, at("z.md"), "y.md", false},
		} {
			ox.askName(a.action, a.path)
			ox.submit(a.name)
			if p := ox.naming.problem.Peek(); strings.Contains(p, "still saving") != a.busy || ox.naming.open.Peek() != a.busy {
				t.Errorf("%s in %s: %q", a.name, a.path, p)
			}
			ox.naming.close()
		}
		*errs = nil
		ox.trashEntry(at("dir/in"))
		if len(*errs) != 1 || !strings.Contains((*errs)[0], "still saving") {
			t.Errorf("a second trash: %q", *errs)
		}
		o.reopenClosed()
		if len(g.closedTabs) != 1 {
			t.Error("reopened a closed tab of a file being trashed")
		}
		return os.Rename(path, bin)
	}
	x.trashEntry(at("dir"))
	if len(g.closedTabs) != 0 || len(g.claims.list) != 0 {
		t.Fatalf("after it: %d closed tabs, %d claims", len(g.closedTabs), len(g.claims.list))
	}

	// A tab being saved for the first time in a folder keeps it there.
	x.trash = func(path string) error { t.Errorf("trashed %q", path); return nil }
	save := &claim{to: at("dir2/saved.md"), save: true}
	if err := save.clear(g.claims.add(save)); err != nil {
		t.Fatal(err)
	}
	*errs = nil
	x.trashEntry(at("dir2"))
	if len(*errs) != 1 || !strings.Contains((*errs)[0], "still saving") {
		t.Errorf("a save under way: %q", *errs)
	}
	save.release()
	if x.askName(renameEntry, at("dir2")); !x.naming.open.Peek() {
		t.Errorf("after the save: %q", *errs)
	}
	// And one does not start in a folder on its way elsewhere.
	ref := refer(t, at("dir2"))
	c := &claim{ref: ref, to: at("dir4"), in: refer(t, x.root).info}
	if others := g.claims.add(c); len(others) != 0 {
		t.Fatalf("%d claims stay", len(others))
	}
	if err := save.clear(g.claims.add(save)); err == nil {
		t.Error("a save in a folder being renamed")
	}
	save.release()
	if makeLink(t, x.root, at("link")) && (!c.holds(at("link/dir2/b.md")) || !c.holds(at("link/dir4/b.md")) || c.holds(at("link/dir/dir4"))) {
		t.Error("paths through a link")
	}

	// A folder that waited opens only when no other was asked for since.
	x.naming.close()
	o.closeFolder()
	ox.openFolder(at("dir2"), "")
	if ox.root != "" {
		t.Fatal("opened a folder being renamed")
	}
	ox.openFolder(bin, "")
	c.release()
	if ox.root != bin {
		t.Errorf("the folder is %q, not the last one asked for", ox.root)
	}
}

// Deliver the original read only after the rename has released its claim.
func TestOpenReadAcrossRename(t *testing.T) {
	w, x, at, _ := opsFixture(t, "a.md", "other.md")
	o := w.group().newWorkspace()
	o.newTab()
	rename := func(from, to string) {
		t.Helper()
		x.askName(renameEntry, at(from))
		x.submit(to)
		if _, err := os.Stat(at(to)); err != nil {
			t.Fatal(err)
		}
	}
	deliver := o.readForOpen(w.group(), at("a.md"), o.openRead)
	rename("a.md", "b.md")
	deliver()
	if o.active().path != "" || w.active().path != "" {
		t.Fatalf("opened the old path %q%q", o.active().path, w.active().path)
	}

	// If another file now has that path, read its contents afresh.
	deliver = o.readForOpen(w.group(), at("b.md"), o.openRead)
	rename("b.md", "c.md")
	rename("other.md", "b.md")
	deliver()
	// It goes to w, which has the folder.
	if w.active().path != at("b.md") || w.active().text() != "text of other.md" {
		t.Fatalf("opened %q with %q", w.active().path, w.active().text())
	}
}

// The old name can disappear before the claim is released. It must still
// cover a read made through a different name for the same parent directory.
func TestOpenReadDuringAliasRename(t *testing.T) {
	w, x, at, _ := opsFixture(t, "a.md")
	alias := filepath.Join(t.TempDir(), "alias")
	if !makeLink(t, x.root, alias) {
		t.Skip("no links here")
	}
	x.w.closeFolder()
	x.openFolder(alias, "")
	g := w.group()
	deliver := w.readForOpen(g, at("a.md"), w.openRead)
	ref := x.refer(filepath.Join(alias, "a.md"))
	if err := ref.look(); err != nil {
		t.Fatal(err)
	}
	c := &claim{ref: ref, to: filepath.Join(alias, "b.md"), in: ref.above[0].info}
	g.claims.add(c)
	if err := os.Rename(ref.path, c.to); err != nil {
		t.Fatal(err)
	}
	deliver()
	c.release()
	if w.active().path != "" {
		t.Fatalf("opened stale path %q during rename", w.active().path)
	}
}

func TestReopenWhileClaimed(t *testing.T) {
	w, _, at, _ := opsFixture(t, "a.md", "b.md")
	w.openNow([]string{at("a.md"), at("b.md")})
	a, b := w.notes[0], w.notes[1]
	w.remove(a)
	c := &claim{ref: refer(t, a.path)}
	w.group().claims.add(c)
	w.reopenClosed()
	if w.indexOf(a) >= 0 {
		t.Fatal("opened before release")
	}
	w.remove(b)
	c.release()
	if w.active() != a || w.indexOf(b) >= 0 {
		t.Fatal("the delayed command reopened a different tab")
	}
	w.reopenClosed()
	if w.active() != b {
		t.Fatal("lost the tab closed while waiting")
	}
}

func TestSearchFolderHardLink(t *testing.T) {
	w, x, at, _ := opsFixture(t, "a.md", "sub/c.md")
	if err := os.Link(at("a.md"), at("sub/b.md")); err != nil {
		t.Skip(err)
	}
	w.openNow([]string{at("a.md")})
	w.active().setText("unsaved")
	// c.md is a different file even when its size matches the open file.
	if err := os.WriteFile(at("sub/c.md"), []byte("text of c.md"), 0o644); err != nil {
		t.Fatal(err)
	}
	docs := nearbyDocs(context.Background(), x.root, w.searchTabs(), nil)
	if len(docs) != 1 || docs[0].path != at("sub/c.md") {
		t.Fatalf("disk matches beside the open tab: %v", docs)
	}
}

// A recent file that a tab has by another path is not listed again.
func TestRecentFilesThroughLink(t *testing.T) {
	notes, at := planFolder(t)
	link := at("Link")
	if !makeLink(t, notes, link) {
		t.Skip("no links here")
	}
	real, alias := at("Notes/Projects/app.md"), filepath.Join(link, "Projects", "app.md")
	list := func(root, tab string, recent ...string) []string {
		var out []string
		for _, it := range nearbyFiles(context.Background(), root, []command.Item{{ID: "tab:x", Keywords: tab}}, recent)[1:] {
			out = append(out, it.Keywords)
		}
		return out
	}
	for _, root := range []string{"", at("Elsewhere"), notes, link} {
		for _, p := range [][2]string{{real, alias}, {alias, real}} {
			if got := list(root, p[0], p[1]); slices.ContainsFunc(got, func(s string) bool { return filepath.Base(s) == "app.md" }) {
				t.Errorf("in %q, with %s open: %q", root, p[0], got)
			}
		}
	}
	// Nor twice, by both of its paths.
	if got := list(notes, at("Elsewhere/far.md"), alias); len(got) != 2 {
		t.Errorf("a recent file in the folder: %q", got)
	}
	hard := at("Elsewhere/hard.md")
	if err := os.Link(real, hard); err == nil {
		if got := list("", real, hard); len(got) != 0 {
			t.Errorf("a hard link: %q", got)
		}
	}
	if runtime.GOOS == "windows" {
		if got := list("", real, strings.ToUpper(real)); len(got) != 0 {
			t.Errorf("another case: %q", got)
		}
	}
}
