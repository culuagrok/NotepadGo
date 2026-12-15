package app

import (
	"errors"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown/parser"

	"notepad/internal/account"
	"notepad/internal/subscription"
)

// accountTrackerSample is what Insert Account Tracker adds.
func accountTrackerSample(now time.Time) string {
	day := func(n int) string { return now.AddDate(0, 0, n).Format(time.DateOnly) }
	return "<!-- accounts -->\n\n" +
		"| Site | Account | Last access | Expires after |\n" +
		"| --- | --- | --- | --- |\n" +
		"| https://filen.io | name@example.com | " + day(0) + " | 90 |\n" +
		"| https://www.4shared.com | name@example.com | " + day(-100) + " | 180 |"
}

func (n *note) mountAccountDialog() {
	n.accDialog = new(accountDialog)
	n.accDialog.mount()
	ui.OnCleanup(func() { n.accDialog = nil })
}

// accountTable returns the table that follows an account marker block, and
// how many days ahead the marker warns.
func accountTable(d *parser.Document, bl *parser.Block) (*parser.Block, int) {
	if bl.Parent != 0 || bl.Next >= d.Len() {
		return nil, 0
	}
	src := d.Source()
	warn, ok := account.ParseMarker(src[bl.Start:bl.End])
	if !ok {
		return nil, 0
	}
	next := d.Block(bl.Next)
	if next.Kind != parser.Table || next.Parent != 0 || strings.TrimSpace(src[bl.End:next.Start]) != "" {
		return nil, 0
	}
	return next, warn
}

func (n *note) accountAction(start, end int, version uint64, action string, it account.Item) {
	c := ui.Current()
	if strings.HasPrefix(action, "remind-") {
		n.reminderAction(0, action, subscription.Item{})
		return
	}
	dialog := n.accDialog
	stale := func() bool {
		return dialog == nil || n.accDialog != dialog || !n.liveOn() || n.code.Buffer.Version() != version
	}
	if stale() {
		c.Toast("The note changed. Reopen the tracker.")
		return
	}
	save := func(next *account.Item) error {
		if stale() {
			return errors.New("The note changed. Reopen the tracker.")
		}
		table := n.code.Buffer.String()[start:end]
		out, err := account.Rewrite(table, it, next)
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
		dialog.show(account.Item{LastAccess: now.Format(time.DateOnly), Days: 90}, func(draft account.Item) error { return save(&draft) })
	case "edit":
		dialog.show(it, func(draft account.Item) error { return save(&draft) })
	case "accessed":
		next := account.Accessed(it, now)
		if err := save(&next); err != nil {
			c.Toast(err.Error())
		}
	case "open":
		if u := account.SiteURL(it.Site); u != "" {
			c.OpenURLThen(u, func(err error) {
				if err != nil {
					ui.Current().Toast("Could not open the site.")
				}
			})
		}
	case "copy":
		c.WriteClipboard(it.Account)
		c.Toast("Copied " + it.Account)
	case "delete":
		if err := save(nil); err != nil {
			c.Toast(err.Error())
		}
	}
}
