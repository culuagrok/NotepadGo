package app

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func paperSnapshot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("NOTEPAD_PAPER_SNAPSHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStickyPaperFont(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(newSession(filepath.Join(dir, "Session")))
	w := g.newWorkspace()
	w.add(testNote(t, filepath.Join(dir, "draft.txt"), "draft"), false)
	sticky := w.noteWith(testNote(t, filepath.Join(dir, "todo.txt"), "todo"))
	sticky.setFont("Arial")
	w.setFont("Consolas")
	w.active().setPaper(true, false)
	sticky.active().setPaper(true, true)
	tt := ui.NewTester(sticky.view, 840, 720)
	defer tt.Close()
	tt.Frame()
	for _, label := range []string{"Handwriting font", "Editor font"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
	}
	style := defaultPaper()
	style.Font, style.Size = "Dancing Script", 28
	w.setPaperStyle(style)
	tt.Frame()
	if f := sticky.active().code.Font; f.Family != "Arial" || f.Size != float32(defaultPaper().Size) {
		t.Fatalf("sticky paper font changed: %v", f)
	}
	if l := w.active().look(); l.family != style.Font || l.size != 28 {
		t.Fatalf("normal paper font: %+v", l)
	}
	if err := w.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(newSession(g.session.dir))
	r.newWorkspace().restore()
	if r.normal != g.normal || r.sticky != g.sticky {
		t.Fatalf("restored paper: normal %+v, sticky %+v", r.normal, r.sticky)
	}
}

func TestPaperMode(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(newSession(filepath.Join(dir, "Session")))
	w := g.newWorkspace()
	sample := "Thứ hai, ngày 7 tháng 9\n\n                    Mùa thu đến lớp\n\n   Sáng nay, con đường đến trường thơm mùi lá mới.\nNắng xuyên qua tán phượng, rơi thành những đốm nhỏ\ntrên trang vở màu kem. Tiếng trống đầu giờ vang lên.\n\n   Mình mở hộp bút và viết dòng chữ đầu tiên thật chậm.\nMột năm học mới đã bắt đầu!\n\n                                      An"
	n := testNote(t, filepath.Join(dir, "Mùa thu.txt"), sample)
	w.add(n, false)
	tt := ui.NewTester(w.view, 1024, 720)
	defer tt.Close()
	tt.Frame()
	tt.Key(ui.Cmd|ui.Alt, ui.KeyP)
	tt.Frame()
	tt.Frame()
	if !n.paper || !tt.HasText("Paper Mode") || n.code.Font.Family != "Patrick Hand" || n.code.LineNumbers != editor.LineNumbersOff {
		t.Fatalf("paper on: %v %v %v", n.paper, n.code.Font, tt.Texts())
	}
	paperSnapshot(t, tt, "ruled")
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
	}
	click("4 ô ly")
	click("Purple ink")
	click("White paper")
	if g.normal.Paper.Pattern != "school4" || g.normal.Paper.Ink != "#65369b" || g.normal.Paper.Sheet != "#ffffff" {
		t.Fatalf("style did not apply: %+v", g.normal.Paper)
	}
	paperSnapshot(t, tt, "school")
	click("Handwriting font")
	click("Dancing Script")
	if n.code.Font.Family != "Dancing Script" {
		t.Fatal(n.code.Font)
	}
	paperSnapshot(t, tt, "script")
	click("Close paper settings")
	if !n.paper || n.settingsOpen {
		t.Fatal("closing the panel turned off the paper")
	}
	if n.edited || n.text() != sample || n.code.Buffer.CanUndo() {
		t.Fatal("styling edited the file")
	}
	n.code.Select(0, 0)
	tt.Type("A")
	tt.Frame()
	if n.text() != "A"+sample {
		t.Fatalf("typing after close: %q", n.text())
	}
	w.newTab()
	tt.Frame()
	if w.active().paper || w.active().code.Font.Family != "" {
		t.Fatal("normal tab inherited paper")
	}
	w.choose(n)
	tt.Frame()
	if err := w.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(g.session).newWorkspace()
	r.restore()
	if r.active() == nil || !r.active().paper || r.appearance().Paper != g.normal.Paper || r.active().text() != n.text() {
		t.Fatal("session did not restore paper")
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeyP)
	tt.Frame()
	if n.paper || n.code.Font.Family != "" || n.code.LineHeight != 0 || n.code.LineNumbers != editor.LineNumbersOn {
		t.Fatal("normal appearance not restored")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if n.text() != sample {
		t.Fatal("lost undo")
	}
	if len(tt.Untracked()) > 0 || len(tt.StaticEffects()) > 0 || len(tt.OwnedWrites()) > 0 {
		t.Fatalf("reactivity: %v %v %v", tt.Untracked(), tt.StaticEffects(), tt.OwnedWrites())
	}
}

func TestPaperScrolling(t *testing.T) {
	tt, n := editing(t, strings.Repeat("Dòng chữ trên trang giấy\n", 55))
	defer tt.Close()
	runPalette(t, tt, "paper settings")
	if !n.paper || !n.settingsOpen {
		t.Fatal("missing paper settings")
	}
	n.setPaper(true, false)
	tt.Frame()
	tt.Frame()
	paperSnapshot(t, tt, "before")
	// Sample a column away from glyphs and the scrollbar. The ruling must
	// move with the text, including a partial line of precise wheel input.
	before := tt.Image()
	tt.Wheel(ui.Point{X: 120, Y: 144}, 0, 91, true, 0)
	tt.Frame()
	if n.code.ScrollY() == 0 {
		t.Fatal("did not scroll")
	}
	after := tt.Image()
	offset := int(math.Round(n.code.ScrollY()))
	lines := 0
	for y := 80; y < 330-offset; y++ {
		if before.RGBAAt(410, y+offset).R < 230 {
			lines++
			if after.RGBAAt(410, y).R >= 230 {
				t.Fatalf("line at %d did not follow scroll by %d", y+offset, offset)
			}
		}
	}
	if lines == 0 {
		t.Fatal("no horizontal rules visible")
	}
	paperSnapshot(t, tt, "after")
	n.ws.zoomIn()
	tt.Frame()
	tt.SetScale(1.25)
	tt.Frame()
	paperSnapshot(t, tt, "zoom")
	tt.Resize(360, 430)
	n.setPaper(true, true)
	tt.Frame()
	tt.Frame()
	paperSnapshot(t, tt, "small")
}

func TestPaperControls(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(newSession(dir))
	w := g.newWorkspace()
	w.newTab()
	tt := ui.NewTester(w.view, 980, 820)
	defer tt.Close()
	tt.Frame()
	w.togglePaper()
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	for _, pat := range paperPatterns {
		click(pat.label)
		if g.normal.Paper.Pattern != pat.id {
			t.Fatalf("did not select %s", pat.id)
		}
	}
	click("Practice")
	click("Red margin")
	if g.normal.Paper.Margin {
		t.Error("margin still enabled")
	}
	for _, name := range []string{"Paper font size", "Paper line spacing", "Paper line strength"} {
		if err := tt.Focus(name); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyRight)
		tt.Frame()
	}
	if g.normal.Paper.Size != 24 || g.normal.Paper.Spacing != 160 || g.normal.Paper.Strength != 50 || w.active().code.Font.Size != 24 {
		t.Fatalf("slider changes: %+v", g.normal.Paper)
	}
	if err := w.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(newSession(dir)).newWorkspace()
	r.restore()
	if r.active() == nil || !r.active().paper || r.appearance().Paper != g.normal.Paper {
		t.Fatal("empty page lost on restore")
	}
	click("Reset")
	if g.normal.Paper != defaultPaper() {
		t.Errorf("reset: %+v", g.normal.Paper)
	}
	click("Close paper settings")
	click("Paper settings")
	click("Exit Paper Mode")
	if w.active().paper || w.active().edited {
		t.Fatal("exit did not restore blank editor")
	}
}

func TestPaperMarkdown(t *testing.T) {
	w := newGroup(nil).newWorkspace()
	n := testNote(t, filepath.Join(t.TempDir(), "notes.md"), "# Heading\n\n*some text*\n")
	w.add(n, false)
	tt := ui.NewTester(w.view, 900, 500)
	defer tt.Close()
	tt.Frame()
	n.code.Select(3, 5)
	for range 3 {
		w.togglePaper()
		tt.Frame()
		tt.Frame()
		if n.liveOn() || n.hasOutline() || !n.preview || n.code.SelectedText() != "ea" {
			t.Fatal("editor state changed while switching to paper")
		}
		w.togglePaper()
		tt.Frame()
		tt.Frame()
		if !n.liveOn() || !n.hasOutline() || n.code.SelectedText() != "ea" {
			t.Fatal("preview not restored")
		}
	}
}
