package subscription

import (
	"fmt"
	"strings"
	"time"
)

// SplitClock splits a date that may be followed by a 24-hour time, such as
// "2026-12-18 11:00", into the date and the hour and minute. A bare date
// has timed false.
func SplitClock(raw string) (date string, hour, minute int, timed, ok bool) {
	raw = strings.TrimSpace(raw)
	if len(raw) <= 10 {
		return raw, 0, 0, false, true
	}
	if raw[10] != ' ' {
		return "", 0, 0, false, false
	}
	clock, err := time.Parse("15:04", strings.TrimSpace(raw[10:]))
	if err != nil {
		return "", 0, 0, false, false
	}
	return raw[:10], clock.Hour(), clock.Minute(), true, true
}

// FormatClock is " HH:MM" for a timed value and "" otherwise.
func FormatClock(hour, minute int, timed bool) string {
	if !timed {
		return ""
	}
	return fmt.Sprintf(" %02d:%02d", hour, minute)
}

// Span writes a duration as days and hours, such as "2d 20h", or as hours
// and minutes under a day, such as "3h 05m" or "12m".
func Span(d time.Duration) string {
	d = d.Truncate(time.Minute)
	days, h, m := int(d/(24*time.Hour)), int(d/time.Hour)%24, int(d/time.Minute)%60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, h)
	case h > 0:
		return fmt.Sprintf("%dh %02dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

// nextAt reads a Next value: its calendar date as a UTC midnight, and the
// instant it falls due in loc (midnight for a bare date).
func nextAt(raw string, loc *time.Location) (date, at time.Time, timed, ok bool) {
	date, ok = parseISODate(raw)
	if !ok {
		return
	}
	_, h, m, timed, _ := SplitClock(raw)
	y, mo, d := date.Date()
	return date, time.Date(y, mo, d, h, m, 0, 0, loc), timed, true
}

// timedCountdown describes the time left before a timed date.
func timedCountdown(left time.Duration) string {
	switch {
	case left >= time.Minute:
		return "In " + Span(left)
	case left > -time.Minute:
		return "Due now"
	}
	return Span(-left) + " overdue"
}
