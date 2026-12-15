package app

import (
	"fmt"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// peakLocal is the zone the card shows times in; tests replace it.
var peakLocal = time.Local

var peakIcons = sync.OnceValue(func() (ic struct{ more, less *ui.SVG }) {
	svg := func(d string) *ui.SVG {
		return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><path d="` + d +
			`" fill="none" stroke="#000" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	}
	ic.more = svg("M4 6l4 4 4-4")
	ic.less = svg("M4 10l4-4 4 4")
	return
})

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

// peakUntil says when the current rate ends, e.g. "until 08:00 · 16m" or
// "until Mon 01:00 · 2d 17h".
func peakUntil(now, next time.Time) string {
	minutes := int(next.Sub(now.Truncate(time.Minute)) / time.Minute)
	when, wait := next.Format("15:04"), fmt.Sprintf("%dm", minutes)
	switch {
	case minutes >= 24*60:
		wait = fmt.Sprintf("%dd %dh", minutes/1440, minutes/60%24)
	case minutes >= 60:
		wait = fmt.Sprintf("%dh %02dm", minutes/60, minutes%60)
	}
	if now.Format(time.DateOnly) != next.Format(time.DateOnly) {
		when = next.Format("Mon 15:04")
		if next.Sub(now) >= 6*24*time.Hour {
			when = next.Format("Jan 2 15:04")
		}
	}
	return "until " + when + " · " + wait
}

// peakHoursHeight guesses the card's height until it is measured.
func peakHoursHeight(size float32, details, title bool) float32 {
	h := 4.5 * size
	if details {
		h = 9.5 * size
	}
	if title {
		h += 2 * size
	}
	return h
}

// peakHoursCard shows the current rate, how long it lasts and a bar for the
// local day. The schedule and its terms show only with details, which
// toggle changes; toggle may be nil.
func peakHoursCard(schedule peakSchedule, now time.Time, size float32, details bool, toggle func()) {
	now = now.In(peakLocal)
	peak, next := schedule.status(now)
	rate, color := fmt.Sprintf("Off-peak %d%%", schedule.percent), s.Palette.Success
	if peak {
		rate, color = "Peak 100%", s.Palette.Warning
	} else if schedule.day(now) == holidayUnknown {
		rate, color = "Rate unverified", s.Palette.TextMuted
	}
	until := "holiday calendar unavailable"
	if !next.IsZero() {
		until = peakUntil(now, next.In(peakLocal))
	}
	// The local day, which may cover parts of two schedule days.
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, peakLocal)
	dayEnd := dayStart.AddDate(0, 0, 1)
	spans, known := schedule.peaks(dayStart, dayEnd)
	small := max(size-1.5, 10.5)
	muted := []s.Attr{s.FontSize(small), s.TextColor(s.Palette.TextMuted)}

	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(7),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8)).Children(func() {
		button := func() {
			if toggle == nil {
				return
			}
			label, icon := "Show schedule", peakIcons().more
			if details {
				label, icon = "Hide schedule", peakIcons().less
			}
			ui.ButtonBase().KeepFocus().Label(label).Tooltip(label).
				Style(s.Width(22), s.Height(20), s.Radius(5), s.Align(s.Center), s.Justify(s.Center),
					s.Cursor(s.CursorPointer), s.NoShrink(true), s.Hover(s.Background(s.Palette.SurfaceHover))).
				OnClick(toggle).
				Children(func() {
					ui.Icon(icon).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
				})
		}
		// With a title, it heads the card beside the arrow; the rate goes below.
		if schedule.title != "" {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Margin(0, 0, -2, 0)).Children(func() {
				ui.Text(schedule.title).Style(s.FontWeight(s.Semibold), s.FontSize(max(size, 12)), s.TextColor(s.Palette.Text),
					s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
				button()
			})
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Padding(2, 7), s.Radius(5), s.NoShrink(true),
				s.Background(color.Alpha(0.13))).Children(func() {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(color))
				ui.Text(rate).Style(s.FontWeight(s.Semibold), s.FontSize(max(size-0.5, 11)), s.TextColor(color), s.SingleLine(true))
			})
			ui.Text(until).Style(append(muted, s.Grow(1), s.Shrink(1), s.MinWidth(0),
				s.SingleLine(true), s.Ellipsis("…"))...)
			if schedule.title == "" {
				button()
			}
		})
		if known {
			peakTimeline(spans, now, dayStart, dayEnd, details)
		}
		if !details {
			return
		}
		_, localOffset := now.Zone()
		_, scheduleOffset := now.In(schedule.zone).Zone()
		shift := time.Duration(localOffset-scheduleOffset) * time.Second
		ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
			ui.Text("Peak "+peakRanges(schedule.windows, shift)+" ("+zoneOf(now)+")").Style(s.FontSize(small), s.TextColor(s.Palette.Text))
			if shift != 0 {
				ui.Text("Schedule Mon–Fri " + peakRanges(schedule.windows, 0) + " (" + schedule.zone.String() + ")").Style(muted...)
			}
			terms := "Weekends"
			if schedule.china {
				terms += " and CN holidays"
			}
			ui.Textf("%s · %d%% price", terms, schedule.percent).Style(muted...)
		})
	})
}

// peakTimeline draws the local day with its peak spans and the current
// time, with hour marks when labels is true.
func peakTimeline(spans [][2]time.Time, now, dayStart, dayEnd time.Time, labels bool) {
	length := float32(dayEnd.Sub(dayStart))
	ui.Box().Style(s.Width(s.Fill), s.Height(10)).Draw(func(p *ui.Painter, r ui.Rect) {
		x := func(t time.Time) float32 {
			return r.X + r.W*float32(t.Sub(dayStart))/length
		}
		p.Fill(ui.Rect{X: r.X, Y: r.Y + 2, W: r.W, H: 6}, s.Palette.Success.Alpha(0.3), 3)
		for _, span := range spans {
			p.Fill(ui.Rect{X: x(span[0]), Y: r.Y + 2, W: x(span[1]) - x(span[0]), H: 6}, s.Palette.Warning, 3)
		}
		at := x(now)
		p.Line(at, r.Y, at, r.Y+r.H, 2, s.Palette.Text)
	})
	if !labels {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Margin(-4, 0, 0, 0)).Children(func() {
		for _, label := range []string{"00", "06", "12", "18", "24"} {
			ui.Text(label).Style(s.FontSize(9.5), s.TextColor(s.Palette.TextMuted))
		}
	})
}
