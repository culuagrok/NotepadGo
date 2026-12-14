package subscription

import (
	"encoding/json"
	"testing"
	"time"
)

func TestReminderEligibilityAndLeadDisable(t *testing.T) {
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		item Item
		lead int
		want bool
	}{
		{"active weekly", Item{Cycle: "weekly", Status: "active", Next: "2026-12-15"}, 3, true},
		{"active monthly", Item{Cycle: "monthly", Status: "active", Next: "2026-12-15"}, 3, true},
		{"active quarterly", Item{Cycle: "quarterly", Status: "active", Next: "2026-12-15"}, 3, true},
		{"active yearly", Item{Cycle: "yearly", Status: "active", Next: "2026-12-15"}, 3, true},
		{"active free ineligible", Item{Cycle: "free", Status: "active", Next: "2026-12-15"}, 3, false},
		{"trial paid", Item{Cycle: "monthly", Status: "trial", Next: "2026-12-15"}, 3, true},
		{"trial free eligible", Item{Cycle: "free", Status: "trial", Next: "2026-12-15"}, 3, true},
		{"trial unknown cycle", Item{Cycle: "daily", Status: "trial", Next: "2026-12-15"}, 3, false},
		{"paused ineligible", Item{Cycle: "monthly", Status: "paused", Next: "2026-12-15"}, 3, false},
		{"cancelled ineligible", Item{Cycle: "monthly", Status: "cancelled", Next: "2026-12-15"}, 3, false},
		{"blank next ineligible", Item{Cycle: "monthly", Status: "active", Next: ""}, 3, false},
		{"invalid next ineligible", Item{Cycle: "monthly", Status: "active", Next: "2026-02-29"}, 3, false},
		{"lead 0 disables", Item{Cycle: "monthly", Status: "active", Next: "2026-12-14"}, 0, false},
		{"lead negative disables", Item{Cycle: "monthly", Status: "active", Next: "2026-12-14"}, -1, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ReminderDue(tc.item, tc.lead, now, ReminderState{}); got != tc.want {
				t.Fatalf("ReminderDue(%+v, lead=%d) = %v, want %v", tc.item, tc.lead, got, tc.want)
			}
		})
	}
}

func TestReminderLeadWindowDueDayAndOverdue(t *testing.T) {
	it := Item{Name: "Cloud", Cycle: "monthly", Status: "active", Next: "2026-12-20"}
	day := func(d int) time.Time { return time.Date(2026, 12, d, 9, 0, 0, 0, time.UTC) }

	// Lead = 7: before window -> false; enter late (day 15, 5 days before) -> catch up once.
	var st ReminderState
	if ReminderDue(it, 7, day(12), st) {
		t.Fatal("expected not due 8 days before with lead=7")
	}
	if !ReminderDue(it, 7, day(15), st) {
		t.Fatal("expected catch-up lead notice 5 days before with lead=7")
	}
	st = Delivered(it, day(15), 7)
	// No repeat across restarts during remaining lead days.
	for _, d := range []int{15, 16, 17, 19} {
		if ReminderDue(it, 7, day(d), st) {
			t.Fatalf("expected no repeat on Dec %d after lead delivered", d)
		}
	}
	// Due day fires a second notice.
	if !ReminderDue(it, 7, day(20), st) {
		t.Fatal("expected due-day notice after lead notice")
	}
	st = Delivered(it, day(20), 7)
	// No repeat on due day or overdue days after due-day delivery.
	for _, d := range []int{20, 21, 25} {
		if ReminderDue(it, 7, day(d), st) {
			t.Fatalf("expected no repeat on Dec %d after due-day notice", d)
		}
	}

	// Missed both lead and due day -> fires once when overdue, never again.
	st = ReminderState{}
	if !ReminderDue(it, 3, day(22), st) {
		t.Fatal("expected overdue catch-up notice when due day was missed")
	}
	st = Delivered(it, day(22), 3)
	if ReminderDue(it, 3, day(22), st) || ReminderDue(it, 3, day(24), st) {
		t.Fatal("expected no repeat after overdue notice delivered")
	}

	// Lead = 1 fires 1 day before, not 2 days before.
	if ReminderDue(it, 1, day(18), ReminderState{}) {
		t.Fatal("expected not due 2 days before with lead=1")
	}
	if !ReminderDue(it, 1, day(19), ReminderState{}) {
		t.Fatal("expected due 1 day before with lead=1")
	}
}

func TestReminderSnoozeAndEarlyReminder(t *testing.T) {
	it := Item{Name: "Cloud", Cycle: "monthly", Status: "active", Next: "2026-12-30"}
	at := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.UTC) }

	// Early reminder requested before lead=3 window (Dec 20 is 10 days before Dec 30).
	until := at(20, 9, 0)
	st := Snooze(until)
	if !st.Until().Equal(until) {
		t.Fatalf("Until() = %v, want %v", st.Until(), until)
	}
	if ReminderDue(it, 3, at(20, 8, 59), st) {
		t.Fatal("snooze should suppress before expiry")
	}
	if !ReminderDue(it, 3, at(20, 9, 0), st) {
		t.Fatal("expired snooze should fire early reminder before lead window")
	}
	if ReminderDue(it, 0, at(20, 9, 0), st) {
		t.Fatal("lead=0 should still disable expired snooze")
	}
	st = Delivered(it, at(20, 9, 0), 3)
	if st != (ReminderState{}) {
		t.Fatalf("Delivered outside lead window = %+v, want zero ReminderState", st)
	}
	if ReminderDue(it, 3, at(20, 9, 1), st) {
		t.Fatal("early snooze should fire only once")
	}
	// Later selected lead reminder (Dec 27, 3 days before) must still fire.
	if !ReminderDue(it, 3, at(27, 9, 0), st) {
		t.Fatal("early snooze must not swallow later lead reminder")
	}
	st = Delivered(it, at(27, 9, 0), 3)
	if ReminderDue(it, 3, at(28, 9, 0), st) {
		t.Fatal("lead reminder should not repeat")
	}
	if !ReminderDue(it, 3, at(30, 9, 0), st) {
		t.Fatal("due-day reminder should still fire after lead reminder")
	}

	// Snooze across due day suppresses due-day notice until snooze expires, then repeats once.
	st = Snooze(at(31, 10, 0))
	if ReminderDue(it, 7, at(30, 12, 0), st) {
		t.Fatal("active snooze should suppress due-day notice")
	}
	if !ReminderDue(it, 7, at(31, 10, 0), st) {
		t.Fatal("snooze should fire once upon expiry")
	}
	st = Delivered(it, at(31, 10, 0), 7)
	if ReminderDue(it, 7, at(31, 10, 5), st) {
		t.Fatal("snooze should not repeat after delivery")
	}

	// Paused/cancelled item stays suppressed even after snooze expires.
	paused := it
	paused.Status = "paused"
	if ReminderDue(paused, 7, at(31, 10, 0), Snooze(at(31, 9, 0))) {
		t.Fatal("ineligible paused item must not fire after snooze")
	}

	// Zero Snooze returns zero ReminderState.
	if z := Snooze(time.Time{}); z != (ReminderState{}) {
		t.Fatalf("Snooze(zero) = %+v, want zero", z)
	}
}

func TestReminderLocalCalendarAndDST(t *testing.T) {
	it := Item{Cycle: "monthly", Status: "active", Next: "2026-12-15"}

	// 2026-12-15 01:00 +07:00 is 2026-12-14 18:00 UTC -> local date is due day (Dec 15).
	plus7 := time.FixedZone("UTC+7", 7*3600)
	nowPlus7 := time.Date(2026, 12, 15, 1, 0, 0, 0, plus7)
	st := Delivered(it, nowPlus7, 3)
	if st.Stage != reminderStageDue {
		t.Fatalf("UTC+7 due day delivered stage = %q, want %q", st.Stage, reminderStageDue)
	}
	if ReminderDue(it, 3, nowPlus7, st) {
		t.Fatal("should not repeat after due-day delivery")
	}

	// 2026-12-14 22:00 -05:00 is 2026-12-15 03:00 UTC -> local date is Dec 14 (1 day before).
	minus5 := time.FixedZone("UTC-5", -5*3600)
	nowMinus5 := time.Date(2026, 12, 14, 22, 0, 0, 0, minus5)
	if !ReminderDue(it, 1, nowMinus5, ReminderState{}) {
		t.Fatal("UTC-5 Dec 14 should be in lead=1 window for Dec 15")
	}
	st = Delivered(it, nowMinus5, 1)
	if st.Stage != reminderStageLead {
		t.Fatalf("UTC-5 lead day delivered stage = %q, want %q", st.Stage, reminderStageLead)
	}
	// After midnight local time (Dec 15 00:05 -05:00), due-day notice fires.
	if !ReminderDue(it, 1, time.Date(2026, 12, 15, 0, 5, 0, 0, minus5), st) {
		t.Fatal("UTC-5 Dec 15 should fire due-day notice")
	}

	// DST spring-forward (23-hour day in America/New_York): Mar 8 -> Mar 9 is 1 calendar day.
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skipf("tzdata unavailable: %v", err)
	}
	dstItem := Item{Cycle: "monthly", Status: "active", Next: "2026-03-09"}
	springMorning := time.Date(2026, 3, 8, 0, 30, 0, 0, ny)
	if !ReminderDue(dstItem, 1, springMorning, ReminderState{}) {
		t.Fatal("DST spring-forward day should be 1 calendar day before Mar 9")
	}
	st = Delivered(dstItem, springMorning, 1)
	if st.Stage != reminderStageLead {
		t.Fatalf("DST spring-forward delivered stage = %q, want %q", st.Stage, reminderStageLead)
	}
	if !ReminderDue(dstItem, 1, time.Date(2026, 3, 9, 8, 0, 0, 0, ny), st) {
		t.Fatal("Mar 9 due-day notice should still fire after Mar 8 lead notice")
	}
}

func TestReminderStateCompactJSON(t *testing.T) {
	b, err := json.Marshal(ReminderState{})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "{}" {
		t.Fatalf("zero ReminderState JSON = %s, want {}", b)
	}

	leadState := Delivered(Item{Next: "2026-12-20"}, time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC), 3)
	b, err = json.Marshal(leadState)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"stage":"lead"}` {
		t.Fatalf("lead ReminderState JSON = %s, want {\"stage\":\"lead\"}", b)
	}

	until := time.Date(2026, 12, 19, 15, 30, 0, 123456789, time.FixedZone("UTC+7", 7*3600))
	snoozed := Snooze(until)
	b, err = json.Marshal(snoozed)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"snooze_until":"2026-12-19T08:30:00.123456789Z"}` {
		t.Fatalf("snoozed ReminderState JSON = %s", b)
	}

	var roundTrip ReminderState
	if err := json.Unmarshal(b, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if !roundTrip.Until().Equal(until) || roundTrip.Stage != "" {
		t.Fatalf("round-trip mismatch: got %+v, want Until=%v", roundTrip, until)
	}
}
