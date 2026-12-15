package subscription

import (
	"strings"
	"time"
)

const (
	reminderStageLead = "lead"
	reminderStageDue  = "due"
)

// ReminderState records reminder delivery progress or an explicit snooze for a
// single subscription renewal date. Its zero value encodes compactly as "{}".
type ReminderState struct {
	Stage       string    `json:"stage,omitempty"`
	SnoozeUntil time.Time `json:"snooze_until,omitzero"`
}

// Until returns the snooze expiry instant, or the zero time if not snoozed.
func (s ReminderState) Until() time.Time {
	return s.SnoozeUntil
}

// Snooze returns a ReminderState that suppresses all reminders until the given
// time, after which a reminder fires once (even before the lead window).
func Snooze(until time.Time) ReminderState {
	if until.IsZero() {
		return ReminderState{}
	}
	return ReminderState{SnoozeUntil: until.UTC()}
}

// Delivered returns the ReminderState after delivering a reminder for it at now
// under lead (calendar days before Next), clearing any active snooze. Delivering
// an early reminder outside the lead window returns the zero ReminderState so
// the later lead and due notices still fire.
func Delivered(it Item, now time.Time, lead int) ReminderState {
	days, ok := reminderDays(it.Next, now)
	if !ok {
		return ReminderState{}
	}
	return DeliveredInDays(days, lead)
}

// DeliveredInDays is Delivered for a date that is days calendar days away.
func DeliveredInDays(days, lead int) ReminderState {
	switch {
	case days <= 0:
		return ReminderState{Stage: reminderStageDue}
	case days <= lead:
		return ReminderState{Stage: reminderStageLead}
	default:
		return ReminderState{}
	}
}

// DueInDays is ReminderDue for a date that is days calendar days away, for
// trackers other than subscriptions.
func DueInDays(days, lead int, now time.Time, state ReminderState) bool {
	if lead <= 0 {
		return false
	}
	if until := state.Until(); !until.IsZero() {
		return !now.Before(until)
	}
	if days <= 0 {
		return state.Stage != reminderStageDue
	}
	if days <= lead {
		return state.Stage != reminderStageLead && state.Stage != reminderStageDue
	}
	return false
}

// DueAt reports whether a single reminder at the instant at should fire.
// It fires once, late if the app was not running.
func DueAt(at, now time.Time, state ReminderState) bool {
	if until := state.Until(); !until.IsZero() {
		return !now.Before(until)
	}
	return !now.Before(at) && state.Stage != reminderStageDue
}

// DeliveredAt is the state after a reminder from DueAt was delivered.
func DeliveredAt() ReminderState { return ReminderState{Stage: reminderStageDue} }

// ReminderDue reports whether a reminder should fire for it at now under the
// global lead window (in calendar days; <= 0 disables reminders) and prior state.
func ReminderDue(it Item, lead int, now time.Time, state ReminderState) bool {
	if lead <= 0 {
		return false
	}
	if !reminderEligible(it) {
		return false
	}
	days, ok := reminderDays(it.Next, now)
	return ok && DueInDays(days, lead, now, state)
}

// reminderDays counts calendar days to next for reminders. A date with a
// time counts as tomorrow until the time, so the due reminder comes then.
func reminderDays(next string, now time.Time) (int, bool) {
	date, at, timed, ok := nextAt(strings.TrimSpace(next), now.Location())
	if !ok {
		return 0, false
	}
	return DaysAt(calendarDaysUntil(date, now), at, timed, now), true
}

// DaysAt adjusts days, the calendar days until a date, for reminders: a
// date with a time counts as tomorrow on the day until the instant at.
func DaysAt(days int, at time.Time, timed bool, now time.Time) int {
	if timed && days == 0 && now.Before(at) {
		return 1
	}
	return days
}

func reminderEligible(it Item) bool {
	status := strings.ToLower(strings.TrimSpace(it.Status))
	cycle := strings.ToLower(strings.TrimSpace(it.Cycle))
	switch status {
	case "active":
		return annualFactor(cycle) != 0
	case "trial":
		return annualFactor(cycle) != 0 || cycle == "free"
	}
	return false
}

func calendarDaysUntil(nextUTC, now time.Time) int {
	ny, nm, nd := now.Date()
	todayUTC := time.Date(ny, nm, nd, 0, 0, 0, 0, time.UTC)
	return int((nextUTC.Unix() - todayUTC.Unix()) / 86400)
}
