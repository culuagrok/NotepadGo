package app

import (
	"errors"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown/parser"

	"notepad/internal/subscription"
	"notepad/internal/task"
)

// taskTrackerSample is what Insert Task Tracker adds.
func taskTrackerSample(now time.Time) string {
	day := func(n int) string { return now.AddDate(0, 0, n).Format(time.DateOnly) }
	return task.Marker + "\n\n" +
		"| Task | Due | Repeat | Done |\n" +
		"| --- | --- | --- | --- |\n" +
		"| Pay rent | " + day(5) + " | monthly | |\n" +
		"| Team meeting | " + day(1) + " 09:30 | weekly | |\n" +
		"| Buy groceries | | | |"
}

func (n *note) mountTaskDialog() {
	n.taskDialog = new(taskDialog)
	n.taskDialog.mount()
	ui.OnCleanup(func() { n.taskDialog = nil })
}

// taskTable returns the table that follows a task marker block.
func taskTable(d *parser.Document, bl *parser.Block) *parser.Block {
	if bl.Parent != 0 || bl.Next >= d.Len() {
		return nil
	}
	src := d.Source()
	if !task.ParseMarker(src[bl.Start:bl.End]) {
		return nil
	}
	next := d.Block(bl.Next)
	if next.Kind != parser.Table || next.Parent != 0 || strings.TrimSpace(src[bl.End:next.Start]) != "" {
		return nil
	}
	return next
}

func (n *note) taskAction(start, end int, version uint64, action string, it task.Item) {
	c := ui.Current()
	if strings.HasPrefix(action, "remind-") {
		n.reminderAction(0, action, subscription.Item{})
		return
	}
	dialog := n.taskDialog
	stale := func() bool {
		return dialog == nil || n.taskDialog != dialog || !n.liveOn() || n.code.Buffer.Version() != version
	}
	if stale() {
		c.Toast("The note changed. Reopen the tracker.")
		return
	}
	save := func(next *task.Item) error {
		if stale() {
			return errors.New("The note changed. Reopen the tracker.")
		}
		table := n.code.Buffer.String()[start:end]
		out, err := task.Rewrite(table, it, next)
		if err != nil {
			return err
		}
		if out != table {
			n.apply([]editor.Edit{{Start: start, End: end, Text: out}}, nil)
		}
		return nil
	}
	now := c.Now().Local()
	switch action {
	case "add":
		dialog.show(task.Item{}, now, func(draft task.Item) error { return save(&draft) })
	case "edit":
		dialog.show(it, now, func(draft task.Item) error { return save(&draft) })
	case "complete":
		next := task.Complete(it, now)
		if err := save(&next); err != nil {
			c.Toast(err.Error())
		} else if !next.Completed() {
			c.Toast("Next: " + task.When(next, now))
		}
	case "reopen":
		next := task.Reopen(it)
		if err := save(&next); err != nil {
			c.Toast(err.Error())
		}
	case "delete":
		if err := save(nil); err != nil {
			c.Toast(err.Error())
		}
	}
}
