package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"notepad/internal/kanban"
	"notepad/internal/textfile"
)

const kanbanSrc = "top\n\n<!-- kanban: To do, Doing, Done -->\n\n" +
	"| Card | Status | Due |\n" +
	"| --- | --- | --- |\n" +
	"| Plan sprint | To do | 2026-12-14 |\n" +
	"| Book flights | To do | |\n" +
	"| Write report | Doing | 2026-12-15 17:00 |\n" +
	"| Ship 1.0 | Done | |\n\nend"

var kanbanNow = time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local)

// dragTo presses at from, moves past where a drag starts, to to, and lets
// go there.
func dragTo(tt *ui.Tester, from, to ui.Point) {
	tt.Press(from, 0)
	tt.MoveTo(ui.Point{X: from.X + 8, Y: from.Y + 8})
	tt.MoveTo(to)
	tt.Release(to)
	tt.Frame()
	tt.Frame()
}

func center(t *testing.T, tt *ui.Tester, label string) ui.Point {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no %q in %q", label, tt.Texts())
	}
	return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

func TestKanbanBoard(t *testing.T) {
	n, tt := newSubTestEditor(t, kanbanSrc, 900, 520, kanbanNow)
	n.code.Select(len(kanbanSrc), len(kanbanSrc))
	n.code.Refresh()
	tt.Frame()
	tt.Frame()
	if blocks := n.code.Blocks(); len(blocks) != 1 || blocks[0].Label != "Kanban" {
		t.Fatalf("blocks: %+v", blocks)
	}
	joined := strings.Join(tt.Texts(), " | ")
	for _, want := range []string{"Kanban", "Kanban reminders", "1 overdue · 1 due today", "To do", "Doing", "Done",
		"Plan sprint", "Overdue 1 day", "Book flights", "Write report", "in 7h 59m", "Ship 1.0"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %q", want, joined)
		}
	}
	snapshot(t, tt, "NOTEPAD_KANBAN_SNAPSHOT")

	// The menu moves a card to another lane, to the end of the table.
	if err := tt.Click("Actions for Plan sprint"); err != nil {
		t.Fatal(err)
	}
	if got, want := tt.Menu(), []string{"Move to Doing", "Move to Done", "-", "Move down", "-", "Edit", "Delete"}; !slices.Equal(got, want) {
		t.Fatalf("menu %q", got)
	}
	if err := tt.ChooseMenuItem("Move to Done"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if text := n.code.Buffer.String(); !strings.Contains(text, "| Ship 1.0 | Done | |\n| Plan sprint | Done | 2026-12-14 |\n\nend") {
		t.Fatalf("not moved: %s", text)
	}
	if !tt.HasText("1 due today") || tt.HasText("Overdue 1 day") {
		t.Fatalf("done cards are not overdue: %q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	tt.Frame()
	if n.code.Buffer.String() != kanbanSrc {
		t.Fatalf("undo: %s", n.code.Buffer.String())
	}

	// Dragging a card onto a lane puts it at the end of that lane.
	r, _ := tt.Find("Doing lane")
	dragTo(tt, center(t, tt, "Book flights"), ui.Point{X: r.X + r.W/2, Y: r.Y + r.H - 3})
	if text := n.code.Buffer.String(); !strings.Contains(text, "| Ship 1.0 | Done | |\n| Book flights | Doing | |\n\nend") {
		t.Fatalf("drag to lane: %s", text)
	}
	// Dragging onto a card puts it before that card.
	// Dropping on a card's upper half puts it before that card.
	w, _ := tt.Find("Write report")
	dragTo(tt, center(t, tt, "Ship 1.0"), ui.Point{X: w.X + w.W/2, Y: w.Y + 4})
	if text := n.code.Buffer.String(); !strings.Contains(text, "| Plan sprint | To do | 2026-12-14 |\n| Ship 1.0 | Doing | |\n| Write report | Doing | 2026-12-15 17:00 |\n| Book flights | Doing | |\n\nend") {
		t.Fatalf("drag to card: %s", text)
	}
	if !tt.HasText("No cards") {
		t.Fatalf("empty Done lane: %q", tt.Texts())
	}
	snapshot(t, tt, "NOTEPAD_KANBAN_MOVED_SNAPSHOT")
}

// kanbanEditor shows src with the caret at its end, off the board.
func kanbanEditor(t *testing.T, src string, w, h float32) (*note, *ui.Tester) {
	t.Helper()
	n, tt := newSubTestEditor(t, src, w, h, kanbanNow)
	n.code.Select(len(src), len(src))
	n.code.Refresh()
	tt.Frame()
	tt.Frame()
	return n, tt
}

func TestKanbanDropInPlace(t *testing.T) {
	// Book flights is last in its lane, but not in the table.
	for _, name := range []string{"Plan sprint", "Book flights"} {
		n, tt := kanbanEditor(t, kanbanSrc, 900, 520)
		p := center(t, tt, name)
		dragTo(tt, p, ui.Point{X: p.X + 12, Y: p.Y + 6})
		if text := n.code.Buffer.String(); text != kanbanSrc {
			t.Errorf("%s dropped where it was changed the table: %s", name, text)
		}
	}
}

func TestKanbanDragOverRefresh(t *testing.T) {
	n, tt := kanbanEditor(t, kanbanSrc, 900, 520)
	from := center(t, tt, "Book flights")
	r, _ := tt.Find("Doing lane")
	to := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H - 3}
	tt.Press(from, 0)
	tt.MoveTo(to)
	// The minute passes, which draws the board anew, but not mid-drag.
	tt.Advance(61 * time.Second)
	tt.Frame()
	tt.Release(to)
	tt.Frame()
	tt.Frame()
	if text := n.code.Buffer.String(); !strings.Contains(text, "| Ship 1.0 | Done | |\n| Book flights | Doing | |\n\nend") {
		t.Fatalf("the refresh lost the drag: %s", text)
	}
	if !tt.HasText("in 7h 58m") {
		t.Fatalf("the refresh held back never came: %q", tt.Texts())
	}
	tt.Advance(2 * time.Minute)
	tt.Frame()
	if !tt.HasText("in 7h 57m") {
		t.Fatalf("refreshes stopped: %q", tt.Texts())
	}

	// Text changed under a drag, as from disk, ends it.
	tt.Press(center(t, tt, "Plan sprint"), 0)
	tt.MoveTo(to)
	n.code.Buffer.Set(strings.Replace(n.code.Buffer.String(), "| Ship 1.0 |", "| Ship 2.0 |", 1))
	n.code.Refresh()
	tt.Frame()
	tt.Frame()
	tt.Release(to)
	tt.Frame()
	if d := n.kanbanDrag; d.moving || d.press.row != 0 || d.over.Peek() != (kanbanTarget{}) {
		t.Fatalf("drag left behind: %+v %+v", d.press, d.over.Peek())
	}
}

func TestKanbanDropOutOfView(t *testing.T) {
	src := "<!-- kanban -->\n\n| Card | Status |\n| --- | --- |\n" + strings.Repeat("| T | To do |\n| D | Doing |\n", 15) +
		"| Moved | To do |\n" + strings.Repeat("| T | To do |\n| D | Doing |\n", 15) + "\nend"
	n := testNote(t, filepath.Join(t.TempDir(), "board.md"), src)
	w := newGroup(nil).newWorkspace()
	w.add(n, false)
	tt := ui.NewTester(w.view, 900, 520)
	defer tt.Close()
	tt.Frame()
	n.code.Select(len(src), len(src))
	n.code.Refresh()
	tt.Frame()
	tt.Frame()
	n.code.SetScrollY(300)
	n.code.Refresh()
	tt.Frame()
	tt.Frame()
	lane, ok := tt.Find("Doing lane")
	if !ok || lane.Y > 0 {
		t.Fatalf("the board is not scrolled under the tabs: %+v", lane)
	}
	// The lane goes on under the tabs, but takes no card there.
	dragTo(tt, center(t, tt, "Moved"), ui.Point{X: lane.X + 30, Y: 12})
	if n.code.Buffer.String() != src {
		t.Fatal("dropping on the tabs moved the card")
	}
	if n.kanbanDrag.noClick {
		t.Fatal("the next click is ignored")
	}
	dragTo(tt, center(t, tt, "Moved"), ui.Point{X: lane.X + 30, Y: 260})
	if !strings.Contains(n.code.Buffer.String(), "| Moved | Doing |") {
		t.Fatal("dropping in view did not move the card")
	}
}

func TestKanbanSmallText(t *testing.T) {
	rep := kanban.Parse("| Card | Status | Due |\n| --- | --- | --- |\n| A | To do | 2026-12-14 |\n", nil, kanbanNow)
	small := ui.NewTester(func() { kanbanView(rep, 6, 600, kanbanTracker{now: kanbanNow}) }, 600, 400)
	defer small.Close()
	small.Frame()
	card, _ := small.Find("A")
	due, ok := small.Find("Overdue 1 day")
	if !ok || due.Y+due.H > card.Y+card.H {
		t.Fatalf("due date %+v spills out of its card %+v", due, card)
	}
}

func TestKanbanSummaryWithoutDoneLane(t *testing.T) {
	_, tt := kanbanEditor(t, "<!-- kanban: Ideas -->\n\n| Card | Status |\n| --- | --- |\n| A | Ideas |\n| B | Later |\n\nend", 900, 520)
	if !tt.HasText("2 cards") || tt.HasText("0 of 2 done") {
		t.Fatalf("summary: %q", tt.Texts())
	}
}

func TestKanbanAddAndEdit(t *testing.T) {
	n, tt := newSubTestEditor(t, kanbanSrc, 900, 520, kanbanNow)
	n.code.Select(len(kanbanSrc), len(kanbanSrc))
	n.code.Refresh()
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Add card to Doing"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Add Card") {
		t.Fatalf("no dialog: %q", tt.Texts())
	}
	tt.Type("Fix login")
	if err := tt.Focus("Due time"); err != nil {
		t.Fatal(err)
	}
	tt.Type("10:00")
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Enter a date for the time.") {
		t.Fatalf("time without date accepted: %q", tt.Texts())
	}
	if err := tt.Focus("Due date"); err != nil {
		t.Fatal(err)
	}
	tt.Type("2026-12-18")
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if text := n.code.Buffer.String(); !strings.Contains(text, "| Ship 1.0 | Done | |\n| Fix login | Doing | 2026-12-18 10:00 |\n\nend") {
		t.Fatalf("add: %q", text)
	}
	if !tt.HasText("in 3d 0h") {
		t.Fatalf("new card missing: %q", tt.Texts())
	}

	// A click on a card edits it.
	if err := tt.Click("Book flights"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Edit Card") {
		t.Fatalf("no edit dialog: %q", tt.Texts())
	}
	if err := tt.Focus("Card text"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Book flights to Da Nang")
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if text := n.code.Buffer.String(); !strings.Contains(text, "| Book flights to Da Nang | To do | |\n") {
		t.Fatalf("edit: %q", text)
	}
}

func TestKanbanNarrowScrolls(t *testing.T) {
	n, tt := newSubTestEditor(t, kanbanSrc, 340, 520, kanbanNow)
	n.code.Select(len(kanbanSrc), len(kanbanSrc))
	n.code.Refresh()
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Write report") || !tt.HasText("Plan sprint") || !tt.HasText("Ship 1.0") {
		t.Fatalf("board missing: %q", tt.Texts())
	}
	snapshot(t, tt, "NOTEPAD_KANBAN_NARROW_SNAPSHOT")
	// Done wraps under To do; dragging finds it there.
	r, _ := tt.Find("Done lane")
	dragTo(tt, center(t, tt, "Book flights"), ui.Point{X: r.X + r.W/2, Y: r.Y + 4})
	if text := n.code.Buffer.String(); !strings.Contains(text, "| Book flights | Done | |\n| Ship 1.0 | Done | |\n") {
		t.Fatalf("drag to wrapped lane: %s", text)
	}
}

func TestInsertKanbanBoard(t *testing.T) {
	n := newNote("", untitledFile(), textfile.Stamp{})
	w := newGroup(nil).newWorkspace()
	w.add(n, false)
	tt := ui.NewTester(w.view, 900, 520)
	defer tt.Close()
	tt.Frame()
	runPalette(t, tt, "insert kanban board")
	tt.Frame()
	tt.Frame()
	if !n.liveOn() || !strings.Contains(n.code.Buffer.String(), "<!-- kanban: To do, Doing, Done -->") || !tt.HasText("Write report") {
		t.Fatalf("insert failed: %q %q", n.code.Buffer.String(), tt.Texts())
	}
}

func TestKanbanReminders(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(newSession(filepath.Join(dir, "Session")))
	w := g.newWorkspace()
	src := "<!-- kanban -->\n\n" +
		"| Card | Status | Due |\n| --- | --- | --- |\n" +
		"| Plan sprint | To do | 2026-12-14 |\n" +
		"| Write report | Doing | 2026-12-15 17:00 |\n" +
		"| Ship 1.0 | Done | 2026-12-15 10:00 |\n" +
		"| Book flights | Review | 2026-12-16 |\n"
	n := testNote(t, filepath.Join(dir, "board.md"), src)
	w.add(n, false)
	var sent []mygo.NotificationOptions
	r := reminderRunner{main: func(fn func()) { fn() }, send: func(_ context.Context, o mygo.NotificationOptions) error { sent = append(sent, o); return nil }}
	check := func(now time.Time) {
		t.Helper()
		if err := r.check(t.Context(), g, 1, now); err != nil {
			t.Fatal(err)
		}
	}
	check(time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local))
	check(time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local))
	// Plan sprint is overdue; Ship 1.0 is done, though Review, a lane of
	// its own, comes after Done.
	if len(sent) != 1 || sent[0].Title != "Card overdue" || sent[0].Body != "Plan sprint · Overdue 1 day (2026-12-14)" {
		t.Fatalf("first check: %#v", sent)
	}
	// Moving a card between open lanes keeps its reminder.
	n.code.Buffer.Set(strings.Replace(n.code.Buffer.String(), "| Write report | Doing |", "| Write report | To do |", 1))
	n.syncText()
	check(time.Date(2026, 12, 15, 16, 0, 0, 0, time.Local))
	if len(sent) != 1 {
		t.Fatalf("before its time: %#v", sent[1:])
	}
	check(time.Date(2026, 12, 15, 17, 0, 0, 0, time.Local))
	if len(sent) != 2 || sent[1].Title != "Card due" || sent[1].Body != "Write report · Due now (2026-12-15 17:00)" {
		t.Fatalf("due time: %#v", sent[1:])
	}
	check(time.Date(2026, 12, 16, 9, 0, 0, 0, time.Local))
	if len(sent) != 3 || sent[2].Title != "Card due" || sent[2].Body != "Book flights · Today (2026-12-16)" {
		t.Fatalf("a date at 09:00: %#v", sent[2:])
	}
}
