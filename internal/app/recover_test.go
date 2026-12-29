package app

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"notepad/internal/textfile"
)

// relaunch is the app as the next launch finds it in sdir.
func relaunch(sdir string) (*group, *workspace) {
	g := newGroup(newSession(sdir))
	w := g.newWorkspace()
	w.restore()
	return g, w
}

func keepSession(t *testing.T, g *group) {
	t.Helper()
	if err := g.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
}

func edit(n *note, text string) {
	n.setText(text)
	n.updateEdited()
}

// texts are the unsaved texts of the tabs of g, by their names.
func texts(g *group) map[string]string {
	m := map[string]string{}
	for _, w := range g.windows {
		for _, n := range w.notes {
			if n.edited {
				m[n.title()] = n.text()
			}
		}
	}
	return m
}

// A list of tabs that can't be read loses no unsaved text, and is kept.
func TestDamagedSession(t *testing.T) {
	for _, damage := range []string{"", "\x00\x00\x00\x00", `{"version": 2, "windows": [{"tabs": [{"id"`} {
		dir := t.TempDir()
		sdir := filepath.Join(dir, "Session")
		g := newGroup(newSession(sdir))
		w := g.newWorkspace()
		w.newTab()
		edit(w.active(), "a scratch note")
		w.add(testNote(t, filepath.Join(dir, "a.txt"), "a"), false)
		edit(w.active(), "a, changed")
		keepSession(t, g)

		// The first time, no earlier list stands in.
		if err := os.WriteFile(filepath.Join(sdir, "session.json"), []byte(damage), 0o600); err != nil {
			t.Fatal(err)
		}
		g, _ = relaunch(sdir)
		var got []string
		for n, text := range texts(g) {
			if !strings.HasPrefix(n, recoveredName) {
				t.Errorf("a tab named %q", n)
			}
			got = append(got, text)
		}
		slices.Sort(got)
		if !slices.Equal(got, []string{"a scratch note", "a, changed"}) {
			t.Fatalf("damaged as %q: recovered %q", damage, got)
		}
		r := g.recovered
		if b, err := os.ReadFile(r.damaged); err != nil || string(b) != damage || r.earlier || r.notes != 2 {
			t.Fatalf("told %+v, kept %q, %v", r, b, err)
		}
		if m, _ := r.message(); m == "" {
			t.Fatal("the user is not told")
		}

		// What was recovered is kept as any unsaved text is, and told once.
		keepSession(t, g)
		g, _ = relaunch(sdir)
		if m, _ := g.recovered.message(); m != "" || len(texts(g)) != 2 {
			t.Fatalf("the launch after: told %q, %q", m, texts(g))
		}

		// Then the list of the launch before stands in, and what was
		// written since comes back beside it.
		g.windows[0].newTab()
		edit(g.windows[0].active(), "written since")
		keepSession(t, g)
		if err := os.WriteFile(filepath.Join(sdir, "session.json"), []byte(damage), 0o600); err != nil {
			t.Fatal(err)
		}
		g, _ = relaunch(sdir)
		if m := texts(g); len(m) != 3 || !g.recovered.earlier || g.recovered.notes != 1 {
			t.Fatalf("with an earlier list: %q, %+v", m, g.recovered)
		}
	}
}

// Backups go once their tab is saved or closed, and only those of tabs this
// run had.
func TestBackupsKept(t *testing.T) {
	sdir := filepath.Join(t.TempDir(), "Session")
	g := newGroup(newSession(sdir))
	w := g.newWorkspace()
	w.newTab()
	n := w.active()
	edit(n, "mine")
	keepSession(t, g)
	stray := g.session.backupPath("stray")
	if err := os.WriteFile(stray, []byte("not mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.newTab()
	w.remove(n)
	keepSession(t, g)
	if _, err := os.Stat(g.session.backupPath(n.id)); err == nil {
		t.Error("the backup of a closed tab stays")
	}
	if _, err := os.Stat(stray); err != nil {
		t.Error("a backup of no known tab was removed")
	}
	g, _ = relaunch(sdir)
	if m := texts(g); len(m) != 1 || m[recoveredName] != "not mine" {
		t.Fatalf("recovered %q", m)
	}
	w = g.windows[0]
	w.remove(w.notes[len(w.notes)-1])
	w.newTab()
	keepSession(t, g)
	if _, err := os.Stat(stray); err == nil {
		t.Error("the backup of a recovered tab stays after closing it")
	}
}

// A save cut short leaves its file part written: the next launch has the
// whole text in the tab, unsaved, and leaves the file alone.
func TestSaveCutShort(t *testing.T) {
	dir := t.TempDir()
	sdir, path := filepath.Join(dir, "Session"), filepath.Join(dir, "a.txt")
	const whole = "one, changed\ntwo, changed\n"
	file := textfile.File{Text: whole, Encoding: "utf-16le", EOL: "crlf"}
	setup := func() (*group, *note) {
		os.RemoveAll(sdir)
		g := newGroup(newSession(sdir))
		w := g.newWorkspace()
		w.newTab()
		w.add(testNote(t, path, "one\ntwo\n"), false)
		keepSession(t, g)
		return g, w.active()
	}
	kept := func() bool {
		e, _ := os.ReadDir(filepath.Join(sdir, "saving"))
		return len(e) > 0
	}
	check := func(what string, wantText string, others ...string) *note {
		t.Helper()
		g, _ := relaunch(sdir)
		_, n := g.find(path)
		if n == nil || n.text() != wantText || !n.edited || n.encoding != "utf-16le" || n.lineEnding != "crlf" {
			t.Fatalf("%s: %q", what, texts(g))
		}
		if !slices.Equal(g.recovered.cut, []string{"a.txt"}) || g.recovered.notes != len(others) || kept() {
			t.Fatalf("%s: told %+v, still kept %v", what, g.recovered, kept())
		}
		for _, text := range others {
			if !slices.Contains(slices.Collect(maps.Values(texts(g))), text) {
				t.Fatalf("%s: %q is not in %q", what, text, texts(g))
			}
		}
		// Another crash before the session is stored loses nothing either.
		g, _ = relaunch(sdir)
		for _, text := range append(others, wantText) {
			if !slices.Contains(slices.Collect(maps.Values(texts(g))), text) {
				t.Fatalf("%s, after another crash: %q is not in %q", what, text, texts(g))
			}
		}
		return n
	}

	g, n := setup()
	g.session.guard(n.id, path, file)
	os.WriteFile(path, []byte("one, ch"), 0o600)
	if n := check("part written", whole); !n.conflict {
		t.Error("the file that changed is not told")
	}
	if b, _ := os.ReadFile(path); string(b) != "one, ch" {
		t.Errorf("the launch wrote %q to the file", b)
	}

	g, n = setup()
	g.session.guard(n.id, path, file)
	if n := check("nothing written yet", whole); n.conflict {
		t.Error("a file that did not change is in conflict")
	}

	// More was typed while it saved.
	g, n = setup()
	g.session.guard(n.id, path, file)
	n.setEncoding("utf-16le")
	n.setLineEnding("crlf")
	edit(n, whole+"three")
	keepSession(t, g)
	later := time.Now().Add(time.Minute)
	os.Chtimes(g.session.backupPath(n.id), later, later)
	check("typed since", whole+"three", whole)

	// The same, with a list from before that.
	g, n = setup()
	g.session.guard(n.id, path, file)
	if err := writeAtomic(g.session.backupPath(n.id), []byte(whole+"three")); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(g.session.backupPath(n.id), later, later)
	check("typed since, with an older list", whole+"three", whole)

	// An untitled document saved for the first time, and one the session
	// does not know yet.
	for _, known := range []bool{true, false} {
		os.RemoveAll(sdir)
		os.Remove(path)
		g = newGroup(newSession(sdir))
		w := g.newWorkspace()
		w.newTab()
		edit(w.active(), whole)
		id := w.active().id
		keepSession(t, g)
		if !known {
			w.remove(w.active())
			w.newTab()
			keepSession(t, g)
		}
		g.session.guard(id, path, file)
		os.WriteFile(path, nil, 0o600)
		check("first saved", whole)
	}

	// One written whole is over.
	g, n = setup()
	g.session.guard(n.id, path, file)
	if _, err := textfile.Store(path, file); err != nil {
		t.Fatal(err)
	}
	g, _ = relaunch(sdir)
	if m, _ := g.recovered.message(); m != "" || len(texts(g)) != 0 || kept() {
		t.Fatalf("a save that ended: told %q, %q", m, texts(g))
	}

	// Saving in the app keeps nothing once done.
	_, n = setup()
	edit(n, whole)
	saved := make(chan bool, 1)
	n.ws.save(n, saveNormal, func(ok bool) { saved <- ok })
	if !<-saved || kept() {
		t.Fatalf("after saving, still kept %v", kept())
	}
	if _, err := os.Stat(filepath.Join(sdir, "saving")); err != nil {
		t.Fatalf("the save kept nothing while it ran: %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != whole {
		t.Fatalf("saved %q", b)
	}
}

// The list can be from before the last changes of a file: they come back in
// its tab, or beside it when the file was saved since.
func TestBackupNewerThanList(t *testing.T) {
	dir := t.TempDir()
	sdir, path := filepath.Join(dir, "Session"), filepath.Join(dir, "a.txt")
	for _, c := range []struct {
		what, backup string
		age          time.Duration // of the backup, from now
		want         map[string]string
	}{
		{"changed since", "typed since", time.Minute, map[string]string{"a.txt": "typed since"}},
		{"saved since", "on disk", time.Minute, map[string]string{}},
		{"changed, then saved", "older", -time.Hour, map[string]string{recoveredName: "older"}},
	} {
		os.RemoveAll(sdir)
		g := newGroup(newSession(sdir))
		w := g.newWorkspace()
		w.add(testNote(t, path, "on disk"), false)
		keepSession(t, g)
		backup := g.session.backupPath(w.active().id)
		if err := writeAtomic(backup, []byte(c.backup)); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(c.age)
		os.Chtimes(backup, at, at)
		g, _ = relaunch(sdir)
		if got := texts(g); !maps.Equal(got, c.want) {
			t.Fatalf("%s: unsaved %q, want %q", c.what, got, c.want)
		}
		// Storing keeps what is unsaved, and removes what is not.
		keepSession(t, g)
		g, _ = relaunch(sdir)
		if got := texts(g); !maps.Equal(got, c.want) {
			t.Fatalf("%s, a launch later: unsaved %q, want %q", c.what, got, c.want)
		}
		if _, err := os.Stat(backup); (err == nil) != (len(c.want) > 0) {
			t.Fatalf("%s: the backup is there: %v", c.what, err == nil)
		}
	}
}

// A launch that put a damaged list aside and died leaves none: the earlier
// one stands in again.
func TestMissingList(t *testing.T) {
	dir := t.TempDir()
	sdir := filepath.Join(dir, "Session")
	g := newGroup(newSession(sdir))
	w := g.newWorkspace()
	w.add(testNote(t, filepath.Join(dir, "a.txt"), "a"), false)
	keepSession(t, g)
	relaunch(sdir)
	os.WriteFile(filepath.Join(sdir, "session.json"), nil, 0o600)
	relaunch(sdir)
	g, w = relaunch(sdir)
	if m, _ := g.recovered.message(); !slices.Equal(names(w), []string{"a.txt"}) || m == "" {
		t.Fatalf("opened %q, told %q", names(w), m)
	}
	// A first launch tells nothing.
	g, _ = relaunch(filepath.Join(dir, "New"))
	if m, _ := g.recovered.message(); m != "" {
		t.Fatalf("a first launch told %q", m)
	}
}

// What is kept during a save, and could not be removed after it, goes with
// the next store, but not once another save of the tab runs.
func TestSavingRemovedLater(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(newSession(filepath.Join(dir, "Session")))
	g.newWorkspace().newTab()
	s, f := g.session, textfile.File{Text: "x", Encoding: "utf-8", EOL: "lf"}
	keep := filepath.Join(s.savingDir(), "id.txt")
	s.guard("id", filepath.Join(dir, "a.txt"), f)
	s.over["id"] = true // as when removing it failed
	keepSession(t, g)
	if _, err := os.Stat(keep); err == nil || len(s.over) != 0 {
		t.Fatal("it stays")
	}
	s.over["id"] = true
	done := s.guard("id", filepath.Join(dir, "a.txt"), f)
	keepSession(t, g)
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("removed while a save runs")
	}
	done()
	if _, err := os.Stat(keep); err == nil {
		t.Fatal("it stays after the save")
	}
}
