package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const peakHoursSample = "```peak-hours\n" +
	"Mon-Fri UTC: 01:00-04:00, 06:00-10:00\n" +
	"Off-peak: 50%\n" +
	"Holidays: CN\n```"

type peakWindow struct{ start, end time.Duration }

type peakSchedule struct {
	title   string         // optional name, such as the service it prices
	zone    *time.Location // fixed offset the windows and days are written in
	windows []peakWindow
	percent int
	china   bool
}

func peakTime(value string) (time.Duration, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(value))
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, err
}

// offsetLabel names a UTC offset in seconds, e.g. "UTC", "UTC+8", "UTC-3:30".
func offsetLabel(offset int) string {
	if offset == 0 {
		return "UTC"
	}
	sign := "+"
	if offset < 0 {
		sign, offset = "-", -offset
	}
	label := fmt.Sprintf("UTC%s%d", sign, offset/3600)
	if m := offset % 3600 / 60; m != 0 {
		label += fmt.Sprintf(":%02d", m)
	}
	return label
}

func digits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// parsePeakZone accepts UTC or GMT with an optional fixed offset such as
// UTC+8, GMT+7, UTC-05:00 or UTC+5:30. Abbreviations like EST are ambiguous
// and rejected.
func parsePeakZone(value string) (*time.Location, bool) {
	value = strings.ToUpper(strings.ReplaceAll(value, " ", ""))
	rest, ok := strings.CutPrefix(value, "UTC")
	if !ok {
		rest, ok = strings.CutPrefix(value, "GMT")
	}
	if !ok {
		return nil, false
	}
	if rest == "" {
		return time.UTC, true
	}
	sign := 1
	switch rest[0] {
	case '+':
	case '-':
		sign = -1
	default:
		return nil, false
	}
	h, m, hasMinutes := strings.Cut(rest[1:], ":")
	if !digits(h) || len(h) > 2 || hasMinutes && (!digits(m) || len(m) != 2) {
		return nil, false
	}
	hours, _ := strconv.Atoi(h)
	minutes := 0
	if hasMinutes {
		minutes, _ = strconv.Atoi(m)
	}
	offset := sign * (hours*3600 + minutes*60)
	if minutes%15 != 0 || offset < -12*3600 || offset > 14*3600 {
		return nil, false
	}
	if offset == 0 {
		return time.UTC, true
	}
	return time.FixedZone(offsetLabel(offset), offset), true
}

// Leave incomplete or ambiguous schedules as editable code. Never show
// a rate derived from only the parts of a schedule we could understand.
func parsePeakHours(src string) (peakSchedule, bool) {
	var schedule peakSchedule
	fields := make(map[string]string)
	for line := range strings.Lines(src) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		key = strings.ToLower(strings.TrimSpace(key))
		if _, duplicate := fields[key]; !ok || duplicate {
			return peakSchedule{}, false
		}
		fields[key] = strings.TrimSpace(value)
	}
	if title, ok := fields["title"]; ok {
		schedule.title = title
		delete(fields, "title")
	}
	if len(fields) != 3 {
		return peakSchedule{}, false
	}
	var spans string
	for key, value := range fields {
		if zone, ok := strings.CutPrefix(key, "mon-fri "); ok {
			if schedule.zone, ok = parsePeakZone(zone); !ok {
				return peakSchedule{}, false
			}
			spans = value
		}
	}
	if schedule.zone == nil {
		return peakSchedule{}, false
	}
	switch strings.ToLower(fields["holidays"]) {
	case "cn":
		schedule.china = true
	case "none":
	default:
		return peakSchedule{}, false
	}
	number, ok := strings.CutSuffix(fields["off-peak"], "%")
	percent, err := strconv.Atoi(number)
	if !ok || err != nil || percent < 0 || percent > 100 {
		return peakSchedule{}, false
	}
	schedule.percent = percent
	for span := range strings.SplitSeq(spans, ",") {
		left, right, ok := strings.Cut(span, "-")
		start, err1 := peakTime(left)
		end, err2 := peakTime(right)
		if !ok || err1 != nil || err2 != nil || start >= end {
			return peakSchedule{}, false
		}
		if n := len(schedule.windows); n > 0 && start <= schedule.windows[n-1].end {
			return peakSchedule{}, false
		}
		schedule.windows = append(schedule.windows, peakWindow{start, end})
	}
	return schedule, true
}

// State Council holiday breaks, inclusive month/day pairs (see docs/peak-hours.md).
// Weekend make-up workdays are still off-peak.
var chinaHolidays = map[int][][2]int{
	2026: {{101, 103}, {215, 223}, {404, 406}, {501, 505}, {619, 621}, {925, 927}, {1001, 1007}},
	2027: {{101, 103}, {205, 213}, {403, 405}, {501, 505}, {609, 609}, {915, 915}, {1001, 1007}},
}

type peakDay int

const (
	weekday peakDay = iota
	weekend
	chinaHoliday
	holidayUnknown
)

// midnight is the start of t's calendar day in the schedule's zone.
func (s peakSchedule) midnight(t time.Time) time.Time {
	t = t.In(s.zone)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, s.zone)
}

// day classifies t's calendar day in the schedule's zone.
func (s peakSchedule) day(t time.Time) peakDay {
	t = t.In(s.zone)
	if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		return weekend
	}
	if s.china {
		breaks, ok := chinaHolidays[t.Year()]
		if !ok {
			return holidayUnknown
		}
		date := int(t.Month())*100 + t.Day()
		for _, b := range breaks {
			if b[0] <= date && date <= b[1] {
				return chinaHoliday
			}
		}
	}
	return weekday
}

// status finds the active window and the next boundary. Stop before an
// unverified holiday calendar instead of promising a future peak rate.
func (s peakSchedule) status(now time.Time) (peak bool, next time.Time) {
	if len(s.windows) == 0 {
		return false, time.Time{}
	}
	for date := s.midnight(now); ; date = date.AddDate(0, 0, 1) {
		switch s.day(date) {
		case weekend, chinaHoliday:
			continue
		case holidayUnknown:
			return false, time.Time{}
		}
		for _, w := range s.windows {
			if now.Before(date.Add(w.start)) {
				return false, date.Add(w.start)
			}
			if now.Before(date.Add(w.end)) {
				return true, date.Add(w.end)
			}
		}
	}
}

// peaks lists the peak intervals that overlap [from, to), clipped to it.
// ok is false when one of them falls on a day without a holiday calendar.
func (s peakSchedule) peaks(from, to time.Time) (spans [][2]time.Time, ok bool) {
	for date := s.midnight(from); date.Before(to); date = date.AddDate(0, 0, 1) {
		kind := s.day(date)
		for _, w := range s.windows {
			start, end := date.Add(w.start), date.Add(w.end)
			if !start.Before(to) || !end.After(from) || kind == weekend || kind == chinaHoliday {
				continue
			}
			if kind == holidayUnknown {
				return nil, false
			}
			if start.Before(from) {
				start = from
			}
			if end.After(to) {
				end = to
			}
			spans = append(spans, [2]time.Time{start, end})
		}
	}
	return spans, true
}
