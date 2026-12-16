package app

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestTrackerReminderControls(t *testing.T) {
	g := newGroup(nil)
	dir := t.TempDir()
	g.prefs = newPreferences(g, dir)
	g.prefs.initialize()
	w := g.newWorkspace()
	w.sticky = true
	n := testNote(t, filepath.Join(dir, "reminders.md"), actionExample)
	w.add(n, false)
	tt := ui.NewTesterWith(w.view, 340, 340, ui.TesterOptions{Now: time.Date(2027, 1, 30, 10, 0, 0, 0, time.Local)})
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	click := func(label string) { t.Helper(); trackerClick(t, tt, label) }
	if g.reminderLead() != 0 {
		t.Fatal("reminders enabled by default")
	}
	click("Subscription reminders")
	click("3 days before")
	if g.reminderLead() != 3 {
		t.Fatalf("lead not updated: %v", g.prefs.problem)
	}
	trackerSnapshot(t, tt, "reminders")
	click("Actions for Music")
	click("Snooze 1 hour")
	now := time.Date(2027, 1, 30, 10, 0, 0, 0, time.Local)
	rows := reminderRows(n.path, n.text(), now)
	if len(rows) != 2 || rows[0].item.Name != "Music" {
		t.Fatalf("rows %v", rows)
	}
	music := rows[0]
	if got := n.snoozeUntil(music.start, music.item); !got.Equal(now.Add(time.Hour)) {
		t.Fatalf("hour snooze: %s", got)
	}
	click("Actions for Music")
	click("Clear snooze")
	if !n.snoozeUntil(music.start, music.item).IsZero() {
		t.Fatal("snooze not cleared")
	}
	click("Actions for Music")
	click("Snooze 1 day")
	if got := n.snoozeUntil(music.start, music.item); !got.Equal(now.AddDate(0, 0, 1)) {
		t.Fatalf("day snooze: %s", got)
	}
	if n.edited || n.code.Buffer.String() != actionExample {
		t.Fatal("reminder controls edited the note")
	}
	other := newGroup(nil)
	other.prefs = newPreferences(other, dir)
	other.prefs.initialize()
	if other.reminderLead() != 3 {
		t.Fatal("lead not persisted")
	}
	click("Subscription reminders")
	click("Off")
	if g.reminderLead() != 0 {
		t.Fatal("off did not disable reminders")
	}
}

func TestReminderDeliveryAndRestore(t *testing.T) {
	dir := t.TempDir()
	sessionDir := filepath.Join(dir, "Session")
	g := newGroup(newSession(sessionDir))
	w := g.newWorkspace()
	n := testNote(t, filepath.Join(dir, "tracker.md"), actionExample)
	w.add(n, false)
	w.add(testNote(t, filepath.Join(dir, "plain.txt"), actionExample), false)
	sticky := g.newWorkspace()
	sticky.sticky = true
	s := testNote(t, filepath.Join(dir, "sticky.md"), strings.Replace(actionExample, "2027-02-15", "2027-01-30", 1))
	sticky.add(s, false)
	now := time.Date(2027, 1, 30, 10, 0, 0, 0, time.Local)
	var sent []mygo.NotificationOptions
	r := reminderRunner{main: func(fn func()) { fn() }, send: func(_ context.Context, o mygo.NotificationOptions) error { sent = append(sent, o); return nil }}
	check := func(g *group, now time.Time) {
		t.Helper()
		if err := r.check(t.Context(), g, 3, now); err != nil {
			t.Fatal(err)
		}
	}
	check(g, now)
	check(g, now)
	if len(sent) != 2 || sent[0].Title != "Trial ending" || !strings.Contains(sent[0].Body, "Music") || strings.Contains(sent[0].Body, "https") || sent[1].Title != "2 subscription reminders" || !strings.Contains(sent[1].Body, "Hosting") {
		t.Fatalf("expected one alert per note: %v", sent)
	}
	g.openReminder(sent[0].ID)
	if w.active() != n {
		t.Fatal("click did not focus the background tab")
	}
	music := reminderRows(n.path, n.text(), now)[0]
	rec := g.reminderHistory[music.key]
	rec.SnoozeUntil = now.Add(time.Hour).Unix()
	g.setReminder(music.key, rec)
	if err := g.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	restored := newGroup(newSession(sessionDir))
	restored.newWorkspace().restore()
	if !maps.Equal(restored.reminderHistory, g.reminderHistory) {
		t.Fatalf("history after reload: %v", restored.reminderHistory)
	}
	check(restored, now.Add(59*time.Minute))
	if len(sent) != 2 {
		t.Fatalf("unexpected repeat after restart: %v", sent)
	}
	check(restored, now.Add(time.Hour))
	check(restored, now.Add(2*time.Hour))
	if len(sent) != 3 || sent[2].ID != sent[0].ID {
		t.Fatalf("snooze should repeat once: %v", sent)
	}
	check(restored, now.AddDate(0, 0, 1))
	check(restored, now.AddDate(0, 0, 2))
	if len(sent) != 5 {
		t.Fatalf("expected due-day follow-up per trial: %v", sent)
	}
}

func TestReminderStaleAndFailedDelivery(t *testing.T) {
	g := newGroup(nil)
	w := g.newWorkspace()
	n := testNote(t, filepath.Join(t.TempDir(), "tracker.md"), actionExample)
	w.add(n, false)
	now := time.Date(2027, 1, 30, 10, 0, 0, 0, time.Local)
	music := reminderRows(n.path, n.text(), now)[0]
	var calls int
	fail := errors.New("unavailable")
	r := reminderRunner{main: func(fn func()) {
		calls++
		if calls == 2 {
			n.rev++
		}
		fn()
	}, send: func(context.Context, mygo.NotificationOptions) error { return fail }}
	if err := r.check(t.Context(), g, 3, now); err != nil {
		t.Fatalf("stale data sent: %v", err)
	}
	if err := r.check(t.Context(), g, 3, now); err != fail || len(g.reminderHistory) != 0 {
		t.Fatal("failed delivery was marked as sent")
	}
	second := testNote(t, filepath.Join(t.TempDir(), "second.md"), actionExample)
	w.add(second, false)
	r.send = func(_ context.Context, o mygo.NotificationOptions) error {
		if o.ID == reminderPrefix+n.id {
			return fail
		}
		return nil
	}
	if err := r.check(t.Context(), g, 3, now); err != fail || len(g.reminderHistory) != 1 {
		t.Fatal("one failed note blocked others")
	}
	later := reminderRecord{Updated: now.Unix(), SnoozeUntil: now.Add(time.Hour).Unix()}
	r.send = func(context.Context, mygo.NotificationOptions) error { g.setReminder(music.key, later); return nil }
	if err := r.check(t.Context(), g, 3, now); err != nil || g.reminderHistory[music.key] != later {
		t.Fatal("delivery overwrote a newer snooze")
	}
}

func TestReminderScopeAndIdentity(t *testing.T) {
	now := time.Date(2027, 1, 30, 10, 0, 0, 0, time.Local)
	for _, text := range []string{strings.Replace(actionExample, subscriptionMarker, "", 1), "~~~md\n" + actionExample + "\n~~~", strings.ReplaceAll(strings.ReplaceAll(actionExample, "9.99", "bad"), "150000", "bad")} {
		if got := reminderRows("note", text, now); len(got) != 0 {
			t.Fatalf("unexpected rows %v", got)
		}
	}
	both := reminderRows("note", actionExample+"\n"+actionExample, now)
	if len(both) != 4 || both[0].key == both[2].key || both[0].start == both[2].start {
		t.Fatalf("duplicate key %v", both)
	}
	changed := reminderRows("note", strings.Replace(actionExample, "2027-01-31", "2027-02-01", 1), now)
	if changed[0].key == both[0].key || changed[1].key != both[1].key {
		t.Fatal("renewal should reset only its own history")
	}
}
