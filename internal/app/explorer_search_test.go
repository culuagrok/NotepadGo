package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"

	"notepad/internal/textfile"
)

// planFolder makes the example of docs/file-explorer-plan.md: a folder with
// a nested file and a sibling folder, and a file outside it.
func planFolder(t *testing.T) (notes string, at func(string) string) {
	dir := t.TempDir()
	putFiles(t, dir, "Notes/Archive/ideas.md", "Notes/Projects/app.md", "Notes/.hidden/secret.md", "Notes/node_modules/dep.md", "Elsewhere/far.md", "Elsewhere/near-far.md")
	return filepath.Join(dir, "Notes"), func(n string) string { return filepath.Join(dir, filepath.FromSlash(n)) }
}

func TestSearchRoot(t *testing.T) {
	notes, at := planFolder(t)
	g := newGroup(nil)
	g.openFoldersIn = folderCurrent
	w, w2 := g.newWorkspace(), g.newWorkspace()
	app := testNote(t, at("Notes/Projects/app.md"), "app")
	w.add(app, false)
	w2.newTab()
	check := func(what string, w *workspace, want string, wantChosen bool) {
		t.Helper()
		if dir, chosen := w.searchRoot(); dir != want || chosen != wantChosen {
			t.Errorf("%s: %q %v, want %q", what, dir, chosen, want)
		}
	}
	check("no folder", w, at("Notes/Projects"), false)
	w.explorer().openFolder(notes, "")
	check("a folder", w, notes, true)
	check("the other window", w2, "", false)
	w.newTab()
	check("an unsaved tab", w, notes, true)
	w.toggleExplorer()
	check("Explorer hidden", w, notes, true)
	w.choose(app)
	w.setSticky(true)
	check("a sticky note", w, at("Notes/Projects"), false)
	w.setSticky(false)
	os.RemoveAll(notes)
	w.toggleExplorer()
	w.explorer().refresh()
	check("a folder that went", w, notes, true)
	w.closeFolder()
	check("closed", w, at("Notes/Projects"), false)
	w.newTab()
	check("closed, an unsaved tab", w, "", false)
}

func TestQuickOpenInFolder(t *testing.T) {
	notes, at := planFolder(t)
	w := newGroup(nil).newWorkspace()
	w.group().openFoldersIn = folderCurrent
	w.add(testNote(t, at("Elsewhere/far.md"), "far"), false)
	w.newTab()
	tt := ui.NewTester(w.view, 900, 600)
	defer tt.Close()
	tt.Frame()
	find := func(query string) {
		t.Helper()
		tt.Key(ui.Cmd, ui.KeyP)
		tt.Frame()
		tt.Type(query)
		tt.Frame()
	}
	away := func() { t.Helper(); tt.Key(0, ui.KeyEscape); tt.Frame(); tt.Frame() }
	find("ideas")
	tt.Frame()
	if tt.HasText("ideas.md") {
		t.Fatal("an unsaved tab with no folder finds files")
	}
	away()
	x := w.explorer()
	x.openFolder(notes, "")
	waitFor(t, tt, "the folder", func() bool { return tt.HasText("Archive") })
	w.toggleExplorer()
	find("ideas")
	waitText(t, tt, at("Notes/Archive/ideas.md"))
	away()
	find("md")
	waitText(t, tt, at("Notes/Projects/app.md"))
	if !tt.HasText("far.md") || tt.HasText("near-far.md") || tt.HasText("secret.md") || tt.HasText("dep.md") {
		t.Fatalf("Quick Open lists %q", tt.Texts())
	}
	// The folder changes while the palette shows: its list does too.
	x.openFolder(at("Elsewhere"), "")
	waitFor(t, tt, "the new folder is not listed", func() bool { return tt.HasText("near-far.md") && !tt.HasText("ideas.md") })
	away()
	w.closeFolder()
	find("near")
	tt.Frame()
	if tt.HasText("near-far.md") {
		t.Fatal("a closed folder is still listed")
	}
	away()
	x.openFolder(notes, "")
	waitFor(t, tt, "the folder again", func() bool { return x.root == notes })
	find("ideas")
	waitText(t, tt, at("Notes/Archive/ideas.md"))
	tt.Key(0, ui.KeyEnter)
	waitFor(t, tt, "Enter does not open it", func() bool { return w.active().path == at("Notes/Archive/ideas.md") })
}

func TestSearchNotesInFolder(t *testing.T) {
	notes, at := planFolder(t)
	for name, text := range map[string]string{"Notes/Archive/ideas.md": "needle one", "Notes/Projects/app.md": "needle on disk", "Notes/.hidden/secret.md": "needle", "Notes/node_modules/dep.md": "needle", "Elsewhere/near-far.md": "needle far"} {
		if err := os.WriteFile(at(name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	g := newGroup(nil)
	g.openFoldersIn = folderCurrent
	w, w2 := g.newWorkspace(), g.newWorkspace()
	w.add(testNote(t, at("Elsewhere/far.md"), "nothing"), false)
	w.newTab()
	w.active().setText("a needle unsaved")
	w.active().updateEdited()
	app := testNote(t, at("Notes/Projects/app.md"), "needle on disk")
	w2.add(app, false)
	app.setText("changed, not saved")
	app.updateEdited()
	tt := ui.NewTester(w.view, 900, 700)
	defer tt.Close()
	x := w.explorer()
	x.openFolder(notes, "")
	waitFor(t, tt, "the folder", func() bool { return tt.HasText("Archive") })
	w.toggleExplorer()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	tt.Type("needle")
	// The unsaved tab and the nested file. What app.md has on disk doesn't
	// count, as a tab holds it.
	waitText(t, tt, "2 matches in 2 documents")
	if !tt.HasText("ideas.md") || tt.HasText("app.md") {
		t.Fatalf("found %q", tt.Texts())
	}
	st := w.notesSearch()
	st.files.Set(false)
	waitText(t, tt, "1 match in 1 document")
	st.files.Set(true)
	waitText(t, tt, "2 matches in 2 documents")
	// Another folder while the panel shows, and none.
	x.openFolder(at("Elsewhere"), "")
	waitText(t, tt, "near-far.md")
	waitFor(t, tt, "the folder before is still searched", func() bool { return !tt.HasText("ideas.md") })
	w.closeFolder()
	waitText(t, tt, "1 match in 1 document")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	x.openFolder(notes, "")
	waitFor(t, tt, "the folder again", func() bool { return x.root == notes })
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	waitText(t, tt, "2 matches in 2 documents")
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
	if o := tt.OwnedWrites(); len(o) > 0 {
		t.Errorf("writes while the view is made: %v", o)
	}
}

// Reading the tree again leaves the match chosen in Search All Notes.
func TestSearchKeepsChoice(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"a.md", "b.md", "c.md"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("needle"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w := newGroup(nil).newWorkspace()
	w.newTab()
	tt := ui.NewTester(w.view, 900, 600)
	defer tt.Close()
	x := w.explorer()
	x.openFolder(dir, "")
	waitFor(t, tt, "the folder", func() bool { return tt.HasText("c.md") })
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	tt.Type("needle")
	waitText(t, tt, "3 matches in 3 documents")
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	x.refresh()
	for range 20 {
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
	tt.Key(0, ui.KeyEnter)
	waitFor(t, tt, "Enter opened another match", func() bool { return w.active().path == filepath.Join(dir, "b.md") })
}

// A file open by another path to it, as through a link, is not listed again,
// and a folder that is itself a link is looked in.
func TestNearbyFilesThroughLink(t *testing.T) {
	notes, at := planFolder(t)
	link := at("Link")
	if !makeLink(t, notes, link) {
		t.Skip("no links here")
	}
	tab := func(path string) []command.Item { return []command.Item{{ID: "tab:x", Keywords: path}} }
	list := func(root string, tabs []command.Item, recent ...string) []string {
		var out []string
		for _, it := range nearbyFiles(context.Background(), root, tabs, recent)[len(tabs):] {
			out = append(out, it.Keywords)
		}
		slices.Sort(out)
		return out
	}
	ideas := filepath.Join(link, "Archive", "ideas.md")
	if got := list(link, tab(at("Notes/Projects/app.md"))); !slices.Equal(got, []string{ideas}) {
		t.Errorf("through a link: %q", got)
	}
	if got := list(notes, tab(filepath.Join(link, "Projects", "app.md"))); !slices.Equal(got, []string{at("Notes/Archive/ideas.md")}) {
		t.Errorf("with a tab opened through a link: %q", got)
	}
	far := at("Elsewhere/far.md")
	if got := list(notes, nil, far); !slices.Contains(got, far) || len(got) != 3 {
		t.Errorf("with a recent file: %q", got)
	}
	top := filepath.VolumeName(notes) + string(filepath.Separator)
	drive := at("Drive")
	if makeLink(t, top, drive) {
		if got := list(drive, nil, far); !slices.Equal(got, []string{far}) {
			t.Errorf("a link to a whole drive: %d files", len(got))
		}
	}
	if got := list(top, nil, far); !slices.Equal(got, []string{far}) {
		t.Errorf("a whole drive: %q", got)
	}
}

// ---- The session ----

func TestSessionFolders(t *testing.T) {
	notes, at := planFolder(t)
	sdir := filepath.Join(t.TempDir(), "Session")
	g := newGroup(newSession(sdir))
	g.openFoldersIn = folderCurrent
	w1, w2, w3, w4 := g.newWorkspace(), g.newWorkspace(), g.newWorkspace(), g.newWorkspace()
	w1.add(testNote(t, at("Notes/Projects/app.md"), "app"), false)
	w1.explorer().openFolder(notes, "")
	w1.explorer().setOpen(at("Notes/Archive"), true)
	w1.explorer().width.Set(300)
	w2.newTab()
	w2.active().setText("unsaved")
	w2.active().updateEdited()
	w2.explorer().openFolder(at("Elsewhere"), "")
	w2.toggleExplorer()
	w3.add(testNote(t, at("Elsewhere/far.md"), "far"), false)
	w3.explorer().openFolder(at("Notes/Archive"), "")
	w3.setSticky(true)
	w4.newTab() // nothing but its folder
	w4.explorer().openFolder(at("Notes/Projects"), "")
	if err := g.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile(filepath.Join(sdir, "session.json"))
	if err != nil || strings.Contains(string(js), "ideas.md") {
		t.Fatalf("the session keeps the tree: %v\n%s", err, js)
	}

	os.RemoveAll(at("Elsewhere")) // one folder is gone at the next launch
	restore := func() *group {
		r := newGroup(newSession(sdir))
		r.newWorkspace().restore()
		return r
	}
	r := restore()
	type state struct {
		root         string
		shown        bool
		width        float32
		sticky       bool
		tabs         int
		first        string
		read, hidden bool
	}
	var got []state
	for _, w := range r.windows {
		x := w.explorer()
		got = append(got, state{root: x.root, shown: x.shown, width: x.width.Peek(), sticky: w.sticky, tabs: len(w.notes), first: w.notes[0].title(), read: len(x.dirs) > 0})
	}
	// far.md is gone with its folder: only the folder of its window is left.
	want := []state{
		{root: notes, shown: true, width: 300, tabs: 1, first: "app.md"},
		{root: at("Elsewhere"), width: explorerWidth, tabs: 1, first: "Untitled 1"},
		{root: at("Notes/Archive"), shown: true, width: explorerWidth, sticky: true, tabs: 1, first: "Untitled 2"},
		{root: at("Notes/Projects"), shown: true, width: explorerWidth, tabs: 1, first: "Untitled 3"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("restored\n%+v, want\n%+v", got, want)
	}
	if n := r.windows[1].notes[0]; n.text() != "unsaved" || !n.edited {
		t.Fatalf("the unsaved tab: %q", n.text())
	}

	// The folder that is gone is told of once it shows, and stays chosen.
	w := r.windows[1]
	tt := ui.NewTester(w.view, 900, 600)
	defer tt.Close()
	tt.Frame()
	if len(w.explorer().dirs) != 0 {
		t.Error("a hidden Explorer reads its folder")
	}
	w.toggleExplorer()
	waitText(t, tt, "This folder could not be read.")
	paperSnapshot(t, tt, "explorer-missing")
	for _, text := range []string{at("Elsewhere"), "Retry", "Open Folder…", "Close Folder"} {
		if !tt.HasText(text) {
			t.Errorf("no %q: %q", text, tt.Texts())
		}
	}
	if dir, chosen := w.searchRoot(); dir != at("Elsewhere") || !chosen {
		t.Errorf("searches look in %q", dir)
	}
	if err := tt.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "Retry", func() bool { d := w.explorer().dirs[at("Elsewhere")]; return d.seq == 0 && d.err != nil })
	putFiles(t, at("Elsewhere"), "again.md")
	if err := tt.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	waitText(t, tt, "again.md")
	r.openFoldersIn = folderCurrent
	pickFolder(t, notes)
	r.windows[0].closeFolder() // make Notes available for this window
	w.openFolderDialog()
	waitText(t, tt, "Archive")
	tt.Resize(300, 600) // too narrow for Explorer
	w.explorer().width.Set(500)
	tt.Frame()
	w.closeFolder()
	if err := r.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	if x := restore().windows[1].explorer(); x.root != "" || x.shown || x.width.Peek() != 500 {
		t.Fatalf("a closed folder comes back: %q, %v", x.root, x.width.Peek())
	}
}

// Sessions from before Explorer, and ones with values out of bounds.
func TestSessionFoldersOld(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	testNote(t, path, "a")
	tab := sessionTab{ID: "x", Path: path, Encoding: textfile.DefaultEncoding, EOL: "lf"}
	quoted, _ := json.Marshal(tab)
	for name, tc := range map[string]struct {
		js    string
		width float32
		root  string
	}{
		"1.7.1": {`{"version":2,"windows":[{"active":0,"tabs":[TAB]}]}`, explorerWidth, ""},
		"1":     {`{"version":1,"active":0,"tabs":[TAB]}`, explorerWidth, ""},
		"wide":  {`{"version":2,"windows":[{"active":0,"tabs":[TAB],"folder":DIR,"explorerWidth":9000}]}`, explorerMaxWidth, dir},
		"bad":   {`{"version":2,"windows":[{"active":0,"tabs":[TAB],"folder":"notes","explorer":true,"explorerWidth":3}]}`, explorerMinWidth, ""},
	} {
		sdir := filepath.Join(t.TempDir(), "s")
		os.MkdirAll(sdir, 0o755)
		js := strings.NewReplacer("TAB", string(quoted), "DIR", quote(dir)).Replace(tc.js)
		if err := os.WriteFile(filepath.Join(sdir, "session.json"), []byte(js), 0o644); err != nil {
			t.Fatal(err)
		}
		w := newGroup(newSession(sdir)).newWorkspace()
		w.restore()
		if x := w.explorer(); len(w.notes) != 1 || w.notes[0].path != path || x.root != tc.root || x.width.Peek() != tc.width || x.shown {
			t.Errorf("%s: %d tabs, folder %q, width %v, shown %v", name, len(w.notes), x.root, x.width.Peek(), x.shown)
		}
	}
}
