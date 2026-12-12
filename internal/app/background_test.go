package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func waitBackground(t *testing.T, tt *ui.Tester, w *workspace) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		tt.Frame()
		if pic := w.group().picture(w.active().background().Path); pic.bitmap != nil || pic.err != nil {
			tt.Frame()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("background did not finish loading")
}

func TestPaperBackground(t *testing.T) {
	dir := t.TempDir()
	w := newGroup(newSession(dir)).newWorkspace()
	n := testNote(t, filepath.Join(dir, "poem.txt"), "Đầu lòng hai ả tố nga,")
	w.add(n, false)
	n.setPaper(true, true)
	tt := ui.NewTester(w.view, 950, 720)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("Add background…") {
		t.Fatal("missing background picker")
	}
	path := filepath.Join(dir, "nền.svg")
	if err := os.WriteFile(path, []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect width="80" height="40" fill="#ff0000"/></svg>`), 0600); err != nil {
		t.Fatal(err)
	}
	v := defaultPaper()
	v.Pattern, v.Margin = "blank", false
	w.active().setBackground(background{Path: path, Scale: 50, Opacity: 100})
	w.setPaperStyle(v)
	waitBackground(t, tt, w)
	if err := w.group().picture(w.active().background().Path).err; err != nil {
		t.Fatal(err)
	}
	if c := tt.Image().RGBAAt(340, 350); c.R < 245 || c.G > 10 {
		t.Fatalf("background not painted on blank paper: %v", c)
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
	}
	for _, name := range []string{"Background image size", "Background opacity"} {
		if err := tt.Focus(name); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyLeft)
		tt.Frame()
	}
	if b := w.active().background(); b.Scale != 45 || b.Opacity != 95 {
		t.Fatalf("sliders: %+v", b)
	}
	click("Move")
	paperSnapshot(t, tt, "move")
	if n.settingsOpen || !tt.HasText("Done") {
		t.Fatalf("move mode: %v", tt.Texts())
	}
	drag := func() {
		tt.Drag(ui.Point{X: 400, Y: 340}, ui.Point{X: 650, Y: 180})
		tt.Frame()
	}
	n.code.Select(0, 3)
	selection := n.code.Selection()
	drag()
	if b := w.active().background(); b.X < .25 || b.X > .28 || b.Y > -.23 || b.Y < -.26 {
		t.Fatalf("unexpected drag offset: %+v", b)
	}
	if c := tt.Image().RGBAAt(400, 350); c.G < 240 {
		t.Fatalf("old background still visible: %v", c)
	}
	click("Center")
	if b := w.active().background(); b.X != 0 || b.Y != 0 {
		t.Fatalf("center: %+v", b)
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if b := w.active().background(); b.X <= 0 || b.X > .002 {
		t.Fatalf("arrow key: %+v", b)
	}
	drag()
	click("Done")
	if !n.settingsOpen || n.movingBackground || n.edited || n.code.Buffer.CanUndo() || n.code.Selection() != selection {
		t.Fatal("drag changed editor or left move mode active")
	}
	if err := w.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(newSession(dir)).newWorkspace()
	r.restore()
	if r.appearance().Paper != w.appearance().Paper || r.active().background() != n.background() {
		t.Fatal("background not saved independently")
	}
	restored := ui.NewTester(r.view, 380, 460)
	defer restored.Close()
	waitBackground(t, restored, r)
	if r.group().picture(r.active().background().Path).bitmap == nil {
		t.Fatal("saved background not reloaded")
	}
	click("Move")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !n.settingsOpen {
		t.Fatal("escape did not finish positioning")
	}
	click("Remove")
	if len(w.group().pictures) != 0 || n.background() != (background{}) || !tt.HasText("Add background…") {
		t.Fatal("remove did not clear the background")
	}
	click("Close paper settings")
	tt.Type("A")
	tt.Frame()
	if !n.edited {
		t.Fatal("could not type after moving image")
	}
}

func TestMissingPaperBackground(t *testing.T) {
	w := newGroup(nil).newWorkspace()
	w.newTab()
	w.togglePaper()
	w.active().setBackground(background{Path: filepath.Join(t.TempDir(), "missing.png"), Scale: 100, Opacity: 40})
	tt := ui.NewTester(w.view, 800, 600)
	defer tt.Close()
	waitBackground(t, tt, w)
	if !tt.HasText("Image unavailable") {
		t.Fatalf("missing image: %v", tt.Texts())
	}
	if err := tt.Click("Reset"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.appearance().Paper != defaultPaper() || w.group().picture(w.active().background().Path).err != nil {
		t.Fatal("reset did not clear missing image")
	}
}

func TestBackgroundGroups(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(newSession(dir))
	w := g.newWorkspace()
	w.newTab()
	first := w.active()
	w.newTab()
	second := w.active()
	sticky := g.newWorkspace()
	sticky.sticky = true
	sticky.newTab()
	third := sticky.active()
	normal := background{Path: "a.png", Placement: bottomRight, Scale: 45, Opacity: 30}
	pin := background{Path: "b.png", Repeat: originalTiles, TileScale: 25, Scale: 100, Opacity: 75}
	paper := background{Path: "c.svg", Placement: topLeft, Scale: 15, Opacity: 100}
	first.setBackground(normal)
	if second.background().Path != "" {
		t.Fatal("individual image leaked to another note")
	}
	second.setBackground(pin)
	first.applyGroupBackground()
	if second.background() != normal || third.background().Path != "" {
		t.Fatal("normal group not isolated")
	}
	third.setBackground(pin)
	third.applyGroupBackground()
	third.setPaper(true, false)
	second.setPaper(true, false)
	second.setBackground(paper)
	second.applyGroupBackground()
	if first.background() != normal || third.background() != paper {
		t.Fatal("paper does not take precedence on sticky notes")
	}
	third.setPaper(false, false)
	second.setPaper(false, false)
	if third.background() != pin || second.background() != normal {
		t.Fatal("original backgrounds lost")
	}
	first.setBackground(background{})
	second.setBackground(pin)
	second.setPaper(true, false)
	second.setBackground(normal)
	second.setPaper(false, false)
	third.setBackground(paper)
	if err := w.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(newSession(dir)).newWorkspace()
	r.restore()
	if len(r.notes) != 2 || len(r.group().windows) != 2 {
		t.Fatal("empty notes with backgrounds lost")
	}
	a, b, c := r.notes[0], r.notes[1], r.group().windows[1].active()
	if a.background().Path != "" || b.background() != pin || c.background() != paper {
		t.Fatal("session lost local overrides")
	}
	a.useGroupBackground()
	c.useGroupBackground()
	if a.background() != normal || c.background() != pin {
		t.Fatal("group settings lost")
	}
	b.setPaper(true, false)
	if b.background() != normal {
		t.Fatal("paper override lost")
	}
	b.useGroupBackground()
	if b.background() != paper {
		t.Fatal("paper group lost")
	}
	r.newTab()
	if r.active().background() != normal {
		t.Fatal("new note did not inherit")
	}
	r.setSticky(true)
	if r.active().background() != pin {
		t.Fatal("sticky note did not inherit")
	}
	r.active().setPaper(true, false)
	if r.active().background() != paper {
		t.Fatal("paper note did not inherit")
	}
}

func TestBackgroundControls(t *testing.T) {
	g := newGroup(nil)
	w := g.newWorkspace()
	oldMenu, oldGroup := menu, notepad
	defer func() { menu, notepad = oldMenu, oldGroup }()
	menu, notepad = mygo.NewMenu(appMenuItems("system")), g
	w.newTab()
	n := w.active()
	tt := ui.NewTester(w.view, 900, 580)
	defer tt.Close()
	tt.Frame()
	item := menu.ItemByID("background")
	item.Click(item, nil)
	tt.Frame()
	if !tt.HasText("Add background…") || n.paper {
		t.Fatalf("normal settings unavailable: %v", tt.Texts())
	}
	path := filepath.Join(t.TempDir(), "tile.svg")
	if err := os.WriteFile(path, []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="60" height="60"><rect width="60" height="60" fill="#e32319"/></svg>`), 0600); err != nil {
		t.Fatal(err)
	}
	n.setBackground(background{Path: path, Scale: 35, Opacity: 100})
	waitBackground(t, tt, w)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
	}
	checkRed := func(x, y int, want bool) {
		t.Helper()
		c := tt.Image().RGBAAt(x, y)
		if (c.R > 200 && c.G < 65 && c.B < 65) != want {
			t.Fatalf("pixel %d,%d = %v, want tile %v", x, y, c, want)
		}
	}
	click("Background placement")
	click("Bottom right")
	paperSnapshot(t, tt, "normal-corner")
	checkRed(580, 500, true)
	checkRed(100, 130, false)
	tt.Resize(1100, 700)
	tt.Frame()
	checkRed(780, 600, true)
	checkRed(580, 500, false)
	click("Apply to all normal notes")
	if g.backgrounds.Normal == nil || g.backgrounds.Normal.Placement != bottomRight || n.backgrounds.Normal != nil {
		t.Fatal("apply to all normal notes failed")
	}
	other := g.newWorkspace()
	other.newTab()
	peer := ui.NewTester(other.view, 500, 400)
	defer peer.Close()
	peer.Frame()
	if g.picture(path).views != 2 || peer.Image().RGBAAt(460, 340).G > 65 {
		t.Fatal("second window did not share the pinned image")
	}
	click("Repeat pattern")
	if n.background().Repeat != originalTiles || n.background().TileScale != 100 || g.backgrounds.Normal.Placement != bottomRight {
		t.Fatal("repeat did not stay local")
	}
	checkRed(110, 100, true)
	checkRed(780, 600, true)
	if err := tt.Focus("Background tile size"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if n.background().TileScale != 105 {
		t.Fatal("tile size slider did not apply")
	}
	click("Background based on")
	click("Page size")
	if n.background().Repeat != pageTiles || n.background().TileScale != 35 {
		t.Fatal("page-relative repeat failed")
	}
	click("Repeat pattern")
	if n.background().Repeat != "" || n.background().Placement != bottomRight || n.background().Scale != 35 {
		t.Fatal("turning repeat off did not restore the single picture")
	}
	checkRed(110, 100, false)
	click("Use group background")
	checkRed(110, 100, false)
	click("Remove")
	if n.background().Path != "" || g.backgrounds.Normal == nil {
		t.Fatal("could not hide group background")
	}
	if g.picture(path).views != 1 || !tt.HasText("Remove from all normal notes") {
		t.Fatal("removing a local image should keep the shared image available")
	}
	click("Use group background")
	waitBackground(t, tt, w)
	click("Close background settings")
	w.setSticky(true)
	tt.Resize(340, 340)
	tt.Frame()
	click("Note color")
	if err := tt.ChooseMenuItem("Background…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Add background…") || n.paper {
		t.Fatal("sticky settings unavailable")
	}
	n.setBackground(background{Path: path, Scale: 100, Opacity: 100, Repeat: originalTiles, TileScale: 25})
	waitBackground(t, tt, w)
	paperSnapshot(t, tt, "sticky-background")
	click("Apply to all sticky notes")
	click("Close background settings")
	checkRed(25, 100, true)
	checkRed(300, 300, true)
	if n.edited || n.code.Buffer.CanUndo() || g.backgrounds.Sticky == nil || g.backgrounds.Sticky.Repeat != originalTiles {
		t.Fatal("sticky repeat did not apply cleanly")
	}
	other.active().setBackground(background{})
	other.active().applyGroupBackground()
	peer.Frame()
	tt.Frame()
	if g.backgrounds.Normal != nil || g.picture(path).views != 1 || n.background().Repeat != originalTiles {
		t.Fatal("removing normal backgrounds affected the sticky group")
	}
	checkRed(25, 100, true)
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
	if o := tt.OwnedWrites(); len(o) > 0 {
		t.Errorf("writes during construction: %v", o)
	}
}

func TestNativePattern(t *testing.T) {
	dir := t.TempDir()
	red, blue := color.RGBA{230, 30, 20, 255}, color.RGBA{20, 30, 230, 255}
	tile := image.NewRGBA(image.Rect(0, 0, 12, 8))
	for y := range 8 {
		for x := range 12 {
			if x < 6 && y < 4 {
				tile.SetRGBA(x, y, red)
			} else {
				tile.SetRGBA(x, y, blue)
			}
		}
	}
	f, err := os.Create(filepath.Join(dir, "tiny.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, tile); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tiny.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="12" height="8"><rect width="12" height="8" fill="#141ee6"/><rect width="6" height="4" fill="#e61e14"/></svg>`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{"png", "svg"} {
		t.Run(ext, func(t *testing.T) {
			path := filepath.Join(dir, "tiny."+ext)
			img, err := readBackground(path)
			if err != nil {
				t.Fatal(err)
			}
			if img.blockWidth < 256 || img.blockHeight < 256 {
				t.Fatal("unbatched small pattern")
			}
			for _, zoom := range []int{1, 2} {
				b := background{Path: path, Repeat: originalTiles, TileScale: zoom * 100, Scale: 100, Opacity: 100}
				tt := ui.NewTester(func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
						b.draw(p, r, backgroundPicture{backgroundImage: img}, s.Hex("#ffffff"))
					})
				}, 391, 307)
				defer tt.Close()
				for _, size := range []int{391, 843} {
					tt.Resize(float32(size), float32(size-84))
					tt.Frame()
					frame := tt.Image()
					for y := 1; y < size-84; y += 2 {
						for x := 1; x < size; x += 2 {
							want := blue
							if (x/zoom)%12 < 6 && (y/zoom)%8 < 4 {
								want = red
							}
							if got := frame.RGBAAt(x, y); (got.R > got.B) != (want == red) || got.A != 255 || got.G > 50 {
								t.Fatalf("%d%% at %d,%d got %v, want %v", zoom*100, x, y, got, want)
							}
						}
					}
				}
			}
		})
	}
	legacy := background{Path: "old.png", Placement: repeatImage, Scale: 45, Opacity: 30}.normalized()
	if legacy.Repeat != pageTiles || legacy.TileScale != 45 {
		t.Fatalf("lost prior repeat settings: %+v", legacy)
	}
}
