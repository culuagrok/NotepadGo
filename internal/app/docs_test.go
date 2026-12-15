package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

// Render the README from the same views and shortcuts as the app. Set
// NOTEPAD_DOCS to the absolute output directory and run go test -count=1
// ./internal/app -run '^TestReadmeScreenshots$' to refresh the PNGs.
func TestReadmeScreenshots(t *testing.T) {
	dir := os.Getenv("NOTEPAD_DOCS")
	if dir == "" {
		t.Skip("set NOTEPAD_DOCS to render the README")
	}
	registerPaperFonts()
	oldLook, oldMenu, oldGroup := lookID.Peek(), menu, notepad
	defer func() {
		lookID.Set(oldLook)
		menu, notepad = oldMenu, oldGroup
	}()
	menu = mygo.NewMenu(appMenuItems("light"))
	const scale = 2
	save := func(name string, tt *ui.Tester) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		if closeErr := f.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	tab := func(w *workspace, path, text string) *note {
		n := newNote(path, textfile.File{Text: text, Encoding: textfile.DefaultEncoding, EOL: "lf"}, textfile.Stamp{})
		w.add(n, false)
		return n
	}
	show := func(w *workspace, theme string, width, height float32) *ui.Tester {
		lookID.Set(theme)
		notepad = w.group()
		tt := ui.NewTester(w.view, width, height)
		tt.SetScale(scale)
		tt.Frame()
		tt.Frame()
		return tt
	}
	capture := func(tt *ui.Tester) *ui.Bitmap {
		defer tt.Close()
		tt.Frame()
		return ui.NewBitmap(tt.Image())
	}
	// Arrange independent window captures at their native resolution.
	window := func(p *ui.Painter, shot *ui.Bitmap, x, y float32) {
		width, height := shot.Size()
		r := ui.Rect{X: x, Y: y, W: float32(width) / scale, H: float32(height) / scale}
		p.Shadow(r, 11, 0, 14, 30, -5, s.RGBA(29, 42, 76, 0.24))
		p.Shadow(r, 11, 0, 2, 5, 0, s.RGBA(29, 42, 76, 0.12))
		p.Clip(r, 11, func() { p.Image(shot, r, ui.FillBox) })
	}
	desktop := func(name string, height float32, draw func(*ui.Painter)) {
		tt := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				p.FillGradient(r, ui.LinearGradient{From: s.Hex("#fff3d2"), To: s.Hex("#c5dbfc"), Angle: 122}, 0)
				grid := s.RGBA(73, 97, 150, 0.08)
				for x := float32(0); x < r.W; x += 24 {
					p.Fill(ui.Rect{X: x, W: 0.6, H: r.H}, grid, 0)
				}
				for y := float32(0); y < r.H; y += 24 {
					p.Fill(ui.Rect{Y: y, W: r.W, H: 0.6}, grid, 0)
				}
				draw(p)
			})
		}, 1120, height)
		defer tt.Close()
		tt.SetScale(scale)
		tt.Frame()
		save(name, tt)
	}

	const project = `{
  "title": "First light in Hội An",
  "camera": "35 mm",
  "film": "Portra 400",
  "frames": 36,
  "locations": [
    "Thu Bồn River",
    "Central Market",
    "Old Town"
  ],
  "export": {
    "format": "jpeg",
    "quality": 92
  }
}`
	code := newGroup(nil).newWorkspace()
	tab(code, "route.md", "")
	tab(code, "roll-01.json", project)
	tab(code, "captions.txt", "")
	code.choose(code.notes[1])
	code.setTextSize(16)
	editor := show(code, "midnight", 680, 442)
	editor.SetFocused(false)
	dark := capture(editor)

	journal := newGroup(nil).newWorkspace()
	page := tab(journal, "Field notes.txt", `Sunday, 6:10 am

The boats came in just before sunrise.
A woman in a yellow coat waved at us
from the other side of the river.

I had one frame left. I took it.`)
	page.setPaper(true, false)
	stationery := defaultPaper()
	stationery.Font, stationery.Size = "Dancing Script", 26
	journal.setPaperStyle(stationery)
	light := capture(show(journal, "light", 536, 388))
	data, err := os.ReadFile("../../assets/icon.png")
	if err != nil {
		t.Fatal(err)
	}
	icon, err := ui.DecodeBitmap(data)
	if err != nil {
		t.Fatal(err)
	}
	desktop("screenshot", 648, func(p *ui.Painter) {
		p.Image(icon, ui.Rect{X: 46, Y: 34, W: 68, H: 68}, ui.Contain)
		p.Glyphs(ui.Shape("NotepadGo", ui.Font{Size: 44, Weight: 700}), 130, 83, s.Hex("#142643"))
		p.Glyphs(ui.Shape("A simple notepad. Nothing in your way.", ui.Font{Size: 22, Weight: 500}), 666, 77, s.Hex("#304566"))
		window(p, dark, 48, 136)
		window(p, light, 536, 214)
	})

	const plan = `# Hội An by bike
A slow morning along the **Thu Bồn River**.

## Photo stops
| Time | Place | Shot |
|---|---|---|
| 06:00 | Riverbank | Boats in the mist |
| 07:30 | Central Market | Fruit stalls |
| 09:00 | Old Town | Yellow walls |

## A weekend in Hội An
` + "```mermaid\n" + `mindmap
  root((Hội An))
    River
      Boats
      Sunrise
    Market
      Mangoes
      Flowers
    Old Town
      Lanterns
      Alleys
    Beach
      Bikes
      Sunset
` + "```\n" + `
## Before we go
- [x] Reserve two bicycles
- [ ] Pick up a roll of **film**`
	md := newGroup(nil).newWorkspace()
	md.group().outlineWidth.Set(188)
	tab(md, "field-notes.txt", "")
	doc := tab(md, "weekend.md", plan)
	md.setTextSize(15)
	preview := show(md, "light", 754, 640)
	caret := strings.Index(plan, "## Photo") - 1
	doc.code.Select(caret, caret)
	preview.Frame()
	waitForDiagram(t, preview)
	doc.code.SetScrollY(0)
	main := capture(preview)
	sticky := func(name, color, body string, height float32, pin bool) *ui.Bitmap {
		w := newGroup(nil).newWorkspace()
		w.sticky, w.color, w.pinned = true, color, pin
		n := tab(w, name, body)
		w.setFont("Patrick Hand")
		w.setTextSize(19)
		tt := show(w, "light", 272, height)
		caret := strings.IndexByte(body, '\n') + 1
		n.code.Select(caret, caret)
		tt.SetFocused(false)
		tt.Frame()
		n.code.SetScrollY(0)
		return capture(tt)
	}
	bag := sticky("packing.md", "yellow", "# Camera bag\n\n- [x] Light meter\n- [x] Spare batteries\n- [ ] Film rolls\n", 246, true)
	meet := sticky("meet.txt", "pink", "Meet An by the bridge\nat 5:45 tomorrow.\n\nBring two coffees!", 182, false)
	ideas := sticky("afterwards.txt", "blue", "After the trip\n\nPrint the river photo for\nGrandma’s birthday.", 172, false)
	desktop("features", 712, func(p *ui.Painter) {
		window(p, main, 36, 36)
		window(p, bag, 812, 36)
		window(p, meet, 812, 302)
		window(p, ideas, 812, 504)
	})

	paper := newGroup(nil).newWorkspace()
	tab(paper, "Nhật ký.txt", "")
	poem := tab(paper, "Truyện Kiều — Nguyễn Du.txt", `      Đầu lòng hai ả tố nga,
Thúy Kiều là chị, em là Thúy Vân.
      Mai cốt cách, tuyết tinh thần,
Mỗi người một vẻ, mười phân vẹn mười.

      Vân xem trang trọng khác vời,
Khuôn trăng đầy đặn, nét ngài nở nang.
      Hoa cười ngọc thốt đoan trang,
Mây thua nước tóc, tuyết nhường màu da.

      Kiều càng sắc sảo mặn mà,
So bề tài sắc lại là phần hơn.
      Làn thu thủy, nét xuân sơn,
Hoa ghen thua thắm, liễu hờn kém xanh.
      Một hai nghiêng nước nghiêng thành,
Sắc đành đòi một, tài đành họa hai.`)
	poem.setPaper(true, true)
	const illustration = "../../docs/truyen-kieu.png"
	stationery.Pattern, stationery.Sheet, stationery.Ink = "school4", "#fffdf5", "#65369b"
	stationery.Size, stationery.Spacing, stationery.Strength = 26, 160, 15
	poem.setBackground(background{Path: illustration, Scale: 100, Opacity: 85})
	paper.setPaperStyle(stationery)
	book := show(paper, "light", 1226, 821)
	waitBackground(t, book, paper)
	if err := paper.group().picture(illustration).err; err != nil {
		t.Fatal(err)
	}
	book.SetFocused(false)
	book.Frame()
	save("paper-mode", book)
	book.Close()

	// Quick Open only sees the example tabs, never the user's recent files.
	tools := newGroup(nil).newWorkspace()
	tab(tools, "album/film-scans.csv", "")
	tab(tools, "journal/film-notes.md", "")
	tab(tools, "journal/film-stock.txt", "")
	tab(tools, "roll-01.json", project)
	other := tools.group().newWorkspace()
	tab(other, "archive/film-log.md", "")
	tab(other, "album/film-portraits.csv", "")
	tab(other, "archive/film-receipts.txt", "")
	tools.setTextSize(16)
	palette := show(tools, "midnight", 718, 448)
	runPalette(t, palette, "word wrap")
	runPalette(t, palette, "select all")
	runPalette(t, palette, "full katakana → half katakana")
	palette.Key(ui.Cmd|ui.Shift, ui.KeyP)
	palette.Frame()
	palette.Advance(time.Second)
	palette.Frame()
	if !palette.HasText("Full Katakana → Half Katakana") || !palette.HasText("Recent · ") {
		t.Fatal("missing recent commands")
	}
	save("commands", palette)
	palette.Close()
	files := show(tools, "light", 718, 448)
	files.Key(ui.Cmd, ui.KeyP)
	files.Frame()
	files.Type("film")
	files.Advance(time.Second)
	files.Frame()
	if !files.HasText("film-log.md") || !files.HasText("film-scans.csv") {
		t.Fatal("missing Quick Open results")
	}
	save("quick-open", files)
	files.Close()

	search := newGroup(nil).newWorkspace()
	tab(search, "contact-sheet.csv", `frame,place,subject
IMG_001,Riverbank,Fishing boats
IMG_002,Riverbank,Yellow coat
IMG_003,Central Market,Mango seller
IMG_004,Old Town,Paper lanterns
IMG_005,Old Town,Blue bicycle
IMG_006,An Bang Beach,Last light`)
	search.setTextSize(17)
	find := show(search, "midnight", 960, 390)
	find.Key(ui.Ctrl, ui.KeyH)
	find.Frame()
	if err := find.Click(".*"); err != nil {
		t.Fatal(err)
	}
	find.Key(ui.Ctrl, ui.KeyF)
	find.Frame()
	find.Type(`IMG_(\d+)`)
	search.active().find.replace.Set(`hoian-$1`)
	find.Frame()
	find.Frame()
	if !find.HasText("1 of 6") {
		t.Fatal("missing regex matches")
	}
	save("search", find)
	find.Close()

	// A time after a tracker date counts down in days and hours.
	const trackers = "\n# Countdowns to the minute\n\n" +
		"Add a time after any tracker date, such as `2026-12-18 11:00`, and the badge counts down in days and hours.\n\n" +
		"<!-- tasks -->\n\n" +
		"| Task | Due | Repeat | Done |\n| --- | --- | --- | --- |\n" +
		"| Flight to Da Nang | 2026-12-18 11:00 | | |\n" +
		"| Team standup | 2026-12-16 09:30 | weekdays | |\n" +
		"| Submit report | 2026-12-15 12:00 | | |\n" +
		"| Pay rent | 2026-12-20 | monthly | |\n\n" +
		"<!-- accounts -->\n\n" +
		"| Site | Account | Last access | Expires after |\n| --- | --- | --- | --- |\n" +
		"| https://filen.io | name@example.com | 2026-09-19 11:00 | 90 |\n" +
		"| degoo.com | other@example.com | 2026-10-01 | 90 |\n\n" +
		"<!-- subscriptions -->\n\n" +
		"| Name | Price | Currency | Cycle | Next | Status |\n| --- | --- | --- | --- | --- | --- |\n" +
		"| Music | 9.99 | USD | monthly | 2026-12-18 11:00 | active |\n" +
		"| Storage | 120 | USD | yearly | 2027-01-03 | active |\n"
	timed := newGroup(nil).newWorkspace()
	tab(timed, "trackers.md", trackers)
	lookID.Set("light")
	notepad = timed.group()
	clock := ui.NewTesterWith(timed.view, 920, 860, ui.TesterOptions{Now: time.Date(2026, 12, 15, 14, 59, 0, 0, time.Local)})
	clock.SetScale(scale)
	clock.Frame()
	clock.Frame()
	if err := clock.Click("Hide outline"); err != nil {
		t.Fatal(err)
	}
	clock.SetFocused(false)
	clock.Frame()
	clock.Frame()
	if !clock.HasText("in 2d 20h") || !clock.HasText("2d 20h left") || !clock.HasText("In 2d 20h") {
		t.Fatal("missing timed countdowns")
	}
	save("timed-countdowns", clock)
	clock.Close()
}
