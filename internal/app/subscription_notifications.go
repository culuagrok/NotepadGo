package app

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const reminderPrefix = "subscription-"

type reminderRunner struct {
	cancel context.CancelFunc
	main   func(func())
	send   func(context.Context, mygo.NotificationOptions) error
}

func (g *group) startReminders() {
	g.reminders = &reminderRunner{
		main: mygo.RunOnMain,
		send: func(ctx context.Context, o mygo.NotificationOptions) error {
			if !mygo.NotificationsSupported() {
				return fmt.Errorf("desktop notifications unavailable")
			}
			return mygo.NewNotification(o).ShowContext(ctx)
		},
	}
	g.resetReminderTimer()
}

func (g *group) openReminder(id string) {
	key, ok := strings.CutPrefix(id, reminderPrefix)
	if !ok || g.quitting {
		return
	}
	g.restoreReminderWindows()
	if n := g.reminderNote(key); n != nil {
		w := n.ws
		w.choose(n)
		if w.win != nil {
			w.win.Show()
			w.win.Focus()
		}
	}
}

func (g *group) resetReminderTimer() {
	r := g.reminders
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
	lead := g.reminderLead()
	if g.quitting || lead == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	go func() {
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				delay := time.Minute
				if err := r.check(ctx, g, lead, time.Now()); err != nil && ctx.Err() == nil {
					log.Println("subscription reminders:", err)
					r.main(func() {
						if w := g.target(); w != nil && !g.quitting && ctx.Err() == nil {
							if n := w.active(); n != nil && n.post != nil {
								n.post(func() {
									if ctx.Err() == nil {
										ui.Current().Toast("Could not send subscription reminders. Check desktop notification permissions. Retrying in 15 minutes.")
									}
								})
							}
						}
					})
					delay = 15 * time.Minute
				}
				timer.Reset(delay)
			}
		}
	}()
}

type reminderDocument struct {
	id, source, text string
	rev              uint64
}

func (d reminderDocument) current(g *group) bool {
	n := g.reminderNote(d.id)
	return n != nil && n.rev == d.rev && n.reminderSource() == d.source && n.seen == n.code.Buffer.Version()
}

// check runs serially off the UI thread. Only immutable strings leave the
// snapshot. Recheck the live note and snoozes before each native delivery.
func (r *reminderRunner) check(ctx context.Context, g *group, lead int, now time.Time) error {
	var docs []reminderDocument
	r.main(func() {
		if ctx.Err() != nil || g.quitting {
			return
		}
		for _, w := range g.windows {
			if w.closed {
				continue
			}
			for _, n := range w.notes {
				if n.path == "" || isMarkdown(n.path) {
					docs = append(docs, reminderDocument{n.id, n.reminderSource(), n.text(), n.rev})
				}
			}
		}
	})
	var deliveryErr error
	live := make(map[string]bool)
	for _, d := range docs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rows := allReminderRows(d.source, d.text, now)
		if len(rows) == 0 {
			continue
		}
		var due []reminderRow
		prior := make(reminderHistory)
		r.main(func() {
			if ctx.Err() != nil || g.quitting || !d.current(g) {
				return
			}
			for _, row := range rows {
				live[row.key] = true
				rec := g.reminderHistory[row.key]
				if row.due(lead, now, rec.schedule()) {
					prior[row.key] = rec
					due = append(due, row)
				}
			}
		})
		if len(due) == 0 {
			continue
		}
		sendCtx, cancel := context.WithTimeout(ctx, time.Minute)
		err := r.send(sendCtx, reminderMessage(d.id, due))
		cancel()
		if err != nil {
			deliveryErr = err
			continue
		}
		r.main(func() {
			if g.quitting {
				return
			}
			for _, row := range due {
				// A new snooze while the OS permission dialog was open wins.
				if g.reminderHistory[row.key] == prior[row.key] {
					g.setReminder(row.key, reminderRecord{Last: row.sent(lead, now), Updated: now.Unix()})
				}
			}
		})
	}
	r.main(func() {
		if ctx.Err() != nil || g.quitting {
			return
		}
		cutoff := now.AddDate(0, 0, -90).Unix()
		for key, rec := range g.reminderHistory {
			if !live[key] && rec.Updated < cutoff {
				delete(g.reminderHistory, key)
				g.touch()
			}
		}
	})
	return deliveryErr
}

func reminderMessage(id string, due []reminderRow) mygo.NotificationOptions {
	o := mygo.NotificationOptions{ID: reminderPrefix + id, Group: "subscriptions", Title: reminderTitles[due[0].kind]}
	if len(due) > 1 {
		group := func(kind string) string {
			switch kind {
			case "subscription", "trial":
				return "subscription"
			case "account", "expired":
				return "account"
			case "card", "card-overdue":
				return "card"
			}
			return "task"
		}
		o.Title = fmt.Sprintf("%d reminders", len(due))
		if !slices.ContainsFunc(due, func(r reminderRow) bool { return group(r.kind) != group(due[0].kind) }) {
			o.Title = fmt.Sprintf("%d %s reminders", len(due), group(due[0].kind))
		}
	}
	var lines []string
	for _, row := range due[:min(len(due), 3)] {
		lines = append(lines, row.line)
	}
	if len(due) > 3 {
		lines = append(lines, fmt.Sprintf("+%d more", len(due)-3))
	}
	o.Body = strings.Join(lines, "\n")
	return o
}
