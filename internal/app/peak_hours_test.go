package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

func TestPeakHoursBoundaries(t *testing.T) {
	schedule, ok := parsePeakHours(strings.TrimSuffix(strings.TrimPrefix(peakHoursSample, "```peak-hours\n"), "```"))
	if !ok || schedule.percent != 50 || !schedule.china {
		t.Fatalf("bad sample: %+v", schedule)
	}
	for _, tc := range []struct {
		now  string
		peak bool
		next string
	}{
		{"2026-12-15 00:59", false, "2026-12-15 01:00"},
		{"2026-12-15 01:00", true, "2026-12-15 04:00"},
		{"2026-12-15 04:00", false, "2026-12-15 06:00"},
		{"2026-12-15 06:00", true, "2026-12-15 10:00"},
		{"2026-12-15 10:00", false, "2026-12-16 01:00"},
		{"2026-12-18 10:00", false, "2026-12-21 01:00"},
		{"2026-02-14 03:00", false, "2026-02-24 01:00"}, // make-up Saturday
		{"2026-10-06 08:00", false, "2026-10-08 01:00"},
		{"2026-12-31 11:00", false, "2027-01-04 01:00"},
		{"2027-02-05 01:00", false, "2027-02-15 01:00"},
		{"2027-06-09 06:15", false, "2027-06-10 01:00"},
		{"2027-12-31 10:00", false, ""},
		{"2028-02-03 01:30", false, ""},
	} {
		const layout = "2006-01-02 15:04"
		now, err := time.Parse(layout, tc.now)
		if err != nil {
			t.Fatal(err)
		}
		peak, next := schedule.status(now.In(time.FixedZone("West", -8*3600)))
		if peak != tc.peak || next.IsZero() != (tc.next == "") || !next.IsZero() && next.Format(layout) != tc.next {
			t.Errorf("%s: got peak=%v next=%v, want %v %s", tc.now, peak, next, tc.peak, tc.next)
		}
	}
}

func TestParsePeakHours(t *testing.T) {
	const src = "Mon-Fri UTC: 01:30 - 03:45\nOff-peak: 25%\nHolidays: none"
	schedule, ok := parsePeakHours(src)
	if !ok || schedule.percent != 25 || schedule.china {
		t.Fatalf("custom schedule: %+v", schedule)
	}
	now := time.Date(2026, 10, 1, 2, 0, 0, 0, time.UTC)
	if peak, next := schedule.status(now); !peak || next.Sub(now) != 105*time.Minute {
		t.Fatalf("custom window: %v %v", peak, next)
	}
	for _, bad := range []string{
		"", src + "\nHolidays: CN", src + "\nExtra: ignored",
		strings.Replace(src, "25%", "101%", 1),
		strings.Replace(src, "none", "unknown", 1),
		strings.Replace(src, "UTC", "EST", 1),
		strings.Replace(src, "UTC", "UTC+15", 1),
		strings.Replace(src, "UTC", "UTC+5:20", 1),
		strings.Replace(src, "UTC", "UTC++5", 1),
		strings.Replace(src, "Mon-Fri UTC", "Mon-Fri", 1),
		src + "\nMon-Fri UTC+8: 01:00-02:00",
		strings.Replace(src, "03:45", "03:60", 1),
		strings.Replace(src, "03:45", "00:45", 1),
		strings.Replace(src, "03:45", "03:45, 03:00-06:00", 1),
	} {
		if _, ok := parsePeakHours(bad); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestPeakHoursTitle(t *testing.T) {
	const src = "Title: DeepSeek API\nMon-Fri UTC: 01:00-04:00\nOff-peak: 50%\nHolidays: none"
	schedule, ok := parsePeakHours(src)
	if !ok || schedule.title != "DeepSeek API" {
		t.Fatalf("title: %+v", schedule)
	}
	if schedule, ok := parsePeakHours(strings.Replace(src, "DeepSeek API", "Chat: v3", 1)); !ok || schedule.title != "Chat: v3" {
		t.Fatalf("title with a colon: %+v", schedule)
	}
	if _, ok := parsePeakHours(src + "\ntitle: Other"); ok {
		t.Error("accepted two titles")
	}
	if _, ok := parsePeakHours("Title: Only\nOff-peak: 50%\nHolidays: none"); ok {
		t.Error("accepted a title in place of the schedule")
	}
	defer func(old *time.Location) { peakLocal = old }(peakLocal)
	peakLocal = time.UTC
	n := testNote(t, filepath.Join(t.TempDir(), "rates.md"), "\n```peak-hours\n"+src+"\n```\n\n")
	w := newGroup(nil).newWorkspace().noteWith(n)
	tt := ui.NewTesterWith(w.view, 340, 300, ui.TesterOptions{Now: time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC)})
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	for _, want := range []string{"DeepSeek API", "Peak 100%", "until 04:00 · 2h 00m"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Show schedule"); err != nil {
		t.Fatal(err)
	}
}

func TestParsePeakZone(t *testing.T) {
	for in, want := range map[string]int{
		"UTC": 0, "gmt": 0, "UTC+8": 8 * 3600, "GMT+7": 7 * 3600, "UTC-05:00": -5 * 3600,
		"utc + 5:30": 5*3600 + 1800, "UTC+14": 14 * 3600, "UTC-12": -12 * 3600, "UTC+0": 0,
	} {
		zone, ok := parsePeakZone(in)
		if !ok {
			t.Errorf("%s rejected", in)
			continue
		}
		if _, offset := time.Now().In(zone).Zone(); offset != want {
			t.Errorf("%s: offset %d, want %d", in, offset, want)
		}
	}
}

func TestPeakHoursInOtherZones(t *testing.T) {
	// Schedule written in China time, viewed from GMT+7 (Vietnam, Thailand).
	schedule, ok := parsePeakHours("Mon-Fri UTC+8: 01:00-04:00, 06:00-10:00\nOff-peak: 50%\nHolidays: CN")
	if !ok || schedule.zone.String() != "UTC+8" {
		t.Fatalf("parse: %+v", schedule)
	}
	local := time.FixedZone("Local", 7*3600)
	now := time.Date(2026, 12, 15, 7, 37, 0, 0, local) // Tue 00:37 UTC
	peak, next := schedule.status(now)
	if !peak || !next.Equal(time.Date(2026, 12, 15, 9, 0, 0, 0, local)) {
		t.Fatalf("got peak=%v next=%v", peak, next.In(local))
	}
	// Weekdays and holidays follow the schedule's zone, not UTC.
	if peak, _ := schedule.status(time.Date(2026, 12, 13, 17, 30, 0, 0, time.UTC)); !peak {
		t.Error("Mon 01:30 UTC+8 should be peak although it is Sunday in UTC")
	}
	if peak, _ := schedule.status(time.Date(2026, 12, 18, 18, 30, 0, 0, time.UTC)); peak {
		t.Error("Sat 02:30 UTC+8 should be off-peak although it is Friday in UTC")
	}
	if peak, _ := schedule.status(time.Date(2026, 10, 1, 2, 0, 0, 0, time.UTC)); peak {
		t.Error("National Day in UTC+8 should be off-peak")
	}
	if peak, _ := schedule.status(time.Date(2026, 9, 30, 17, 0, 0, 0, time.UTC)); peak {
		t.Error("Oct 1 01:00 UTC+8 is a holiday although Sept 30 in UTC")
	}
	day := time.Date(2026, 12, 15, 0, 0, 0, 0, local)
	spans, ok := schedule.peaks(day, day.AddDate(0, 0, 1))
	var got []string
	for _, span := range spans {
		got = append(got, span[0].In(local).Format("15:04")+"-"+span[1].In(local).Format("15:04"))
	}
	if !ok || strings.Join(got, " ") != "00:00-03:00 05:00-09:00" {
		t.Fatalf("local spans: %v %v", ok, got)
	}
	// A local day that crosses schedule midnight: UTC-5 viewer, UTC+8 schedule.
	west := time.FixedZone("West", -5*3600)
	day = time.Date(2026, 12, 15, 0, 0, 0, 0, west)
	spans, _ = schedule.peaks(day, day.AddDate(0, 0, 1))
	got = nil
	for _, span := range spans {
		got = append(got, span[0].In(west).Format("15:04")+"-"+span[1].In(west).Format("15:04"))
	}
	if strings.Join(got, " ") != "12:00-15:00 17:00-21:00" {
		t.Fatalf("west spans: %v", got)
	}
}

func TestPeakHoursLocalCard(t *testing.T) {
	defer func(old *time.Location) { peakLocal = old }(peakLocal)
	peakLocal = time.FixedZone("ICT", 7*3600)
	src := strings.Replace(peakHoursSample, "UTC", "UTC+8", 1)
	n := testNote(t, filepath.Join(t.TempDir(), "rates.md"), "# Rates\n\n"+src+"\n\n")
	w := newGroup(nil).newWorkspace().noteWith(n)
	tt := ui.NewTesterWith(w.view, 340, 340, ui.TesterOptions{
		Now: time.Date(2026, 12, 15, 0, 37, 0, 0, time.UTC),
	})
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	has := func(want string) bool {
		t.Helper()
		return tt.HasText(want)
	}
	if !has("Peak 100%") || !has("until 09:00 · 1h 23m") || has("Schedule") {
		t.Fatalf("compact card: %q", tt.Texts())
	}
	if err := tt.Click("Show schedule"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	for _, want := range []string{"Peak 00:00–03:00 · 05:00–09:00 (UTC+7)",
		"Schedule Mon–Fri 01:00–04:00 · 06:00–10:00 (UTC+8)", "Weekends and CN holidays · 50% price"} {
		if !has(want) {
			t.Errorf("missing %q in %q", want, tt.Texts())
		}
	}
	if len(n.code.Blocks()) != 1 || n.edited {
		t.Fatal("toggling details revealed or changed the source")
	}
	if err := tt.Click("Hide schedule"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if has("Schedule Mon–Fri") {
		t.Fatal("details still shown")
	}
}

func TestPeakUntil(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 30, 0, time.UTC) // Friday
	for next, want := range map[time.Time]string{
		now.Add(16 * time.Minute):                     "until 10:16 · 16m",
		now.Add(2 * time.Hour):                        "until 12:00 · 2h 00m",
		time.Date(2026, 12, 21, 1, 0, 0, 0, time.UTC): "until Mon 01:00 · 2d 15h",
		time.Date(2027, 1, 4, 1, 0, 0, 0, time.UTC):   "until Jan 4 01:00 · 16d 15h",
	} {
		if got := peakUntil(now, next); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestPeakHoursLivePreview(t *testing.T) {
	defer func(old *time.Location) { peakLocal = old }(peakLocal)
	peakLocal = time.UTC
	n := testNote(t, filepath.Join(t.TempDir(), "rates.md"), "# Rates\n\n"+peakHoursSample+"\n\n")
	w := newGroup(nil).newWorkspace().noteWith(n)
	tt := ui.NewTesterWith(w.view, 340, 340, ui.TesterOptions{
		Now: time.Date(2026, 12, 15, 3, 59, 59, 0, time.UTC),
	})
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	check := func(want string) {
		t.Helper()
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %q", want, tt.Texts())
		}
	}
	check("Peak 100%")
	check("until 04:00 · 1m")
	tt.Advance(2 * time.Second)
	tt.Frame()
	check("Off-peak 50%")
	check("until 06:00 · 2h 00m")
	if badge, ok := tt.Find("Off-peak 50%"); !ok || badge.W < 50 || badge.H > 40 {
		t.Fatalf("rate badge did not fit the sticky note: %+v", badge)
	}
	if path := os.Getenv("NOTEPAD_PEAK_SNAPSHOT"); path != "" {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	before := tt.Timers()
	r, ok := tt.Find("Peak hours")
	if !ok {
		t.Fatal("missing block")
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	tt.Frame()
	if len(n.code.Blocks()) != 0 || n.code.Selection().Head != len("# Rates\n\n") || tt.Timers() >= before {
		t.Fatalf("source not revealed or timer still active: %v, %d -> %d", n.code.Selection(), before, tt.Timers())
	}
	tt.Advance(2 * time.Hour)
	n.code.Select(0, 0)
	n.code.Refresh()
	tt.Frame()
	tt.Frame()
	check("Peak 100%")
	if n.edited || n.code.Buffer.String() != "# Rates\n\n"+peakHoursSample+"\n\n" {
		t.Fatal("clock changed Markdown")
	}
}

func TestInsertPeakHours(t *testing.T) {
	n := newNote("", untitledFile(), textfile.Stamp{})
	w := newGroup(nil).newWorkspace()
	w.add(n, false)
	tt := ui.NewTester(w.view, 900, 520)
	defer tt.Close()
	tt.Frame()
	runPalette(t, tt, "insert peak hours")
	tt.Frame()
	if !n.liveOn() || n.code.Buffer.String() != "\n"+peakHoursSample+"\n\n" || len(n.code.Blocks()) != 1 {
		t.Fatalf("insert failed: %q %q", n.code.Buffer.String(), tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if n.code.Buffer.String() != "" || len(n.code.Blocks()) != 0 {
		t.Fatal("undo did not remove schedule")
	}
}
