package app

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestPreferencesDefaults(t *testing.T) {
	p := newPreferences(newGroup(nil), t.TempDir())
	m := p.keys
	seen := map[string]string{}
	for _, c := range m.list {
		if v := seen[c.id]; v != "" {
			t.Error(c.id, v, c.title)
		}
		seen[c.id] = c.title
	}
	if len(m.info) != len(m.list) {
		t.Errorf("duplicate ids %d/%d", len(m.info), len(m.list))
	}
	if _, err := m.resolve(m.file); err != nil {
		t.Error(err)
	}
	for id, ks := range m.active {
		for _, k := range ks {
			if v, err := parseShortcut(k.text()); err != nil || v != k {
				t.Errorf("%s %s %q: %v %v", id, k, k.text(), v, err)
			}
		}
	}
	t.Log(len(m.list), len(p.defs))
	k := shortcut{first: ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyS}}
	if !slices.Contains(m.active["file.saveAs"], k) {
		t.Errorf("missing Save As %v", m.active)
	}
	p.initialize()
	if p.problem != [2]string{} {
		t.Fatal(p.problem)
	}
}

func TestReferenceKeys(t *testing.T) {
	m := newKeymap()
	for id, refs := range referenceKeys {
		if _, ok := m.info[id]; !ok {
			t.Errorf("unknown ID %q", id)
		}
		for _, v := range refs {
			if v != "" {
				if _, err := parseShortcut(v); err != nil {
					t.Errorf("%s %q %v", id, v, err)
				}
			}
		}
	}
}

func prefFixture(t *testing.T) (*workspace, *preferences) {
	t.Helper()
	dir := t.TempDir()
	g := newGroup(nil)
	w := g.newWorkspace()
	w.add(testNote(t, filepath.Join(dir, "test.txt"), "Hello world"), false)
	oldMenu, oldGroup := menu, notepad
	t.Cleanup(func() { menu, notepad = oldMenu, oldGroup })
	menu, notepad = mygo.NewMenu(appMenuItems("system")), g
	p := newPreferences(g, dir)
	g.prefs = p
	p.initialize()
	return w, p
}

func prefImage(t *testing.T, tt *ui.Tester, name string) {
	if path := os.Getenv("NOTEPAD_PREFS_SNAPSHOT"); path != "" {
		f, err := os.Create(filepath.Join(path, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPreferencesUI(t *testing.T) {
	_, p := prefFixture(t)
	tt := ui.NewTester(p.view, 980, 680)
	defer tt.Close()
	frame := func() { tt.Frame(); tt.Frame() }
	click := func(text string) {
		t.Helper()
		if err := tt.Click(text); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
	}
	frame()
	prefImage(t, tt, "settings")
	click("Keyboard Shortcuts")
	tt.Type("save all")
	frame()
	prefImage(t, tt, "keys")
	if !tt.HasText("Notepad++") {
		t.Fatal(tt.Texts())
	}
	click("Record shortcut")
	tt.Key(ui.Cmd|ui.Shift, ui.KeyS)
	frame()
	if !tt.HasText("Reassign") {
		t.Fatal("missing recorded conflict", tt.Texts())
	}
	click("Cancel")
	click("Notepad++")
	prefImage(t, tt, "conflict")
	if ui.Cmd == ui.Ctrl && (!tt.HasText("Reassign") || !tt.HasText("Save As")) {
		t.Fatal(tt.Texts())
	}
	if ui.Cmd != ui.Ctrl {
		return
	}
	click("Reassign")
	if len(p.keys.active["file.saveAs"]) != 0 || !strings.Contains(p.keys.active["file.saveAll"][0].text(), "Shift") {
		t.Fatal(p.keys.file, tt.Texts())
	}
	if len(tt.OwnedWrites())+len(tt.StaticEffects())+len(tt.Untracked()) != 0 {
		t.Errorf("reactivity %v %v %v", tt.OwnedWrites(), tt.StaticEffects(), tt.Untracked())
	}
}

func TestPreferenceRouting(t *testing.T) {
	w, p := prefFixture(t)
	n := w.active()
	tt := ui.NewTester(w.view, 900, 520)
	defer tt.Close()
	frame := func() { tt.Frame(); tt.Frame() }
	frame()
	k := func(s string) shortcut {
		v, err := parseShortcut(s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	set := func(id string, ks ...shortcut) {
		t.Helper()
		if err := p.edit(1, p.keys.change(id, ks, false)); err != nil {
			t.Fatal(err)
		}
		frame()
	}
	set("edit.swapCase", k("Ctrl+K Ctrl+S"))
	tt.Key(ui.Ctrl, ui.KeyK)
	tt.Key(ui.Ctrl, ui.KeyS)
	frame()
	if n.text() != "hELLO world" {
		t.Errorf("chord %q", n.text())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	frame()
	if n.text() != "Hello world" {
		t.Errorf("undo %q", n.text())
	}
	set("view.toggleWordWrap", k("F6"))
	tt.Key(ui.Alt, ui.KeyZ)
	frame()
	if w.wraps(n) {
		t.Error("old wrap key worked")
	}
	tt.Key(0, ui.KeyF6)
	frame()
	if !w.wraps(n) {
		t.Error("new wrap key failed")
	}
	set("editor.selectAll", k("F7"))
	tt.Key(ui.Cmd, ui.KeyA)
	frame()
	if n.code.SelectedText() != "" {
		t.Error("old editor binding worked")
	}
	tt.Key(0, ui.KeyF7)
	frame()
	if n.code.SelectedText() != n.text() {
		t.Error("new editor binding failed")
	}
	set("editor.selectAll")
	tt.Key(ui.Cmd, ui.KeyF)
	frame()
	if n.find.bar.Peek() == nil {
		t.Fatalf("find missing %v", tt.Texts())
	}
	f := n.find.bar.Peek()
	set("findPanel.regex", k("F6"))
	tt.Key(ui.Alt, ui.KeyR)
	frame()
	if f.Regexp().Peek() {
		t.Fatal("old regex key")
	}
	tt.Key(0, ui.KeyF6)
	frame()
	if !f.Regexp().Peek() {
		t.Fatal("new regex key")
	}
	tt.Key(0, ui.KeyEscape)
	frame()
	if n.find.bar.Peek() != nil {
		t.Error("find still open")
	}
	if len(tt.OwnedWrites())+len(tt.StaticEffects()) != 0 {
		t.Errorf("reactivity %v %v", tt.OwnedWrites(), tt.StaticEffects())
	}
}

func TestPreferenceJSON(t *testing.T) {
	w, p := prefFixture(t)
	for i := range configNames {
		if _, _, err := p.decode(i, p.defaultsJSON(i)); err != nil {
			t.Fatal(configNames[i], err)
		}
	}
	w.openNow([]string{p.path(1)})
	tt := ui.NewTester(w.view, 980, 660)
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	prefImage(t, tt, "json")
	if !tt.HasText("Read only") {
		t.Fatal(tt.Texts())
	}
	tt.Type(" ")
	tt.Frame()
	if !w.active().edited {
		t.Fatal("JSON user editor lost focus")
	}
	if err := p.edit(1, p.keys.file); err == nil {
		t.Fatal("overwrote an edited tab")
	}
}

func TestPreferenceSettings(t *testing.T) {
	w, p := prefFixture(t)
	n := w.active()
	tt := ui.NewTester(w.view, 900, 560)
	defer tt.Close()
	tt.Frame()
	tt.Type("abc")
	tt.Frame()
	data := []byte(`{"version":1,"editor.tabSize":2,"editor.wordWrap":"on","editor.fontSize":18,"sticky.fontSize":22,"editor.paper.ink":"#aa11bb"}`)
	if err := p.save(0, data); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if n.code.TabSize != 2 || !n.code.SoftWrap || n.code.Font.Size != 18 || p.g.sticky.FontSize != 22 || p.g.normal.Paper.Ink != "#aa11bb" {
		t.Fatal(n.code.TabSize, n.code.Font, n.code.SoftWrap, p.current)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if n.text() != "Hello world" {
		t.Error("undo after settings change", n.text())
	}
	p2 := newPreferences(newGroup(nil), p.dir)
	p2.initialize()
	if p2.current["editor.tabSize"] != float64(2) {
		t.Fatalf("lost setting %v", p2.problem)
	}
	for _, s := range []string{`{"version":1,"editor.tabSize":666}`, `{"version":1,"editor.tabSize":4,"editor.tabSize":3}`, `{"version":1,"unknown":true}`, `{"version":1`, `null`} {
		p2.read(0, []byte(s))
		if p2.problem[0] == "" || p2.current["editor.tabSize"] != float64(2) {
			t.Fatal("invalid settings accepted", s)
		}
	}
	p2.read(0, data)
	if err := os.WriteFile(p2.path(0), []byte(`{"version":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := p2.save(0, data); err == nil {
		t.Error("overwrote other editor")
	}
}

func TestPreferenceMigration(t *testing.T) {
	g := newGroup(nil)
	g.normal.FontSize = 24
	g.sticky.FontSize = 17
	g.normal.Paper.Size = 26
	wrap := false
	g.wrap = &wrap
	g.newMode = modePaper
	p := newPreferences(g, t.TempDir())
	g.prefs = p
	p.initialize()
	if p.current["editor.fontSize"] != float64(24) || p.current["sticky.fontSize"] != float64(17) || p.current["editor.wordWrap"] != "off" || p.current["editor.paper.size"] != float64(26) {
		t.Fatal(p.current)
	}
	if err := p.save(0, p.empty(0)); err != nil {
		t.Fatal(err)
	}
	g.normal.FontSize = 24
	p.initialize()
	if g.normal.FontSize != 0 || g.wrap != nil || g.newMode != "" {
		t.Error("reset reimported legacy state")
	}
}

func TestPreferenceCollision(t *testing.T) {
	_, p := prefFixture(t)
	for _, s := range []string{`{"version":1,"bindings":[{"command":"edit.swapCase","keys":["CmdOrCtrl+K"]}]}`,
		`{"version":1,"bindings":[{"command":"edit.swapCase","keys":["CmdOrCtrl+S"]}]}`,
		`{"version":1,"bindings":[{"command":"edit.swapCase","keys":["X"]}]}`,
		`{"version":1,"bindings":[{"command":"fake","keys":[]}]}`} {
		if _, _, err := p.decode(1, []byte(s)); err == nil {
			t.Errorf("bad shortcut %s", s)
		}
	}
}

func TestPreferencesMultipleWindows(t *testing.T) {
	w, p := prefFixture(t)
	other := w.group().newWorkspace()
	other.sticky = true
	other.add(testNote(t, filepath.Join(p.dir, "sticky.txt"), "Sticky"), false)
	a := ui.NewTester(w.view, 900, 560)
	defer a.Close()
	b := ui.NewTester(other.view, 380, 430)
	defer b.Close()
	a.Frame()
	b.Frame()
	v := p.capture()
	v["editor.fontSize"] = float64(16)
	v["sticky.fontSize"] = float64(22)
	if err := p.edit(0, p.overrides(v)); err != nil {
		t.Fatal(err)
	}
	a.Frame()
	b.Frame()
	if w.active().code.Font.Size != 16 || other.active().code.Font.Size != 22 {
		t.Fatal("appearance was not shared")
	}
	key, err := parseShortcut("F7")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.edit(1, p.keys.change("editor.selectAll", []shortcut{key}, false)); err != nil {
		t.Fatal(err)
	}
	a.Frame()
	b.Frame()
	for i, tt := range []*ui.Tester{a, b} {
		tt.Key(0, ui.KeyF7)
		tt.Frame()
		n := p.g.windows[i].active()
		if n.code.SelectedText() != n.text() {
			t.Errorf("window %d missed key", i)
		}
	}
}

func TestPreferencesRecovery(t *testing.T) {
	_, p := prefFixture(t)
	v := p.capture()
	v["editor.tabSize"] = float64(3)
	if err := p.edit(0, p.overrides(v)); err != nil {
		t.Fatal(err)
	}
	broken := []byte("{")
	if err := os.WriteFile(p.path(0), broken, 0600); err != nil {
		t.Fatal(err)
	}
	p.read(0, broken)
	if p.problem[0] == "" {
		t.Fatal("no error shown")
	}
	data, err := os.ReadFile(p.path(0) + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	if err = p.save(0, data); err != nil {
		t.Fatal(err)
	}
	if p.current["editor.tabSize"] != float64(3) || p.problem[0] != "" {
		t.Fatal("restore failed")
	}
}

func TestShortcutSuggestions(t *testing.T) {
	_, p := prefFixture(t)
	p.page.Set(1)
	tt := ui.NewTester(p.view, 980, 820)
	defer tt.Close()
	tt.Frame()
	tt.Type("bracket")
	tt.Frame()
	tt.Frame()
	for _, label := range []string{"Notepad++", "Sublime Text", "VS Code"} {
		if !tt.HasText(label) {
			t.Fatal(label, tt.Texts())
		}
	}
	if ui.Cmd == ui.Ctrl {
		if err := tt.Click("Sublime Text"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
		if !tt.HasText("Minimize Window") || !tt.HasText("Reassign") {
			t.Fatal(tt.Texts())
		}
		prefImage(t, tt, "shortcut-suggestions")
	}
}
