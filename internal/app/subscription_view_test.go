package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"notepad/internal/subscription"
	"notepad/internal/textfile"
)

func newSubTestEditor(t *testing.T, src string, w, h float32, now time.Time) (*note, *ui.Tester) {
	t.Helper()
	n := newNote("subs.md", textfile.File{Text: src, Encoding: textfile.DefaultEncoding, EOL: "lf"}, textfile.Stamp{})
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { n.body() })
	}, w, h, ui.TesterOptions{Now: now})
	t.Cleanup(tt.Close)
	tt.Frame()
	return n, tt
}

func TestSubscriptionLivePreviewPreservesMarkdown(t *testing.T) {
	const src = "# Notes\n\nKeep **bold** text:\n\n" +
		"| Item | Value |\n| --- | --- |\n| alpha | 1 |\n\n" +
		"<!-- subscriptions -->\n\n" +
		"| Name | Price | Currency | Cycle | Next | Status | URL | AutoRenew |\n" +
		"| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"| Hosting | 150000 | VND | monthly | 2027-01-14 | active | | yes |\n" +
		"| Music | 9.99 | USD | monthly | 2027-01-01 | active | https://music.example | yes |\n" +
		"| Storage | 120 | USD | yearly | 2027-01-03 | active | | no |\n" +
		"| Video | 12 | USD | monthly | 2027-01-04 | trial | | no |\n" +
		"| Cloud | 0 | USD | free | | paused | | no |\n\n" +
		"end\n"
	n, tt := newSubTestEditor(t, src, 900, 700, time.Date(2026, 12, 31, 10, 0, 0, 0, time.Local))
	n.code.Select(len(src), len(src))
	n.code.Refresh()
	tt.Frame()
	tt.Frame()

	blocks := n.code.Blocks()
	if len(blocks) != 2 || blocks[0].Label != "Table" || blocks[1].Label != "Subscriptions" {
		t.Fatalf("blocks = %+v, want [Table, Subscriptions]", blocks)
	}
	hidden := map[string]bool{}
	for _, r := range n.code.Replacements() {
		if r.Text == "" && r.Content == nil {
			hidden[src[r.Start:r.End]] = true
		}
	}
	if !hidden["# "] || !hidden["**"] {
		t.Errorf("other Markdown marks were not preserved")
	}

	joined := strings.Join(tt.Texts(), " ")
	for _, want := range []string{
		"3 active · 1 trial",
		"USD", "19.99/mo", "239.88/yr",
		"VND", "150,000/mo", "1,800,000/yr",
		"2 due within 3 days",
		"Name", "Cost", "Next", "Countdown", "Status",
		"9.99 USD/mo", "120.00 USD/yr", "150,000 VND/mo", "Free",
		"Auto", "Active", "Trial", "Paused", "alpha",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %q", want, joined)
		}
	}
	if strings.Index(joined, "Music") > strings.Index(joined, "Hosting") {
		t.Errorf("expected sorted order with Music before Hosting")
	}
	r1, ok1 := tt.Find("2027-01-01")
	r2, ok2 := tt.Find("2027-01-03")
	if !ok1 || !ok2 || r1.X != r2.X {
		t.Errorf("dashboard Next column misaligned: %+v vs %+v", r1, r2)
	}

	onTimers := tt.Timers()
	n.togglePreview()
	tt.Frame()
	if len(n.code.Blocks()) != 0 || len(n.code.Replacements()) != 0 {
		t.Errorf("preview marks remained after toggle off")
	}
	if offTimers := tt.Timers(); onTimers != offTimers+1 {
		t.Errorf("timers on=%d off=%d, want +1", onTimers, offTimers)
	}
}

func TestSubscriptionClickAndCaretRevealSource(t *testing.T) {
	const src = "top\n\n<!-- subscriptions -->\n\n" +
		"| Name | Price | Currency | Cycle | Next | Status |\n" +
		"| --- | --- | --- | --- | --- | --- |\n" +
		"| Music | 9.99 | USD | monthly | 2027-01-01 | active |\n\nend"
	n, tt := newSubTestEditor(t, src, 600, 400, time.Date(2026, 12, 31, 10, 0, 0, 0, time.Local))
	n.code.Select(0, 0)
	n.code.Refresh()
	tt.Frame()
	tt.Frame()

	r, ok := tt.Find("Subscriptions")
	if !ok {
		t.Fatalf("Subscriptions block not found: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	tt.Frame()

	if got, want := n.code.Selection().Head, strings.Index(src, "<!-- subscriptions -->"); got != want {
		t.Errorf("caret after click = %d, want %d", got, want)
	}
	if len(n.code.Blocks()) != 0 || len(n.code.Replacements()) != 0 {
		t.Errorf("source not revealed after click")
	}

	// Caret on blank line or table row must keep source visible (no Table fallback).
	for _, off := range []int{n.code.Buffer.Offset(editor.Pos{Line: 3}), strings.Index(src, "| Music")} {
		n.code.Select(off, off)
		n.code.Refresh()
		tt.Frame()
		if len(n.code.Blocks()) != 0 {
			t.Errorf("caret at %d rendered blocks: %+v", off, n.code.Blocks())
		}
	}

	// Moving caret outside restores the tracker.
	n.code.Select(len(src), len(src))
	n.code.Refresh()
	tt.Frame()
	if len(n.code.Blocks()) != 1 || n.code.Blocks()[0].Label != "Subscriptions" {
		t.Errorf("tracker did not return: %+v", n.code.Blocks())
	}
}

func TestSubscriptionInteractiveMenusAndNoBubbling(t *testing.T) {
	rep := subscription.Report{
		Items: []subscription.Item{
			{Row: 1, Name: "Music", Price: "9.99", Currency: "USD", Cycle: "monthly", Next: "2027-01-01", Status: "active", Countdown: "Tomorrow", Days: 1, URL: "https://music.example", AutoRenew: true, Anchor: 1},
			{Row: 2, Name: "TrialSvc", Price: "12.00", Currency: "USD", Cycle: "monthly", Next: "2027-01-03", Status: "trial", Countdown: "In 3 days", Days: 3},
			{Row: 3, Name: "FreeSvc", Price: "0.00", Currency: "USD", Cycle: "free", Next: "", Status: "active"},
			{Row: 4, Name: "PausedSvc", Price: "5.00", Currency: "USD", Cycle: "monthly", Next: "2026-12-01", Status: "paused", Countdown: "30 days overdue", Days: -30},
			{Row: 5, Name: "OldSvc", Price: "8.00", Currency: "USD", Cycle: "monthly", Next: "2026-11-01", Status: "cancelled", Countdown: "60 days overdue", Days: -60},
		},
		Totals: []subscription.Total{{Currency: "USD", Monthly: "9.99", Yearly: "119.88"}},
	}
	type call struct {
		action string
		item   subscription.Item
	}
	var calls []call
	bgClicks := 0

	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Padding(4)).OnClick(func() { bgClicks++ }).Children(func() {
			subscriptionView(rep, 13, 760, func(action string, it subscription.Item) {
				calls = append(calls, call{action, it})
			}, subscriptionReminders{}, nil)
		})
	}, 800, 420)
	defer tt.Close()
	tt.Frame()

	// Paused and cancelled rows suppress their countdown pills even when dated.
	joined := strings.Join(tt.Texts(), " ")
	if strings.Contains(joined, "30 days overdue") || strings.Contains(joined, "60 days overdue") {
		t.Errorf("inactive rows rendered countdown pills: %q", joined)
	}

	// Add and insights buttons invoke their actions with zero item and do not bubble.
	if err := tt.Click("Subscription insights"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0].action != "insights" || calls[0].item != (subscription.Item{}) {
		t.Fatalf("after insights click: calls = %+v", calls)
	}
	if err := tt.Click("Add subscription"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[1].action != "add" || calls[1].item != (subscription.Item{}) {
		t.Fatalf("after Add click: calls = %+v", calls)
	}
	if bgClicks != 0 {
		t.Fatalf("header button clicks bubbled to background: bgClicks=%d", bgClicks)
	}

	wantMenus := []struct {
		name  string
		items []string
		pick  string
		act   string
		row   int
	}{
		{"Music", []string{"Edit", "Mark as paid", "Manage subscription", "-", "Pause", "Cancel subscription", "-", "Delete"}, "Mark as paid", "paid", 1},
		{"TrialSvc", []string{"Edit", "Mark as paid", "-", "Cancel subscription", "-", "Delete"}, "Cancel subscription", "cancel", 2},
		{"FreeSvc", []string{"Edit", "-", "Pause", "Cancel subscription", "-", "Delete"}, "Pause", "pause", 3},
		{"PausedSvc", []string{"Edit", "-", "Resume", "Cancel subscription", "-", "Delete"}, "Resume", "resume", 4},
		{"OldSvc", []string{"Edit", "-", "Delete"}, "Delete", "delete", 5},
	}
	for _, tc := range wantMenus {
		if err := tt.Click("Actions for " + tc.name); err != nil {
			t.Fatalf("%s button: %v", tc.name, err)
		}
		if got := tt.Menu(); !slices.Equal(got, tc.items) {
			t.Errorf("%s menu = %q, want %q", tc.name, got, tc.items)
		}
		if err := tt.ChooseMenuItem(tc.pick); err != nil {
			t.Fatalf("%s choose %q: %v", tc.name, tc.pick, err)
		}
		last := calls[len(calls)-1]
		if last.action != tc.act || last.item.Row != tc.row {
			t.Errorf("%s action = %+v, want action=%q row=%d", tc.name, last, tc.act, tc.row)
		}
	}
	if bgClicks != 0 {
		t.Errorf("row menu clicks bubbled to background: bgClicks=%d", bgClicks)
	}

	// Right-click context menu on a row opens the same actions and does not bubble.
	if err := tt.RightClick("Music"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Menu(); !slices.Equal(got, wantMenus[0].items) {
		t.Errorf("context menu = %q, want %q", got, wantMenus[0].items)
	}
	if err := tt.ChooseMenuItem("Manage subscription"); err != nil {
		t.Fatal(err)
	}
	if last := calls[len(calls)-1]; last.action != "manage" || last.item.URL != "https://music.example" || !last.item.AutoRenew {
		t.Errorf("manage action = %+v", last)
	}
	if bgClicks != 0 {
		t.Errorf("context menu bubbled to background: bgClicks=%d", bgClicks)
	}

	// Clicking non-interactive background text still triggers background edit click.
	if err := tt.Click("Subscriptions"); err != nil {
		t.Fatal(err)
	}
	if bgClicks != 1 {
		t.Errorf("background click count = %d, want 1", bgClicks)
	}
}

func TestSubscriptionActionInLivePreview(t *testing.T) {
	const src = "top\n\n<!-- subscriptions -->\n\n" +
		"| Name | Price | Currency | Cycle | Next | Status | URL | AutoRenew |\n" +
		"| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"| Music | 9.99 | USD | monthly | 2027-01-01 | active | https://music.example | yes |\n\nend"
	n, tt := newSubTestEditor(t, src, 700, 420, time.Date(2026, 12, 31, 10, 0, 0, 0, time.Local))
	n.code.Select(0, 0)
	n.code.Refresh()
	tt.Frame()
	tt.Frame()

	// Right-click on the row name inside the mounted editor opens the row menu.
	r, ok := tt.Find("Music")
	if !ok {
		t.Fatalf("Music not found: %q", tt.Texts())
	}
	tt.RightClickAt(r.Center())
	tt.Frame()
	if !slices.Contains(tt.Menu(), "Manage subscription") || !slices.Contains(tt.Menu(), "Pause") {
		t.Fatalf("right-click at Music opened %q", tt.Menu())
	}
	if err := tt.ChooseMenuItem("Pause"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()

	if !strings.Contains(n.code.Buffer.String(), "| paused |") {
		t.Fatalf("buffer not updated to paused: %q", n.code.Buffer.String())
	}
	if len(n.code.Blocks()) != 1 || n.code.Blocks()[0].Label != "Subscriptions" {
		t.Errorf("action bubbled into source edit mode: blocks=%+v", n.code.Blocks())
	}
	if !strings.Contains(strings.Join(tt.Texts(), " "), "Paused") {
		t.Errorf("preview did not re-render Paused status: %q", tt.Texts())
	}

	// Right-clicking outside the tracker does not keep stale row actions.
	tt.RightClickAt(ui.Point{X: 20, Y: 10})
	tt.Frame()
	if slices.Contains(tt.Menu(), "Manage subscription") || slices.Contains(tt.Menu(), "Resume") {
		t.Errorf("stale row menu remained outside tracker: %q", tt.Menu())
	}
	tt.CloseMenu()

	// Normal left-click on the row name still reveals raw Markdown source.
	r, ok = tt.Find("Music")
	if !ok {
		t.Fatalf("Music not found after pause: %q", tt.Texts())
	}
	tt.ClickAt(r.Center())
	tt.Frame()
	tt.Frame()
	if len(n.code.Blocks()) != 0 {
		t.Errorf("left-click on row name did not reveal source: blocks=%+v", n.code.Blocks())
	}
}

func TestSubscriptionMarkerRulesAndTimers(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.Local)

	const unmarked = "top\n\n" +
		"<!-- subscriptions --> extra\n" +
		"| Name | Price | Currency | Cycle | Next | Status |\n| --- | --- | --- | --- | --- | --- |\n| A | 1 | USD | monthly | 2027-01-01 | active |\n\n" +
		"<!-- subscriptions -->\nnot blank\n" +
		"| Name | Price | Currency | Cycle | Next | Status |\n| --- | --- | --- | --- | --- | --- |\n| B | 2 | USD | monthly | 2027-01-01 | active |\n\n" +
		"```md\n<!-- subscriptions -->\n| Name | Price |\n| --- | --- |\n| C | 3 |\n```\n"
	n, tt := newSubTestEditor(t, unmarked, 700, 500, now)
	n.code.Select(0, 0)
	n.code.Refresh()
	tt.Frame()
	for _, bl := range n.code.Blocks() {
		if bl.Label == "Subscriptions" {
			t.Fatalf("unexpected Subscriptions block: %+v", n.code.Blocks())
		}
	}
	plainTimers := tt.Timers()
	n.togglePreview()
	tt.Frame()
	if off := tt.Timers(); plainTimers != off {
		t.Errorf("ordinary tables armed %d extra timers, want 0", plainTimers-off)
	}

	const two = "top\n\n<!-- subscriptions -->\n" +
		"| Name | Price | Currency | Cycle | Next | Status |\n| --- | --- | --- | --- | --- | --- |\n| One | 5 | USD | monthly | 2027-01-01 | active |\n\n" +
		"<!-- subscriptions -->\n" +
		"| Name | Price | Currency | Cycle | Next | Status |\n| --- | --- | --- | --- | --- | --- |\n| Two | 10 | EUR | monthly | 2027-01-02 | active |\n"
	n2, tt2 := newSubTestEditor(t, two, 700, 600, now)
	n2.code.Select(0, 0)
	n2.code.Refresh()
	tt2.Frame()
	if len(n2.code.Blocks()) != 2 || n2.code.Blocks()[0].Label != "Subscriptions" || n2.code.Blocks()[1].Label != "Subscriptions" {
		t.Fatalf("blocks = %+v, want 2 Subscriptions blocks", n2.code.Blocks())
	}
	on := tt2.Timers()
	n2.togglePreview()
	tt2.Frame()
	if off := tt2.Timers(); on != off+1 {
		t.Errorf("two trackers timers on=%d off=%d, want +1", on, off)
	}
}

func TestSubscriptionLayoutAt520AndSticky340(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.Local)
	const src = "top\n\n<!-- subscriptions -->\n" +
		"| Name | Price | Currency | Cycle | Next | Status | URL | AutoRenew |\n" +
		"| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"| Broken | abc | USD | monthly | bad-date | active | | no |\n" +
		"| Very Long Cloud Backup Service Name | 19.99 | USD | monthly | 2026-12-29 | active | | yes |\n" +
		"| Hosting | 150000 | VND | monthly | 2027-01-02 | trial | | no |\n" +
		"| Archive | 0 | USD | free | | cancelled | | no |\n"

	// Sticky 340px (compact mode): long name + Auto badge, errors and controls fit.
	n, tt := newSubTestEditor(t, src, 340, 480, now)
	n.code.Select(0, 0)
	n.code.Refresh()
	tt.Frame()
	tt.Frame()

	rep := subscription.Parse(src[strings.Index(src, "| Name"):], now)
	if len(rep.Errors) == 0 {
		t.Fatal("expected parse errors")
	}
	joined := strings.Join(tt.Texts(), " ")
	for _, want := range append([]string{
		"1 active · 1 trial",
		"USD", "19.99/mo", "239.88/yr",
		"1 overdue",
		"19.99 USD/mo", "150,000 VND/mo", "Free", "Auto", "Cancelled",
	}, rep.Errors...) {
		if !strings.Contains(joined, want) {
			t.Errorf("sticky view missing %q in %q", want, joined)
		}
	}
	for _, label := range []string{"Subscriptions", "1 active · 1 trial", "Subscription insights", "Subscription reminders", "Add subscription", "Actions for Hosting", "Auto"} {
		if r, ok := tt.Find(label); !ok || r.X+r.W > 340 {
			t.Errorf("sticky %q overflowed 340px: rect=%+v ok=%v", label, r, ok)
		}
	}
	rCount, okCount := tt.Find("1 active · 1 trial")
	rInsights, okIns := tt.Find("Subscription insights")
	if !okCount || !okIns || rCount.X+rCount.W > rInsights.X {
		t.Errorf("sticky count overlapped insights button: count=%+v insights=%+v", rCount, rInsights)
	}

	// Width 520 (minimum dashboard width): aligned columns, Auto badge, chart, bell and row button fit cleanly.
	rem := subscriptionReminders{lead: func() int { return 3 }}
	tt520 := ui.NewTester(func() {
		ui.Box().Style(s.Width(520)).Children(func() {
			subscriptionView(rep, 13, 520, func(string, subscription.Item) {}, rem, nil)
		})
	}, 520, 420)
	defer tt520.Close()
	tt520.Frame()

	for _, label := range []string{"Name", "Cost", "Next", "Countdown", "Status", "Subscription insights", "Subscription reminders", "Add subscription", "Actions for Hosting", "Auto"} {
		if r, ok := tt520.Find(label); !ok || r.X+r.W > 520 {
			t.Errorf("520px dashboard %q overflowed: rect=%+v ok=%v", label, r, ok)
		}
	}
	rAuto, okA := tt520.Find("Auto")
	rCost, okC := tt520.Find("19.99 USD/mo")
	if !okA || !okC || rAuto.X+rAuto.W > rCost.X {
		t.Errorf("520px Auto badge overlapped Cost: auto=%+v cost=%+v", rAuto, rCost)
	}
}

func TestSubscriptionCountdownColorsAndCosts(t *testing.T) {
	cases := []struct {
		item subscription.Item
		want s.Color
	}{
		{subscription.Item{Next: "2026-12-28", Status: "active", Days: -3}, s.Palette.Danger},
		{subscription.Item{Next: "2026-12-31", Status: "active", Days: 0}, s.Palette.Danger},
		{subscription.Item{Next: "2027-01-01", Status: "active", Days: 1}, s.Palette.Danger},
		{subscription.Item{Next: "2027-01-02", Status: "trial", Days: 2}, s.Palette.Warning},
		{subscription.Item{Next: "2027-01-03", Status: "active", Days: 3}, s.Palette.Warning},
		{subscription.Item{Next: "2027-01-04", Status: "active", Days: 4}, s.Palette.Success},
		{subscription.Item{Next: "2026-12-01", Status: "paused", Days: -30}, s.Palette.TextMuted},
		{subscription.Item{Next: "", Status: "active", Days: 0}, s.Palette.TextMuted},
	}
	for _, tc := range cases {
		if got := subscriptionCountdownColor(tc.item); got != tc.want {
			t.Errorf("countdownColor(%+v) = %v, want %v", tc.item, got, tc.want)
		}
	}
	for _, tc := range []struct {
		item subscription.Item
		want string
	}{
		{subscription.Item{Price: "9.99", Currency: "USD", Cycle: "monthly"}, "9.99 USD/mo"},
		{subscription.Item{Price: "120.00", Currency: "USD", Cycle: "yearly"}, "120.00 USD/yr"},
		{subscription.Item{Price: "15.00", Currency: "EUR", Cycle: "quarterly"}, "15.00 EUR/qtr"},
		{subscription.Item{Price: "5.00", Currency: "USD", Cycle: "weekly"}, "5.00 USD/wk"},
		{subscription.Item{Price: "150000.00", Currency: "VND", Cycle: "monthly"}, "150,000 VND/mo"},
		{subscription.Item{Price: "0.00", Currency: "USD", Cycle: "free"}, "Free"},
	} {
		if got := formatSubscriptionCost(tc.item); got != tc.want {
			t.Errorf("formatSubscriptionCost(%+v) = %q, want %q", tc.item, got, tc.want)
		}
	}
}

func TestSubscriptionReminderBellAndSnoozeMenus(t *testing.T) {
	rep := subscription.Report{
		Items: []subscription.Item{
			{Row: 1, Name: "Music", Price: "9.99", Currency: "USD", Cycle: "monthly", Next: "2027-01-01", Status: "active", Countdown: "Tomorrow", Days: 1, URL: "https://music.example"},
			{Row: 2, Name: "TrialSvc", Price: "0.00", Currency: "USD", Cycle: "free", Next: "2027-01-02", Status: "trial", Countdown: "In 2 days", Days: 2},
			{Row: 3, Name: "FreeSvc", Price: "0.00", Currency: "USD", Cycle: "free", Next: "2027-01-03", Status: "active", Countdown: "In 3 days", Days: 3},
			{Row: 4, Name: "PausedSvc", Price: "5.00", Currency: "USD", Cycle: "monthly", Next: "2027-01-04", Status: "paused"},
			{Row: 5, Name: "NoDateTrial", Price: "9.00", Currency: "USD", Cycle: "monthly", Next: "", Status: "trial"},
		},
		Totals: []subscription.Total{{Currency: "USD", Monthly: "9.99", Yearly: "119.88"}},
	}
	lead := 3
	until := time.Date(2027, 1, 1, 11, 30, 0, 0, time.Local)
	snoozed := map[int]time.Time{1: until}
	snoozeLookups := 0
	type call struct {
		action string
		item   subscription.Item
	}
	var calls []call
	bgClicks := 0
	rem := subscriptionReminders{
		lead: func() int { return lead },
		snoozeUntil: func(it subscription.Item) time.Time {
			snoozeLookups++
			return snoozed[it.Row]
		},
	}

	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Padding(4)).OnClick(func() { bgClicks++ }).Children(func() {
			subscriptionView(rep, 13, 760, func(action string, it subscription.Item) {
				calls = append(calls, call{action, it})
			}, rem, nil)
		})
	}, 800, 460)
	defer tt.Close()
	tt.Frame()

	// snoozeUntil must not be called eagerly during render.
	if snoozeLookups != 0 {
		t.Fatalf("snoozeUntil called %d times during render, want 0", snoozeLookups)
	}

	// Bell menu lists global reminder choices, marks current lead, and fires remind-* without bubbling.
	wantBell := []string{"Reminders (all open trackers)", "-", "Off", "1 day before", "3 days before", "7 days before"}
	for _, tc := range []struct {
		pick   string
		action string
		next   int
	}{
		{"Off", "remind-off", 0},
		{"1 day before", "remind-1", 1},
		{"3 days before", "remind-3", 3},
		{"7 days before", "remind-7", 7},
	} {
		if err := tt.Click("Subscription reminders"); err != nil {
			t.Fatal(err)
		}
		if got := tt.Menu(); !slices.Equal(got, wantBell) {
			t.Fatalf("bell menu = %q, want %q", got, wantBell)
		}
		sm := tt.SystemMenu()
		if sm.Items[0].Enabled {
			t.Errorf("scope header item should be disabled")
		}
		wantIdx := map[int]int{0: 2, 1: 3, 3: 4, 7: 5}[lead]
		for i := 2; i <= 5; i++ {
			if sm.Items[i].Checked != (i == wantIdx) {
				t.Errorf("lead=%d item[%d] checked=%v, want %v", lead, i, sm.Items[i].Checked, i == wantIdx)
			}
		}
		if err := tt.ChooseMenuItem(tc.pick); err != nil {
			t.Fatalf("choose %q: %v", tc.pick, err)
		}
		last := calls[len(calls)-1]
		if last.action != tc.action || last.item != (subscription.Item{}) {
			t.Errorf("bell choice %q -> %+v, want action=%q zero item", tc.pick, last, tc.action)
		}
		lead = tc.next
	}

	// Reminders enabled: snoozed active non-free shows until time lazily in row menu + Clear snooze.
	untilLabel := "Snoozed until " + formatSnoozeUntil(until)
	if err := tt.Click("Actions for Music"); err != nil {
		t.Fatal(err)
	}
	if snoozeLookups != 1 {
		t.Errorf("snoozeUntil lookups after opening Music menu = %d, want 1", snoozeLookups)
	}
	wantMusic := []string{"Edit", "Mark as paid", "Manage subscription", "-", untilLabel, "Snooze 1 hour", "Snooze 1 day", "Clear snooze", "-", "Pause", "Cancel subscription", "-", "Delete"}
	if got := tt.Menu(); !slices.Equal(got, wantMusic) {
		t.Errorf("snoozed Music menu = %q, want %q", got, wantMusic)
	}
	if err := tt.ChooseMenuItem("Clear snooze"); err != nil {
		t.Fatal(err)
	}
	if last := calls[len(calls)-1]; last.action != "unsnooze" || last.item.Row != 1 {
		t.Errorf("unsnooze call = %+v", last)
	}

	// Unsnoozed trial with Next gets Snooze 1 hour and Snooze 1 day without Clear snooze.
	if err := tt.Click("Actions for TrialSvc"); err != nil {
		t.Fatal(err)
	}
	wantTrial := []string{"Edit", "-", "Snooze 1 hour", "Snooze 1 day", "-", "Cancel subscription", "-", "Delete"}
	if got := tt.Menu(); !slices.Equal(got, wantTrial) {
		t.Errorf("TrialSvc menu = %q, want %q", got, wantTrial)
	}
	if err := tt.ChooseMenuItem("Snooze 1 hour"); err != nil {
		t.Fatal(err)
	}
	if last := calls[len(calls)-1]; last.action != "snooze-hour" || last.item.Row != 2 {
		t.Errorf("snooze-hour call = %+v", last)
	}

	if err := tt.Click("Actions for TrialSvc"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Snooze 1 day"); err != nil {
		t.Fatal(err)
	}
	if last := calls[len(calls)-1]; last.action != "snooze-day" || last.item.Row != 2 {
		t.Errorf("snooze-day call = %+v", last)
	}

	// Active free, paused, and undated trial do not offer snooze items.
	for _, name := range []string{"FreeSvc", "PausedSvc", "NoDateTrial"} {
		if err := tt.Click("Actions for " + name); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := tt.Menu(); slices.Contains(got, "Snooze 1 hour") || slices.Contains(got, "Clear snooze") {
			t.Errorf("%s unexpectedly offered snooze: %q", name, got)
		}
		tt.CloseMenu()
	}

	// When reminders are Off, even active non-free hides snooze items.
	lead = 0
	if err := tt.Click("Actions for Music"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Menu(); slices.Contains(got, "Snooze 1 hour") || slices.Contains(got, untilLabel) {
		t.Errorf("reminders Off still showed snooze items: %q", got)
	}
	tt.CloseMenu()

	if bgClicks != 0 {
		t.Errorf("reminder/snooze menus bubbled to background: bgClicks=%d", bgClicks)
	}
}
