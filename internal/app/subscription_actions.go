package app

import (
	"errors"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"notepad/internal/subscription"
)

// The dialog belongs to the editor pane, not a particular preview block.
// A redraw or opening a menu can replace the block before Save is pressed.
func (n *note) mountSubscriptionDialog() {
	n.subDialog = new(subscriptionDialog)
	n.subDialog.mount()
	n.subDialog.mountInsights()
	ui.OnCleanup(func() { n.subDialog = nil })
}

func (n *note) subscriptionAction(start, end int, version uint64, action string, it subscription.Item) {
	c := ui.Current()
	dialog := n.subDialog
	stale := func() bool {
		return dialog == nil || n.subDialog != dialog || !n.liveOn() || n.code.Buffer.Version() != version
	}
	if stale() {
		c.Toast("The note changed. Reopen the tracker.")
		return
	}
	if action == "insights" {
		dialog.insights.Set(&insightsSource{table: n.code.Buffer.String()[start:end]})
		return
	}
	if n.reminderAction(start, action, it) {
		return
	}
	save := func(next *subscription.Item) error {
		if stale() {
			return errors.New("The note changed. Reopen the tracker.")
		}
		table := n.code.Buffer.String()[start:end]
		out, err := subscription.Rewrite(table, it, next)
		if err != nil {
			return err
		}
		if out != table {
			n.apply([]editor.Edit{{Start: start, End: end, Text: out}}, nil)
		}
		return nil
	}

	next := it
	edit := func() {
		dialog.show(next, func(draft subscription.Item) error {
			if draft.Next != it.Next || draft.Cycle != it.Cycle {
				draft.Anchor = 0
			}
			if draft.Status == "cancelled" {
				draft.AutoRenew = false
			}
			return save(&draft)
		})
	}
	switch action {
	case "add", "edit":
		if action == "add" {
			next = subscription.Item{Cycle: "monthly", Status: "active", Currency: "USD",
				Next: c.Now().Local().Format(time.DateOnly)}
		}
		edit()
		return
	case "manage":
		if !subscription.ValidURL(it.URL) {
			c.Toast("Enter a valid HTTP or HTTPS link.")
			return
		}
		c.OpenURLThen(it.URL, func(err error) {
			if err != nil {
				ui.Current().Toast("Could not open the subscription link.")
			}
		})
		return
	case "paid":
		var err error
		next, err = subscription.Paid(it)
		if err != nil {
			c.Toast(err.Error())
			return
		}
	case "pause":
		next.Status = "paused"
	case "resume":
		next.Status = "active"
		if next.Next == "" && next.Cycle != "free" {
			next.Next = c.Now().Local().Format(time.DateOnly)
			edit()
			return
		}
	case "cancel":
		next.Status = "cancelled"
		next.AutoRenew = false
	case "delete":
		if err := save(nil); err != nil {
			c.Toast(err.Error())
		}
		return
	default:
		return
	}
	if err := save(&next); err != nil {
		c.Toast(err.Error())
	} else if action == "cancel" {
		c.Toast("Marked cancelled in this note. Cancel billing with the provider.")
	}
}
