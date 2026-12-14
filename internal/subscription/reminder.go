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
	nextUTC, ok := parseISODate(strings.TrimSpace(it.Next))
	if !ok {
		return ReminderState{}
	}
	days := calendarDaysUntil(nextUTC, now)
	switch {
	case days <= 0:
		return ReminderState{Stage: reminderStageDue}
	case days <= lead:
		return ReminderState{Stage: reminderStageLead}
	default:
		return ReminderState{}
	}
}

// ReminderDue reports whether a reminder should fire for it at now under the
// global lead window (in calendar days; <= 0 disables reminders) and prior state.
func ReminderDue(it Item, lead int, now time.Time, state ReminderState) bool {
	if lead <= 0 {
		return false
	}
	nextUTC, ok := reminderEligible(it)
	if !ok {
		return false
	}
	if until := state.Until(); !until.IsZero() {
		return !now.Before(until)
	}
	days := calendarDaysUntil(nextUTC, now)
	if days <= 0 {
		return state.Stage != reminderStageDue
	}
	if days <= lead {
		return state.Stage != reminderStageLead && state.Stage != reminderStageDue
	}
	return false
}

func reminderEligible(it Item) (time.Time, bool) {
	status := strings.ToLower(strings.TrimSpace(it.Status))
	cycle := strings.ToLower(strings.TrimSpace(it.Cycle))
	switch status {
	case "active":
		if annualFactor(cycle) == 0 {
			return time.Time{}, false
		}
	case "trial":
		if annualFactor(cycle) == 0 && cycle != "free" {
			return time.Time{}, false
		}
	default:
		return time.Time{}, false
	}
	return parseISODate(strings.TrimSpace(it.Next))
}

func calendarDaysUntil(nextUTC, now time.Time) int {
	ny, nm, nd := now.Date()
	todayUTC := time.Date(ny, nm, nd, 0, 0, 0, 0, time.UTC)
	return int((nextUTC.Unix() - todayUTC.Unix()) / 86400)
}
