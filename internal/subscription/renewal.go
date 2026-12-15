package subscription

import (
	"fmt"
	"strings"
	"time"
)

const maxISOYear = 9999

// Paid advances it by exactly one billing cycle from Next. It is valid only for
// active or trial subscriptions on paid cycles (weekly, monthly, quarterly,
// yearly) with a valid ISO Next date. A trial subscription becomes active.
//
// Weekly cycles add 7 days. Monthly, quarterly, and yearly cycles clamp to the
// target month's last day and preserve Anchor only when clamped.
func Paid(it Item) (Item, error) {
	status := strings.ToLower(strings.TrimSpace(it.Status))
	if status != "active" && status != "trial" {
		return Item{}, fmt.Errorf("cannot mark %q subscription as paid", it.Status)
	}
	cycle := strings.ToLower(strings.TrimSpace(it.Cycle))
	if annualFactor(cycle) == 0 {
		return Item{}, fmt.Errorf("cannot advance %q cycle", it.Cycle)
	}
	if it.Anchor < 0 || it.Anchor > 31 {
		return Item{}, fmt.Errorf("invalid anchor day %d", it.Anchor)
	}
	nextDate, ok := parseISODate(strings.TrimSpace(it.Next))
	if !ok {
		return Item{}, fmt.Errorf("invalid next date %q", it.Next)
	}

	var advanced time.Time
	var anchor int
	if cycle == "weekly" {
		advanced = nextDate.AddDate(0, 0, 7)
	} else {
		var addMonths int
		switch cycle {
		case "monthly":
			addMonths = 1
		case "quarterly":
			addMonths = 3
		case "yearly":
			addMonths = 12
		}
		year, month, day := nextDate.Date()
		last := time.Date(year, month+time.Month(addMonths)+1, 0, 0, 0, 0, 0, time.UTC)
		wantDay := day
		if it.Anchor > 0 {
			wantDay = it.Anchor
		}
		if wantDay > last.Day() {
			anchor = wantDay
		}
		advanced = time.Date(last.Year(), last.Month(), min(wantDay, last.Day()), 0, 0, 0, 0, time.UTC)
	}
	if advanced.Year() > maxISOYear {
		return Item{}, fmt.Errorf("next date overflows year %d", maxISOYear)
	}

	out := it
	out.Cycle = cycle
	out.Status = "active"
	_, hour, minute, timed, _ := SplitClock(it.Next)
	out.Next = advanced.Format(time.DateOnly) + FormatClock(hour, minute, timed)
	out.Anchor = anchor
	out.Countdown = ""
	out.Days = 0
	out.At = time.Time{}
	return out, nil
}
