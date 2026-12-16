package app

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"notepad/internal/subscription"
)

const reminderSetting = "subscriptions.reminders"

// History lives alongside the session, separate from a note's undoable text.
// The last delivered stage survives a snooze so clearing it can't replay it.
type reminderHistory map[string]reminderRecord
type reminderRecord struct {
	Last        subscription.ReminderState `json:"last,omitzero"`
	SnoozeUntil int64                      `json:"until,omitempty"`
	Updated     int64                      `json:"updated"`
}

func (r reminderRecord) schedule() subscription.ReminderState {
	if r.SnoozeUntil != 0 {
		return subscription.Snooze(time.Unix(r.SnoozeUntil, 0))
	}
	return r.Last
}

func (g *group) reminderLead() int {
	if g.prefs != nil {
		switch g.prefs.current[reminderSetting] {
		case "1 day":
			return 1
		case "3 days":
			return 3
		case "7 days":
			return 7
		}
	}
	return 0
}

func (n *note) reminderLead() int {
	if n.ws == nil {
		return 0
	}
	return n.ws.group().reminderLead()
}

// reminderRow is one dated row of a subscription, account or task tracker.
type reminderRow struct {
	start int
	item  subscription.Item // subscriptions only
	key   string
	kind  string // subscription, trial, account, expired, task or overdue
	line  string // the notification's line for this row
	due   func(lead int, now time.Time, state subscription.ReminderState) bool
	sent  func(lead int, now time.Time) subscription.ReminderState
}

func (n *note) reminderSource() string {
	if n.path != "" {
		return n.path
	}
	return n.id
}

// Share the preview's marker and GFM rules. Duplicate names on the same date
// get their own ordinal, independent of sorting or unrelated inserted lines.
func reminderRows(source, text string, now time.Time) []reminderRow {
	var rows []reminderRow
	counts := map[[2]string]int{}
	for start, report := range trackerReports(text, now) {
		for _, it := range report.Items {
			pair := [2]string{it.Name, it.Next}
			counts[pair]++
			sum := sha256.Sum256([]byte(fmt.Sprintf("%q/%q/%q/%d", source, it.Name, it.Next, counts[pair])))
			kind := "subscription"
			if it.Status == "trial" {
				kind = "trial"
			}
			rows = append(rows, reminderRow{
				start: start, item: it, key: fmt.Sprintf("%x", sum[:16]), kind: kind,
				line: clip(it.Name) + " · " + it.Countdown + " (" + it.Next + ")",
				due: func(lead int, now time.Time, st subscription.ReminderState) bool {
					return subscription.ReminderDue(it, lead, now, st)
				},
				sent: func(lead int, now time.Time) subscription.ReminderState { return subscription.Delivered(it, now, lead) },
			})
		}
	}
	return rows
}

func (n *note) reminderKey(start int, it subscription.Item) string {
	for _, r := range reminderRows(n.reminderSource(), n.code.Buffer.String(), time.Now()) {
		if r.start == start && r.item.Row == it.Row {
			return r.key
		}
	}
	return ""
}

func (n *note) snoozeUntil(start int, it subscription.Item) time.Time {
	if n.ws != nil {
		h := n.ws.group().reminderHistory
		if len(h) > 0 {
			if until := h[n.reminderKey(start, it)].SnoozeUntil; until != 0 {
				return time.Unix(until, 0)
			}
		}
	}
	return time.Time{}
}

func (g *group) setReminder(key string, r reminderRecord) {
	if g.reminderHistory == nil {
		g.reminderHistory = make(reminderHistory)
	}
	g.reminderHistory[key] = r
	g.touch()
}

func (n *note) reminderAction(start int, action string, it subscription.Item) bool {
	switch action {
	case "remind-off", "remind-1", "remind-3", "remind-7":
		c := ui.Current()
		if n.ws == nil || n.ws.group().prefs == nil {
			c.Toast("Preferences are unavailable.")
			return true
		}
		p := n.ws.group().prefs
		vals := p.capture()
		vals[reminderSetting] = map[string]string{"remind-off": "off", "remind-1": "1 day", "remind-3": "3 days", "remind-7": "7 days"}[action]
		if err := p.edit(settingsFile, p.overrides(vals)); err != nil {
			c.Toast(err.Error())
		}
		return true
	case "snooze-hour", "snooze-day", "unsnooze":
		if n.reminderLead() == 0 {
			return true
		}
		key := n.reminderKey(start, it)
		if key == "" {
			return true
		}
		g := n.ws.group()
		record := g.reminderHistory[key]
		now := ui.Current().Now().Local()
		record.Updated = now.Unix()
		switch action {
		case "snooze-hour":
			record.SnoozeUntil = now.Add(time.Hour).Unix()
		case "snooze-day":
			record.SnoozeUntil = now.AddDate(0, 0, 1).Unix()
		case "unsnooze":
			record.SnoozeUntil = 0
		}
		g.setReminder(key, record)
		n.touchLive()
		n.touchView()
		if record.SnoozeUntil == 0 {
			ui.Current().Toast("Snooze cleared.")
		} else {
			ui.Current().Toast("Snoozed until " + time.Unix(record.SnoozeUntil, 0).Format("Jan 2, 15:04"))
		}
		return true
	}
	return false
}

func (g *group) reminderNote(id string) *note {
	for _, w := range g.windows {
		if w.closed {
			continue
		}
		if i := slices.IndexFunc(w.notes, func(n *note) bool { return n.id == id }); i >= 0 {
			return w.notes[i]
		}
	}
	return nil
}
