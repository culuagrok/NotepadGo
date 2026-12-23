package app

import (
	"errors"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown/parser"

	"notepad/internal/kanban"
	"notepad/internal/subscription"
)

// kanbanBoardSample is what Insert Kanban Board adds.
func kanbanBoardSample(now time.Time) string {
	day := func(n int) string { return now.AddDate(0, 0, n).Format(time.DateOnly) }
	return "<!-- kanban: " + strings.Join(kanban.DefaultLanes, ", ") + " -->\n\n" +
		"| Card | Status | Due |\n" +
		"| --- | --- | --- |\n" +
		"| Plan the week | To do | " + day(1) + " |\n" +
		"| Book flights | To do | |\n" +
		"| Write report | Doing | " + day(3) + " 17:00 |\n" +
		"| Renew passport | Done | |"
}

// mountKanbanDialog makes the card dialog and the drags of n's boards,
// which end in view, the editor's bounds.
func (n *note) mountKanbanDialog(view func() ui.Rect) {
	n.kanbanDialog = new(kanbanDialog)
	n.kanbanDialog.mount()
	n.kanbanDrag = &kanbanDrag{view: view, post: ui.Current().Post, refresh: n.touchLive, over: ui.NewSignal(kanbanTarget{})}
	ui.OnCleanup(func() { n.kanbanDialog, n.kanbanDrag = nil, nil })
}

// kanbanTable returns the table that follows a kanban marker block, and
// the lanes the marker names.
func kanbanTable(d *parser.Document, bl *parser.Block) (*parser.Block, []string) {
	if bl.Parent != 0 || bl.Next >= d.Len() {
		return nil, nil
	}
	src := d.Source()
	lanes, ok := kanban.ParseMarker(src[bl.Start:bl.End])
	if !ok {
		return nil, nil
	}
	next := d.Block(bl.Next)
	if next.Kind != parser.Table || next.Parent != 0 || strings.TrimSpace(src[bl.End:next.Start]) != "" {
		return nil, nil
	}
	return next, lanes
}

// kanbanTableOnly is kanbanTable without the lanes, for trackerTableBounds.
func kanbanTableOnly(d *parser.Document, bl *parser.Block) *parser.Block {
	t, _ := kanbanTable(d, bl)
	return t
}

func (n *note) kanbanAction(start, end int, version uint64, lanes []string, a kanbanAct) {
	c := ui.Current()
	if strings.HasPrefix(a.action, "remind-") {
		n.reminderAction(0, a.action, subscription.Item{})
		return
	}
	dialog := n.kanbanDialog
	stale := func() bool {
		return dialog == nil || n.kanbanDialog != dialog || !n.liveOn() || n.code.Buffer.Version() != version
	}
	if stale() {
		c.Toast("The note changed. Reopen the board.")
		return
	}
	write := func(change func(table string) (string, error)) error {
		if stale() {
			return errors.New("The note changed. Reopen the board.")
		}
		table := n.code.Buffer.Slice(start, end)
		out, err := change(table)
		if err != nil {
			return err
		}
		if out != table {
			n.apply([]editor.Edit{{Start: start, End: end, Text: out}}, nil)
		}
		return nil
	}
	save := func(next *kanban.Item) error {
		return write(func(table string) (string, error) { return kanban.Rewrite(table, a.item, next) })
	}
	now := c.Now().Local()
	switch a.action {
	case "add":
		dialog.show(kanban.Item{Status: a.status}, lanes, now, func(draft kanban.Item) error { return save(&draft) })
	case "edit":
		dialog.show(a.item, lanes, now, func(draft kanban.Item) error { return save(&draft) })
	case "move":
		if err := write(func(table string) (string, error) { return kanban.Move(table, a.item, a.status, a.before) }); err != nil {
			c.Toast(err.Error())
		}
	case "delete":
		if err := save(nil); err != nil {
			c.Toast(err.Error())
		}
	}
}
