package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// peakLocal is the zone the card shows times in; tests replace it.
var peakLocal = time.Local

func zoneOf(t time.Time) string {
	_, offset := t.Zone()
	return offsetLabel(offset)
}

func clock(d time.Duration) string {
	d = (d%(24*time.Hour) + 24*time.Hour) % (24 * time.Hour)
	return fmt.Sprintf("%02d:%02d", int(d/time.Hour), int(d%time.Hour/time.Minute))
}

// peakRanges formats the windows shifted by shift, e.g. "08:00–11:00 · 13:00–17:00".
func peakRanges(windows []peakWindow, shift time.Duration) string {
	var times []string
	for _, w := range windows {
		times = append(times, clock(w.start+shift)+"–"+clock(w.end+shift))
	}
	return strings.Join(times, " · ")
}

func peakHoursCard(schedule peakSchedule, now time.Time, size float32) {
	now = now.In(peakLocal)
	today := schedule.day(now)
	peak, next := schedule.status(now)
	rate, color := fmt.Sprintf("Off-peak · %d%%", schedule.percent), s.Palette.Success
	nextRate := "Peak"
	if peak {
		rate, color = "Peak · 100%", s.Palette.Warning
		nextRate = "Off-peak"
	} else if today == holidayUnknown {
		rate, color = "Rate unverified", s.Palette.TextMuted
	}
	change := "Chinese holiday calendar unavailable"
	if !next.IsZero() {
		next = next.In(peakLocal)
		minutes := int(next.Sub(now.Truncate(time.Minute)) / time.Minute)
		wait := fmt.Sprintf("%dm", minutes)
		if minutes >= 24*60 {
			wait = fmt.Sprintf("%dd %dh %02dm", minutes/1440, minutes/60%24, minutes%60)
		} else if minutes >= 60 {
			wait = fmt.Sprintf("%dh %02dm", minutes/60, minutes%60)
		}
		when := next.Format("15:04")
		if now.Format(time.DateOnly) != next.Format(time.DateOnly) {
			when = next.Format("Jan 2 15:04")
		}
		change = fmt.Sprintf("%s at %s local · in %s", nextRate, when, wait)
	}
	// The local day, which may cover parts of two schedule days.
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, peakLocal)
	dayEnd := dayStart.AddDate(0, 0, 1)
	spans, known := schedule.peaks(dayStart, dayEnd)
	_, localOffset := now.Zone()
	_, scheduleOffset := now.In(schedule.zone).Zone()
	shift := time.Duration(localOffset-scheduleOffset) * time.Second
	small := max(size-1, 11)
	ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(6),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
			ui.Text(rate).Style(s.FontWeight(s.Semibold), s.FontSize(size), s.TextColor(color),
				s.Background(color.Alpha(0.13)), s.Padding(3, 7), s.Radius(5))
			ui.Text(now.Format("Mon 15:04 ")+zoneOf(now)).Style(s.FontSize(small), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(change).Style(s.FontSize(size))
		if known {
			peakTimeline(spans, now, dayStart, dayEnd)
		}
		source := "Mon–Fri " + schedule.zone.String() + "  " + peakRanges(schedule.windows, 0)
		if shift == 0 {
			ui.Text("Peak "+source).Style(s.FontSize(small), s.TextColor(s.Palette.TextMuted))
		} else {
			ui.Text("Peak "+peakRanges(schedule.windows, shift)+" local").Style(s.FontSize(small), s.TextColor(s.Palette.TextMuted))
			ui.Text("Schedule "+source).Style(s.FontSize(small), s.TextColor(s.Palette.TextMuted))
		}
		terms := "Weekends"
		if schedule.china {
			terms += " and Chinese holidays"
		}
		ui.Textf("%s · %d%% of peak", terms, schedule.percent).Style(s.FontSize(small), s.TextColor(s.Palette.TextMuted))
	})
}

// peakTimeline draws the local day with its peak spans and the current time.
func peakTimeline(spans [][2]time.Time, now, dayStart, dayEnd time.Time) {
	length := float32(dayEnd.Sub(dayStart))
	ui.Box().Style(s.Width(s.Fill), s.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
		x := func(t time.Time) float32 {
			return r.X + r.W*float32(t.Sub(dayStart))/length
		}
		p.Fill(ui.Rect{X: r.X, Y: r.Y + 3, W: r.W, H: 8}, s.Palette.Success.Alpha(0.35), 3)
		for _, span := range spans {
			p.Fill(ui.Rect{X: x(span[0]), Y: r.Y + 3, W: x(span[1]) - x(span[0]), H: 8}, s.Palette.Warning, 2)
		}
		at := x(now)
		p.Line(at, r.Y, at, r.Y+r.H, 2, s.Palette.Text)
	})
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
		for _, label := range []string{"00", "06", "12", "18", "24"} {
			ui.Text(label).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		}
	})
}
