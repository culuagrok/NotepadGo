package subscription

import (
	"testing"
	"time"
)

func TestTimedNext(t *testing.T) {
	table := "| Name | Price | Currency | Cycle | Next | Status |\n| --- | --- | --- | --- | --- | --- |\n" +
		"| Late | 1 | USD | monthly | 2026-12-18 11:00 | active |\n" +
		"| Plain | 1 | USD | monthly | 2026-12-18 | active |\n" +
		"| Past | 1 | USD | monthly | 2026-12-15 09:30 | trial |\n" +
		"| Bad | 1 | USD | monthly | 2026-12-18 24:61 | active |\n" +
		"| Glued | 1 | USD | monthly | 2026-12-18T11:00 | active |\n"
	now := time.Date(2026, 12, 15, 15, 0, 0, 0, time.Local)
	rep := Parse(table, now)
	if len(rep.Errors) != 2 || len(rep.Items) != 3 {
		t.Fatalf("report: %+v", rep)
	}
	want := []struct {
		name, countdown string
		days            int
	}{{"Past", "5h 30m overdue", 0}, {"Plain", "In 3 days", 3}, {"Late", "In 2d 20h", 3}}
	for i, w := range want {
		it := rep.Items[i]
		if it.Name != w.name || it.Countdown != w.countdown || it.Days != w.days {
			t.Errorf("%d: %s %q %d", i, it.Name, it.Countdown, it.Days)
		}
	}
	late := rep.Items[2]
	if !late.Timed || !late.At.Equal(time.Date(2026, 12, 18, 11, 0, 0, 0, time.Local)) {
		t.Fatalf("at: %+v", late)
	}
	paid, err := Paid(late)
	if err != nil || paid.Next != "2027-01-18 11:00" {
		t.Fatalf("paid: %q %v", paid.Next, err)
	}
	// The due reminder waits for the time on the day.
	day := func(h int) time.Time { return time.Date(2026, 12, 18, h, 0, 0, 0, time.Local) }
	if !ReminderDue(late, 1, day(9), ReminderState{}) || Delivered(late, day(9), 1).Stage != reminderStageLead {
		t.Fatal("lead before the time")
	}
	lead := ReminderState{Stage: reminderStageLead}
	if ReminderDue(late, 1, day(10), lead) || !ReminderDue(late, 1, day(11), lead) {
		t.Fatal("due at the time")
	}
	if Span(90*time.Second) != "1m" || Span(3*time.Hour+5*time.Minute) != "3h 05m" || Span(68*time.Hour) != "2d 20h" {
		t.Fatal("span")
	}
}
