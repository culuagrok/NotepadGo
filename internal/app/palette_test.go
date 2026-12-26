package app

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"notepad/internal/textfile"
)

func runPalette(t *testing.T, tt *ui.Tester, query string) {
	t.Helper()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	tt.Type(query)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
}

func TestMinimalMenuBar(t *testing.T) {
	var labels []string
	for _, it := range appMenuItems("system") {
		switch it.Role {
		case mygo.RoleAppMenu:
			continue // Native application menu on macOS.
		case mygo.RoleEditMenu:
			labels = append(labels, "Edit")
		case mygo.RoleWindowMenu:
			labels = append(labels, "Window")
		default:
			labels = append(labels, it.Label)
		}
	}
	// Run appends Help after these menus, once the updater is registered.
	want := []string{"File", "Edit", "Find", "View"}
	if runtime.GOOS == "darwin" {
		want = append(want, "Window")
	}
	if !slices.Equal(labels, want) {
		t.Fatalf("menus before Help: %v, want %v", labels, want)
	}
}

func TestSelectionPalette(t *testing.T) {
	tt, n := editing(t, "foo foo foo\nbar")
	defer tt.Close()
	runPalette(t, tt, "quick add next")
	runPalette(t, tt, "quick add next")
	runPalette(t, tt, "quick skip next")
	if len(n.code.Selections()) != 2 || n.code.Selection().Start() != 8 {
		t.Fatalf("skip: %v", n.code.Selections())
	}
	runPalette(t, tt, "single selection")
	if len(n.code.Selections()) != 1 || n.code.Selection().Start() != 8 {
		t.Fatalf("single: %v", n.code.Selections())
	}
	runPalette(t, tt, "select all occurrences")
	if len(n.code.Selections()) != 3 {
		t.Fatalf("all occurrences: %v", n.code.Selections())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(ui.Cmd, ui.KeyL)
	tt.Frame()
	if !strings.Contains(n.code.SelectedText(), "foo foo foo") {
		t.Fatalf("expand to line: %q", n.code.SelectedText())
	}
}

func TestCommandPalette(t *testing.T) {
	w := newGroup(nil).newWorkspace()
	oldMenu, oldGroup := menu, notepad
	defer func() { menu, notepad = oldMenu, oldGroup }()
	menu, notepad = mygo.NewMenu(appMenuItems("system")), w.group()
	n := testNote(t, filepath.Join(t.TempDir(), "test.txt"), "ｶﾞ test ﾊﾟ")
	w.add(n, false)
	tt := ui.NewTester(w.view, 900, 480)
	defer tt.Close()
	tt.Frame()
	n.code.SetSelections(editor.Selection{Head: len("ｶﾞ")}, editor.Selection{Anchor: len(n.text()), Head: len("ｶﾞ test ")})
	tt.Frame()
	runPalette(t, tt, "half height katakana")
	if n.text() != "ガ test パ" || n.code.SelectedText() != "ガ\nパ" {
		t.Fatalf("multi-selection: %q %q %q", n.text(), n.code.SelectedText(), tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if n.text() != n.saved.Text {
		t.Fatalf("undo: %q", n.text())
	}
	runPalette(t, tt, "word wrap")
	if !w.wraps(n) {
		t.Fatalf("menu command: %v", tt.Texts())
	}
	runPalette(t, tt, "select all")
	runPalette(t, tt, "uppercase")
	if !strings.Contains(n.text(), "TEST") {
		t.Fatalf("editor command: %q", n.text())
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	tt.Type("SJIS")
	tt.Frame()
	if !tt.HasText("Automatic → SJIS Code (A)") {
		t.Fatalf("missing code commands: %q", tt.Texts())
	}
	if out := os.Getenv("NOTEPAD_PALETTE_SNAPSHOT"); out != "" {
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Key(ui.Alt, ui.KeyF8)
	tt.Frame()
	if n.encoding != "shift_jis" {
		t.Fatalf("Alt+F8: %q", n.encoding)
	}
	tt.Key(ui.Alt|ui.Shift, ui.KeyF8)
	tt.Frame()
	if n.encoding != "utf-8" {
		t.Fatalf("Alt+Shift+F8: %q", n.encoding)
	}
	// MyGo beta.11 reads the theme once for its palette row height.
	for _, read := range tt.Untracked() {
		if !strings.HasSuffix(filepath.ToSlash(read), "/ui/command/command.go:116") {
			t.Errorf("untracked: %s", read)
		}
	}
	if len(tt.OwnedWrites())+len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactivity: %v %v", tt.OwnedWrites(), tt.StaticEffects())
	}
}

func TestRecentCommands(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(newSession(filepath.Join(dir, "session")))
	w := g.newWorkspace()
	w.add(testNote(t, filepath.Join(dir, "first.txt"), "first"), false)
	tt := ui.NewTester(w.view, 900, 520)
	defer tt.Close()
	tt.Frame()
	for _, query := range []string{"single selection", "reset font", "select all", "paper mode", "select all"} {
		runPalette(t, tt, query)
	}
	want := recentCommands{"editor.selectAll", "view.paper", "view.resetFont"}
	if g.recentCommands != want {
		t.Fatalf("after repeat: %q, want %q", g.recentCommands, want)
	}
	w.add(testNote(t, filepath.Join(dir, "second.txt"), "second"), false)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	y := float32(-1)
	for _, title := range []string{"Select All", "Paper Mode", "Reset Font", "Quick Open…"} {
		box, ok := tt.Find(title)
		if !ok || box.Y <= y {
			t.Fatalf("wrong order at %q: %q", title, tt.Texts())
		}
		y = box.Y
	}
	if !tt.HasText("Recent · ") {
		t.Fatal("missing recent labels")
	}
	tt.Type("paper")
	tt.Frame()
	if !tt.HasText("Paper Mode") || tt.HasText("Recent · ") {
		t.Fatalf("search did not return to the full list: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if g.recentCommands != want {
		t.Fatal("cancelling a search changed history")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := w.active().code.SelectedText(); got != "second" {
		t.Fatalf("Enter should select the current tab's text, got %q", got)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	if err := tt.Click("Paper Mode"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	want = recentCommands{"view.paper", "editor.selectAll", "view.resetFont"}
	if !w.active().paper || g.recentCommands != want {
		t.Fatalf("clicked recent command: paper=%v, history=%q", w.active().paper, g.recentCommands)
	}
	if err := w.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(g.session)
	r.newWorkspace().restore()
	if r.recentCommands != want {
		t.Fatalf("restored history: %q", r.recentCommands)
	}
}

func TestRecentCommandsSkipUnavailable(t *testing.T) {
	tt, n := editing(t, "item")
	defer tt.Close()
	g := n.ws.group()
	g.recentCommands = recentCommands{"Note Color · Pink", "Select All", "Unknown"}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	if tt.HasText("Note Color · Pink") || tt.HasText("Unknown") {
		t.Fatal("unavailable commands shown")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if n.code.SelectedText() != "item" {
		t.Fatal("Enter did not run the first available command")
	}
}

func TestQuickOpen(t *testing.T) {
	dir := t.TempDir()
	w := newGroup(nil).newWorkspace()
	w.add(testNote(t, filepath.Join(dir, "AlphaFile.txt"), "a"), false)
	w.add(testNote(t, filepath.Join(dir, "second.txt"), "b"), false)
	n := testNote(t, filepath.Join(dir, "unopened.md"), "c")
	tt := ui.NewTester(w.view, 900, 500)
	defer tt.Close()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyP)
	tt.Frame()
	tt.Type("alfle")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if w.cur != 0 {
		t.Fatalf("tab jump: %v", tt.Texts())
	}
	runPalette(t, tt, "quick open")
	tt.Type("unopened")
	for deadline := time.Now().Add(3 * time.Second); !tt.HasText(n.title()) && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if w.active().path != n.path {
		t.Fatalf("open: %v", tt.Texts())
	}
	files := nearbyFiles(context.Background(), dir, w.openTabs(), []string{n.path})
	if len(files) != 3 {
		t.Fatalf("duplicates: %+v", files)
	}
}

func TestChangeVisibleFont(t *testing.T) {
	registerPaperFonts()
	for _, tc := range []struct {
		name, family string
		paper, panel bool
	}{
		{"plain", "Dancing Script", false, false},
		{"paper", "Dancing Script", true, false},
		{"paper-panel", "Times New Roman", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.panel && !slices.ContainsFunc(ui.FontFamilies(), func(f ui.FontFamily) bool { return f.Name == tc.family }) {
				t.Skipf("%s is not installed", tc.family)
			}
			dir := t.TempDir()
			w := newGroup(nil).newWorkspace()
			n := testNote(t, filepath.Join(dir, "sample.txt"), "Nét chữ, nết người\nHello everyone! 0123456789\nWWWiii ABC abc")
			w.add(n, false)
			sticky := w.noteWith(testNote(t, filepath.Join(dir, "sticky.txt"), "todo"))
			sticky.setFont("Arial")
			if tc.paper {
				w.setFont("Consolas")
				n.setPaper(true, tc.panel)
			}
			tt := ui.NewTester(w.view, 900, 680)
			defer tt.Close()
			tt.Frame()
			tt.Frame()
			initial := n.code.Font.Family
			before := tt.Image()
			paperSnapshot(t, tt, tc.name+"-before")
			runPalette(t, tt, "change font")
			family := tc.family
			tt.Type(family)
			// The search field holds the name too: wait for the font's own row.
			listed := func() bool { return strings.Count(strings.Join(tt.Texts(), "\n"), family) > 1 }
			for deadline := time.Now().Add(4 * time.Second); !listed() && time.Now().Before(deadline); {
				time.Sleep(10 * time.Millisecond)
				tt.Frame()
			}
			if !listed() {
				t.Fatalf("font not in palette: %v", tt.Texts())
			}
			if tc.panel {
				if err := tt.Click(family); err != nil {
					t.Fatal(err)
				}
			} else {
				tt.Key(0, ui.KeyEnter)
			}
			tt.Frame()
			tt.Frame()
			paperSnapshot(t, tt, tc.name+"-after")
			if tc.panel && !tt.HasText(family) {
				t.Fatal("paper settings did not show the selected font")
			}
			if n.code.Font.Family != family || sticky.active().look().family != "Arial" {
				t.Fatalf("editor=%v, sticky=%v, appearance=%+v", n.code.Font, sticky.active().look().family, w.appearance())
			}
			// Inspect the text area away from the gutter and blinking caret.
			after := tt.Image()
			changed := 0
			for y := 40; y < 180; y++ {
				for x := 95; x < 400; x++ {
					if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
						changed++
					}
				}
			}
			if changed < 100 {
				t.Fatalf("font selection only changed %d pixels", changed)
			}
			if tc.paper {
				n.setPaper(false, false)
				tt.Frame()
				if n.code.Font.Family != "Consolas" {
					t.Fatal("paper font overwrote regular editor font")
				}
				n.setPaper(true, false)
				tt.Frame()
				if n.code.Font.Family != family {
					t.Fatal("lost chosen font when returning to paper")
				}
			}
			runPalette(t, tt, "reset font")
			if n.code.Font.Family != initial || sticky.active().look().family != "Arial" {
				t.Fatalf("reset changed the wrong font: %v", n.code.Font)
			}
		})
	}
}

func TestFontPalette(t *testing.T) {
	dir := t.TempDir()
	w := newGroup(newSession(filepath.Join(dir, "session"))).newWorkspace()
	w.add(testNote(t, filepath.Join(dir, "sample.txt"), "a"), false)
	tt := ui.NewTester(w.view, 900, 480)
	defer tt.Close()
	tt.Frame()
	w.setFont("Consolas")
	tt.Frame()
	if w.active().code.Font.Family != "Consolas" {
		t.Fatal("font did not change")
	}
	if err := w.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(w.group().session).newWorkspace()
	r.restore()
	if r.appearance().FontFamily != "Consolas" {
		t.Fatal("font not restored")
	}
	runPalette(t, tt, "change font")
	for deadline := time.Now().Add(4 * time.Second); !tt.HasText("Default Font") && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if w.active().code.Font.Family != "" {
		t.Fatalf("font reset: %v", tt.Texts())
	}
}

func TestSakuraTransformations(t *testing.T) {
	for i, tc := range []struct{ input, want string }{
		{"（Ａ１） ひらがなガパ。漢字", "(A1) ﾋﾗｶﾞﾅｶﾞﾊﾟ｡漢字"},
		{"a1 がｶﾞﾊﾟ｡", "ａ１　ガガパ。"},
		{"a1 ガｶﾞﾊﾟ｡", "ａ１　ががぱ。"},
		{"Ａ９！ガ", "A9!ガ"},
		{"A9!ｶﾞ", "Ａ９！ｶﾞ"},
		{"がガパコーヒー「。」", "がｶﾞﾊﾟｺｰﾋｰ｢｡｣"},
		{"aがｶﾞﾊﾟ｡", "aがガパ。"},
		{"aガｶﾞﾊﾟ｡", "aガがぱ。"},
		{"a\t日\t", "a   日  "},
		{"a   日  ", "a\t日\t"},
	} {
		f := transformations[i]
		if got := f.apply(tc.input); got != tc.want {
			t.Errorf("%s: %q want %q", f.name, got, tc.want)
		}
	}
}

func TestConversionFailureLeavesDocument(t *testing.T) {
	w := newGroup(nil).newWorkspace()
	n := testNote(t, filepath.Join(t.TempDir(), "a.txt"), "ｶﾞ🙂")
	w.add(n, false)
	n.code.Select(0, len("ｶﾞ"))
	err := n.convertText(conversions[0], func(s string) (string, error) { return narrowAll(s), nil })
	if err == nil || n.content() != n.saved || n.code.Buffer.CanUndo() {
		t.Fatalf("lossy edit: %v %v", n.content(), err)
	}
	for _, c := range conversions {
		if c.decode != nil {
			continue
		}
		if got := textfile.EncodingByID(c.target).ID; got != c.target {
			t.Errorf("%s: unknown encoding %q", c.name, c.target)
		}
	}
}

func TestConversionShortcuts(t *testing.T) {
	const sample = "日本語"
	for _, c := range conversions {
		if c.decode != nil {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			source := c.source
			if source == "auto" {
				source = "euc-jp"
			}
			path := filepath.Join(t.TempDir(), "source.txt")
			raw, err := textfile.EncodeText(sample, source)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			f, stamp, err := textfile.Load(path, "")
			if err != nil {
				t.Fatal(err)
			}
			w := newGroup(nil).newWorkspace()
			n := newNote(path, f, stamp)
			w.add(n, false)
			tt := ui.NewTester(w.view, 900, 480)
			defer tt.Close()
			tt.Frame()
			if c.key.IsZero() {
				runPalette(t, tt, "UTF-16 BE")
			} else {
				tt.Key(c.key.Mods, c.key.Key)
				tt.Frame()
			}
			for deadline := time.Now().Add(2 * time.Second); n.encoding == "windows-1252" && time.Now().Before(deadline); {
				time.Sleep(5 * time.Millisecond)
				tt.Frame()
			}
			if n.text() != sample || n.encoding != c.target {
				t.Fatalf("got %q encoded as %s", n.text(), n.encoding)
			}
			out, err := textfile.Encode(n.content())
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := textfile.DecodeText(out, c.target)
			if err != nil || decoded != sample {
				t.Fatalf("output: %q, %v", decoded, err)
			}
			if disk, err := os.ReadFile(path); err != nil || string(disk) != string(raw) {
				t.Fatal("conversion overwrote the file")
			}
		})
	}
}
