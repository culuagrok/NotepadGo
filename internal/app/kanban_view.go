package app

import (
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/kanban"
	"notepad/internal/task"
)

// kanbanAct is what a board asks of its table: "add" a card to status,
// "edit" or "delete" item, or "move" it to status before the card at row
// before, or to the end of the lane for 0.
type kanbanAct struct {
	action string
	item   kanban.Item
	status string
	before int
}

// kanbanDrag follows the card dragged on a note's boards. The editor's
// overlay covers its blocks, so the window's own drags (Element.Drag)
// never start on them: a card captures the pointer pressing it instead,
// and finds where it would go by the bounds of the lanes and cards.
type kanbanDrag struct {
	press   kanbanPress
	moving  bool
	noClick bool // the last release ended a drag, not a click
	held    bool // a refresh waits for the press to end
	refresh func()
	post    func(func())
	view    func() ui.Rect // what shows of the boards, in the window
	over    *ui.Signal[kanbanTarget]
}

// hold reports whether a card is pressed, and has the refresh asked for
// wait until it isn't: drawing the board anew would end the drag.
func (d *kanbanDrag) hold() bool {
	if d == nil || d.press.row == 0 {
		return false
	}
	d.held = true
	return true
}

// end forgets the card pressed and where it would go.
func (d *kanbanDrag) end() {
	d.press, d.moving = kanbanPress{}, false
	if d.over.Peek() != (kanbanTarget{}) {
		d.over.Set(kanbanTarget{})
	}
	if d.held {
		d.held = false
		d.post(d.refresh)
	}
}

// kanbanPress is the card pressed, and where in the window.
type kanbanPress struct {
	board any
	row   int
	from  ui.Point
}

// kanbanTarget is where the card at row of board would go while dragged:
// lane, before the card at before or at the lane's end for 0; lane is -1
// over no lane. Its zero value drags nothing.
type kanbanTarget struct {
	board  any
	row    int
	lane   int
	before int
}

// kanbanGeom holds the elements of a board as one build made them, for
// its handlers to find what the pointer is over.
type kanbanGeom struct {
	area  ui.Element
	rows  []kanbanRowEl
	lanes []ui.Element
	cards []kanbanCardEl
}

// kanbanRowEl is a row of lanes first to last, exclusive.
type kanbanRowEl struct {
	el          ui.Element
	first, last int
}

type kanbanCardEl struct {
	el ui.Element
	it kanban.Item
}

// target returns the lane at p, in the window, and the card the card
// dragged would go before there, 0 for the lane's end.
func (g *kanbanGeom) target(p ui.Point, dragged kanban.Item) (lane, before int, ok bool) {
	if !g.area.Bounds().Contains(p) {
		return 0, 0, false
	}
	for _, row := range g.rows {
		if r := row.el.Bounds(); p.Y < r.Y || p.Y >= r.Y+r.H {
			continue
		}
		for i := row.first; i < row.last && i < len(g.lanes); i++ {
			if r := g.lanes[i].Bounds(); p.X >= r.X && p.X < r.X+r.W {
				return i, g.before(i, p, dragged), true
			}
		}
	}
	return 0, 0, false
}

// target is geom's, but for what is scrolled out of view: the board goes
// on there, under the tabs and the status bar.
func (d *kanbanDrag) target(geom *kanbanGeom, p ui.Point, dragged kanban.Item) (lane, before int, ok bool) {
	if !d.view().Contains(p) {
		return 0, 0, false
	}
	return geom.target(p, dragged)
}

// before returns the first card of lane, but the one dragged, whose
// middle is below p, 0 for none.
func (g *kanbanGeom) before(lane int, p ui.Point, dragged kanban.Item) int {
	for _, c := range g.cards {
		if c.it.Lane != lane || c.it.Row == dragged.Row {
			continue
		}
		if cr := c.el.Bounds(); p.Y < cr.Y+cr.H/2 {
			return c.it.Row
		}
	}
	return 0
}

// kanbanBoardID tells boards apart: the note and the line of the marker.
type kanbanBoardID struct {
	n    *note
	line int
}

// kanbanTracker carries a board's state and callbacks.
type kanbanTracker struct {
	now      time.Time
	lead     int             // days ahead reminders come, 0 for off
	board    any             // identifies the board for drags
	drag     *kanbanDrag     // nil drags nothing
	onAction func(kanbanAct) // nil leaves the board read-only
	hover    *subscriptionHover
}

const (
	kanbanLaneMin  = 150 // narrowest lane before lanes wrap onto another row
	kanbanGap      = 8
	kanbanHeadH    = 22
	kanbanCardH    = 32
	kanbanDatedH   = 48
	kanbanCardGap  = 6
	kanbanLanePad  = 6
	kanbanBoardPad = 8
)

// kanbanLanes returns how wide each of n lanes is and how many go in a
// row within width, sized for text size k×13: lanes that would be
// narrower than kanbanLaneMin wrap onto more rows.
func kanbanLanes(n int, width, k float32) (lane float32, perRow int) {
	if n <= 0 {
		return 0, 1
	}
	if width <= 0 {
		return 180 * k, n
	}
	avail := width - 2 - 2*kanbanBoardPad
	perRow = n
	for perRow > 1 && (avail-float32(perRow-1)*kanbanGap)/float32(perRow) < kanbanLaneMin*k {
		perRow--
	}
	return max((avail-float32(perRow-1)*kanbanGap)/float32(perRow), 0), perRow
}

// kanbanScale is k for text size: text stops shrinking below 12, and what
// holds it with it.
func kanbanScale(size float32) float32 { return max(size, 12) / 13 }

func kanbanCardHeight(it kanban.Item, k float32) float32 {
	if it.Dated() {
		return kanbanDatedH * k
	}
	return kanbanCardH * k
}

func kanbanHeight(rep kanban.Report, size, width float32) float32 {
	if size <= 0 {
		size = 13
	}
	k := kanbanScale(size)
	h := 48 * k
	if len(rep.Errors) > 0 {
		h += (18 + float32(len(rep.Errors))*18) * k
	}
	_, perRow := kanbanLanes(len(rep.Lanes), width, k)
	rowH := float32(0)
	for i, lane := range rep.Lanes {
		lh := 2 + 2*kanbanLanePad + kanbanHeadH*k
		if len(lane.Items) == 0 {
			lh += kanbanCardGap + kanbanCardH*k
		}
		for _, it := range lane.Items {
			lh += kanbanCardGap + kanbanCardHeight(it, k)
		}
		rowH = max(rowH, lh)
		if (i+1)%perRow == 0 || i == len(rep.Lanes)-1 {
			h += rowH
			if i < len(rep.Lanes)-1 {
				h += kanbanGap
			}
			rowH = 0
		}
	}
	return h + 3 + 2*kanbanBoardPad
}

// kanbanSummary is the line under the title, e.g. "1 overdue", or "2 of 5
// done" with nothing overdue or due today.
func kanbanSummary(rep kanban.Report, now time.Time) (string, s.Color) {
	overdue, today, done := 0, 0, 0
	for _, it := range rep.Items {
		if rep.Done(it.Lane) {
			done++
			continue
		}
		if !it.Dated() {
			continue
		}
		switch _, level := task.Left(it.Task(), now); level {
		case task.Overdue:
			overdue++
		case task.Today:
			today++
		}
	}
	total := len(rep.Items)
	progress := ""
	if rep.DoneLane >= 0 {
		progress = fmt.Sprintf("%d of %d done", done, total)
	}
	switch {
	case total == 0:
		return "", s.Palette.TextMuted
	case overdue > 0 && today > 0:
		return fmt.Sprintf("%d overdue · %d due today", overdue, today), s.Palette.Danger
	case overdue > 0:
		return fmt.Sprintf("%d overdue", overdue), s.Palette.Danger
	case today > 0:
		return fmt.Sprintf("%d due today", today), s.Palette.Warning
	case done == total && progress != "":
		return "All done", s.Palette.Success
	case progress != "":
		return progress, s.Palette.TextMuted
	}
	if total == 1 {
		return "1 card", s.Palette.TextMuted
	}
	return fmt.Sprintf("%d cards", total), s.Palette.TextMuted
}

// kanbanView shows a kanban table as a board. Background clicks bubble to
// the wrapping box to edit the Markdown; cards, buttons and menus take
// their own.
func kanbanView(rep kanban.Report, size, width float32, tr kanbanTracker) {
	if size <= 0 {
		size = 13
	}
	k := kanbanScale(size)
	rowSize := max(size-0.5, 11.5)
	smallSize := max(size-1.5, 10.5)
	laneW, perRow := kanbanLanes(len(rep.Lanes), width, k)
	geom := &kanbanGeom{}

	ui.Column().Style(s.Width(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Radius(8), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("Kanban").Style(s.FontSize(max(size, 12)), s.FontWeight(s.Semibold), s.NoShrink(true))
					ui.Text(strconv.Itoa(len(rep.Items))).Style(s.FontSize(smallSize), s.TextColor(s.Palette.TextMuted))
				})
				if text, color := kanbanSummary(rep, tr.now); text != "" {
					ui.Text(text).Style(s.FontSize(smallSize), s.TextColor(color), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
				}
			})
			if tr.onAction != nil && len(rep.Lanes) > 0 {
				first := rep.Lanes[0].Name
				reminderBell("Kanban reminders", func() int { return tr.lead }, "Cards remind at their due time, or 09:00", func(action string) {
					tr.onAction(kanbanAct{action: action})
				})
				ui.ButtonBase().KeepFocus().Label("Add card").Tooltip("Add card to "+first).
					Style(s.Padding(3, 8), s.Radius(5), s.Align(s.Center), s.Background(s.Palette.Background),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorPointer), s.NoShrink(true),
						s.Hover(s.Background(s.Palette.SurfaceHover))).
					OnClick(func() { tr.onAction(kanbanAct{action: "add", status: first}) }).
					Children(func() {
						ui.Text("+ Add").Style(s.FontSize(smallSize), s.FontWeight(s.Medium), s.SingleLine(true))
					})
			}
		})
		if len(rep.Errors) > 0 {
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, 10, 8, 10)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(3), s.Radius(6),
					s.Background(s.Palette.Danger.Alpha(0.10)), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.35))).Children(func() {
					for _, msg := range rep.Errors {
						ui.Text(msg).Style(s.Width(s.Fill), s.FontSize(smallSize), s.TextColor(s.Palette.Danger))
					}
				})
			})
		}
		geom.area = ui.Column().Style(s.Width(s.Fill), s.Padding(kanbanBoardPad), s.Gap(kanbanGap),
			s.Background(s.Palette.Background), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border))
		geom.area.Children(func() {
			for first := 0; first < len(rep.Lanes); first += perRow {
				last := min(first+perRow, len(rep.Lanes))
				row := ui.Row().Style(s.Width(s.Fill), s.Gap(kanbanGap), s.Align(s.Start))
				geom.rows = append(geom.rows, kanbanRowEl{row, first, last})
				row.Children(func() {
					for i := first; i < last; i++ {
						kanbanLane(rep, i, laneW, k, rowSize, smallSize, tr, geom)
					}
				})
			}
		})
	})
}

// dragging returns a style condition: a card of tr's board is dragged,
// and fn reports true of where it would go.
func (tr kanbanTracker) dragging(fn func(t kanbanTarget) bool) func() bool {
	return func() bool {
		t := tr.drag.over.Get()
		return t.row != 0 && t.board == tr.board && fn(t)
	}
}

func kanbanLane(rep kanban.Report, i int, width, k, rowSize, smallSize float32, tr kanbanTracker, geom *kanbanGeom) {
	lane := rep.Lanes[i]
	col := ui.Column().Label(lane.Name+" lane").Style(s.Width(width), s.NoShrink(true), s.Padding(kanbanLanePad), s.Gap(kanbanCardGap),
		s.Radius(6), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.6)))
	if tr.drag != nil {
		// The lane a card would drop into.
		col.Style(s.When(tr.dragging(func(t kanbanTarget) bool { return t.lane == i }),
			s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.08))))
	}
	geom.lanes = append(geom.lanes, col)
	col.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(kanbanHeadH*k), s.Align(s.Center), s.Gap(6), s.PaddingLeft(2)).Children(func() {
			color := s.Palette.Text
			if rep.Done(i) {
				color = s.Palette.Success
			}
			ui.Text(lane.Name).Tooltip(lane.Name).Style(s.FontSize(smallSize), s.FontWeight(s.Semibold), s.TextColor(color),
				s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
			ui.Text(strconv.Itoa(len(lane.Items))).Style(s.FontSize(smallSize), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			ui.Box().Style(s.Grow(1))
			if tr.onAction != nil {
				label := "Add card to " + lane.Name
				ui.ButtonBase().KeepFocus().Label(label).Tooltip(label).
					Style(s.Width(22), s.Height(20), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
						s.Cursor(s.CursorPointer), s.NoShrink(true), s.Hover(s.Background(s.Palette.SurfaceHover))).
					OnClick(func() { tr.onAction(kanbanAct{action: "add", status: lane.Name}) }).
					Children(func() {
						ui.Text("+").Style(s.FontSize(rowSize+1), s.TextColor(s.Palette.TextMuted))
					})
			}
		})
		if len(lane.Items) == 0 {
			ui.Box().Style(s.Width(s.Fill), s.Height(kanbanCardH*k), s.Align(s.Center), s.Justify(s.Center), s.Radius(5),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.6))).Children(func() {
				ui.Text("No cards").Style(s.FontSize(smallSize), s.TextColor(s.Palette.TextMuted))
			})
		}
		for j, it := range lane.Items {
			kanbanCard(rep, i, j, it, k, rowSize, smallSize, tr, geom)
		}
	})
}

func kanbanCard(rep kanban.Report, lane, idx int, it kanban.Item, k, rowSize, smallSize float32, tr kanbanTracker, geom *kanbanGeom) {
	var menu func(*ui.Menu)
	if tr.onAction != nil {
		menu = func(m *ui.Menu) { buildKanbanMenu(m, rep, lane, idx, it, tr.onAction) }
	}
	done := rep.Done(lane)
	card := ui.Row().Label(it.Name).Style(s.Width(s.Fill), s.Height(kanbanCardHeight(it, k)), s.Padding(5, 4, 5, 8), s.Gap(4),
		s.Align(s.Center), s.Radius(5), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.BorderColor(s.Palette.Accent.Alpha(0.6))))
	geom.cards = append(geom.cards, kanbanCardEl{card, it})
	if menu != nil {
		card.Style(s.Cursor(s.CursorPointer)).
			OnClick(func() {
				if tr.drag != nil && tr.drag.noClick {
					tr.drag.noClick = false
					return
				}
				tr.onAction(kanbanAct{action: "edit", item: it})
			}).
			ContextMenu(menu)
		tr.hover.bind(card, menu)
		if tr.drag != nil {
			card.Style(
				// The card dragged, and the one it would go before.
				s.When(tr.dragging(func(t kanbanTarget) bool { return t.row == it.Row }), s.Opacity(0.45), s.Cursor(s.CursorGrabbing)),
				s.When(tr.dragging(func(t kanbanTarget) bool { return t.before == it.Row }),
					s.BorderWidth(3, 1, 1, 1), s.BorderColor(s.Palette.Accent)),
			).OnPointer(func(ev ui.PointerEvent) { kanbanPointer(ev, rep, it, tr, geom) })
			// A card that goes while pressed, as when the text changes,
			// hears no release.
			ui.OnCleanup(func() {
				if tr.drag.press.board == tr.board && tr.drag.press.row == it.Row {
					tr.drag.end()
				}
			})
		}
	}
	card.Children(func() {
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			name := s.Of(s.FontSize(rowSize), s.FontWeight(s.Medium), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			if done {
				name = s.Of(name, s.TextColor(s.Palette.TextMuted))
			}
			ui.Text(it.Name).Tooltip(it.Name).Style(name)
			if !it.Dated() {
				return
			}
			t := it.Task()
			when := task.When(t, tr.now)
			text, color := when, s.Palette.TextMuted
			if !done {
				var level task.Level
				text, level = task.Left(t, tr.now)
				color = taskColor(level)
			}
			ui.Text(text).Tooltip("Due "+when).Style(s.FontSize(smallSize), s.FontFeatures("tnum"), s.TextColor(color),
				s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
		})
		if menu != nil {
			subscriptionRowActionButton(it.Name, menu)
		}
	})
}

// kanbanPointer drags the card it with the pointer pressing it: past a few
// DIPs it shows where it would go, and the release moves it there.
func kanbanPointer(ev ui.PointerEvent, rep kanban.Report, it kanban.Item, tr kanbanTracker, geom *kanbanGeom) {
	d := tr.drag
	mine := d.press.board == tr.board && d.press.row == it.Row
	switch ev.Kind {
	case ui.PointerPress:
		d.press, d.moving, d.noClick = kanbanPress{}, false, false
		if ev.Button == 0 {
			d.press = kanbanPress{board: tr.board, row: it.Row, from: ev.Window}
		}
	case ui.PointerMove:
		if !mine {
			return
		}
		if !d.moving {
			if dx, dy := ev.Window.X-d.press.from.X, ev.Window.Y-d.press.from.Y; dx*dx+dy*dy < 16 {
				return
			}
			d.moving = true
		}
		t := kanbanTarget{board: tr.board, row: it.Row, lane: -1}
		if lane, before, ok := d.target(geom, ev.Window, it); ok {
			t.lane, t.before = lane, before
		}
		if d.over.Peek() != t {
			d.over.Set(t)
		}
	case ui.PointerRelease, ui.PointerCancel:
		moved := mine && d.moving
		d.end()
		if !moved {
			return
		}
		// The click of this release, if any, comes before what is posted.
		d.noClick = true
		d.post(func() { d.noClick = false })
		if ev.Kind == ui.PointerCancel {
			return
		}
		if lane, before, ok := d.target(geom, ev.Window, it); ok {
			status := rep.Lanes[lane].Name
			if lane == it.Lane {
				if before == kanbanNext(rep, it) {
					return // back where it was
				}
				status = it.Status
			}
			tr.onAction(kanbanAct{action: "move", item: it, status: status, before: before})
		}
	}
}

// kanbanNext returns the row of the card after it in its lane, 0 for none.
func kanbanNext(rep kanban.Report, it kanban.Item) int {
	for _, c := range rep.Lanes[it.Lane].Items {
		if c.Row > it.Row {
			return c.Row
		}
	}
	return 0
}

func buildKanbanMenu(m *ui.Menu, rep kanban.Report, lane, idx int, it kanban.Item, onAction func(kanbanAct)) {
	for j, other := range rep.Lanes {
		if j != lane {
			m.Item("Move to " + other.Name).OnClick(func() { onAction(kanbanAct{action: "move", item: it, status: other.Name}) })
		}
	}
	items := rep.Lanes[lane].Items
	if idx > 0 || idx < len(items)-1 {
		m.Separator()
	}
	if idx > 0 {
		before := items[idx-1].Row
		m.Item("Move up").OnClick(func() { onAction(kanbanAct{action: "move", item: it, status: it.Status, before: before}) })
	}
	if idx < len(items)-1 {
		before := 0 // past the last card of the lane is the end of the table
		if idx+2 < len(items) {
			before = items[idx+2].Row
		}
		m.Item("Move down").OnClick(func() { onAction(kanbanAct{action: "move", item: it, status: it.Status, before: before}) })
	}
	m.Separator()
	m.Item("Edit").OnClick(func() { onAction(kanbanAct{action: "edit", item: it}) })
	m.Item("Delete").OnClick(func() { onAction(kanbanAct{action: "delete", item: it}) })
}
