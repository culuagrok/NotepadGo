package app

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/markdown/parser"

	"notepad/internal/account"
	"notepad/internal/kanban"
	"notepad/internal/subscription"
	"notepad/internal/task"
)

var reminderTitles = map[string]string{
	"subscription": "Subscription renewal",
	"trial":        "Trial ending",
	"account":      "Account expiring",
	"expired":      "Account expired",
	"task":         "Task due",
	"overdue":      "Task overdue",
	"card":         "Card due",
	"card-overdue": "Card overdue",
}

// clip shortens a name for a notification line.
func clip(name string) string {
	r := []rune(name)
	if len(r) > 40 {
		r = append(r[:39], '…')
	}
	return string(r)
}

// allReminderRows lists every row that can remind in a document:
// subscriptions and accounts the chosen days before and on their date,
// open tasks and kanban cards outside the done lane at their due time.
func allReminderRows(source, text string, now time.Time) []reminderRow {
	rows := reminderRows(source, text, now)
	if !strings.Contains(text, "<!--") {
		return rows
	}
	hasAccounts, hasTasks := strings.Contains(text, "accounts"), strings.Contains(text, "tasks")
	hasKanban := strings.Contains(text, "kanban")
	if !hasAccounts && !hasTasks && !hasKanban {
		return rows
	}
	d := parser.New(markdownSyntax)
	d.Set(text)
	counts := map[string]int{}
	key := func(parts ...string) string {
		id := fmt.Sprintf("%q", parts)
		counts[id]++
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%d", id, counts[id])))
		return fmt.Sprintf("%x", sum[:16])
	}
	for i := range d.Children(0) {
		bl := d.Block(i)
		if bl.Kind != parser.HTMLBlock {
			continue
		}
		if table, _ := accountTable(d, bl); table != nil && hasAccounts {
			start := strings.LastIndexByte(text[:table.Start], '\n') + 1
			for _, it := range account.FromTable(d, bl.Next, now).Items {
				kind := "account"
				if it.Left <= 0 {
					kind = "expired"
				}
				name := account.Name(it.Site)
				if it.Account != "" {
					name += " (" + it.Account + ")"
				}
				rows = append(rows, reminderRow{
					start: start, kind: kind, key: key("account", source, it.Site, it.Account, it.Expires),
					line: clip(name) + " · " + it.Countdown + " (" + it.Expires + ")",
					due: func(lead int, now time.Time, st subscription.ReminderState) bool {
						return subscription.DueInDays(account.RemindDays(it, now), lead, now, st)
					},
					sent: func(lead int, now time.Time) subscription.ReminderState {
						return subscription.DeliveredInDays(account.RemindDays(it, now), lead)
					},
				})
			}
		} else if table := taskTable(d, bl); table != nil && hasTasks {
			start := strings.LastIndexByte(text[:table.Start], '\n') + 1
			for _, it := range task.FromTable(d, bl.Next, now).Open() {
				if !it.Dated() {
					continue
				}
				left, level := task.Left(it, now)
				kind := "task"
				if level == task.Overdue {
					kind = "overdue"
				}
				at := task.RemindAt(it)
				rows = append(rows, reminderRow{
					start: start, kind: kind, key: key("task", source, it.Name, it.Due),
					line: clip(it.Name) + " · " + left + " (" + it.Due + ")",
					due: func(_ int, now time.Time, st subscription.ReminderState) bool {
						return subscription.DueAt(at, now, st)
					},
					sent: func(int, time.Time) subscription.ReminderState { return subscription.DeliveredAt() },
				})
			}
		} else if table, lanes := kanbanTable(d, bl); table != nil && hasKanban {
			start := strings.LastIndexByte(text[:table.Start], '\n') + 1
			rep := kanban.FromTable(d, bl.Next, lanes, now)
			for _, it := range rep.Items {
				if !it.Dated() || rep.Done(it.Lane) {
					continue
				}
				// A card keeps its reminder as it moves between open lanes.
				t := it.Task()
				left, level := task.Left(t, now)
				kind := "card"
				if level == task.Overdue {
					kind = "card-overdue"
				}
				at := task.RemindAt(t)
				rows = append(rows, reminderRow{
					start: start, kind: kind, key: key("kanban", source, it.Name, it.Due),
					line: clip(it.Name) + " · " + left + " (" + it.Due + ")",
					due: func(_ int, now time.Time, st subscription.ReminderState) bool {
						return subscription.DueAt(at, now, st)
					},
					sent: func(int, time.Time) subscription.ReminderState { return subscription.DeliveredAt() },
				})
			}
		}
	}
	return rows
}
