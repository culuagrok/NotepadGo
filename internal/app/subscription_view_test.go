package app

import (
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
		"| Name | Price | Currency | Cycle | Next | Status |\n" +
		"| --- | --- | --- | --- | --- | --- |\n" +
		"| Hosting | 150000 | VND | monthly | 2027-01-14 | active |\n" +
		"| Music | 9.99 | USD | monthly | 2027-01-01 | active |\n" +
		"| Storage | 120 | USD | yearly | 2027-01-03 | active |\n" +
		"| Video | 12 | USD | monthly | 2027-01-04 | trial |\n" +
		"| Cloud | 0 | USD | free | | paused |\n\n" +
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
		"9.99 USD/mo", "120.00 USD/yr", "150,000 VND/mo", "Free",
		"Active", "Trial", "Paused", "alpha",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %q", want, joined)
		}
	}
	if strings.Index(joined, "Music") > strings.Index(joined, "Hosting") {
		t.Errorf("expected sorted order with Music before Hosting")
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

func TestSubscriptionMarkerRulesAndTimers(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.Local)

	// Non-standalone comment, non-blank gap, and fenced code block stay ordinary.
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

	// Two trackers in one note share a single midnight timer.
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

func TestSubscriptionErrorsAndStickyCompact(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.Local)
	const src = "top\n\n<!-- subscriptions -->\n" +
		"| Name | Price | Currency | Cycle | Next | Status |\n" +
		"| --- | --- | --- | --- | --- | --- |\n" +
		"| Broken | abc | USD | monthly | bad-date | active |\n" +
		"| Very Long Cloud Backup Service Name | 19.99 | USD | monthly | 2026-12-29 | active |\n" +
		"| Hosting | 150000 | VND | monthly | 2027-01-02 | trial |\n" +
		"| Archive | 0 | USD | free | | cancelled |\n"
	n, tt := newSubTestEditor(t, src, 340, 440, now)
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
		"19.99 USD/mo", "150,000 VND/mo", "Free", "Cancelled",
	}, rep.Errors...) {
		if !strings.Contains(joined, want) {
			t.Errorf("sticky view missing %q in %q", want, joined)
		}
	}
	if r, ok := tt.Find("Subscriptions"); !ok || r.X+r.W > 340 {
		t.Errorf("sticky view overflowed 340px: rect=%+v ok=%v", r, ok)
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
		{subscription.Item{Price: "0.00", Currency: "USD", Cycle: "free"}, "Free"},
	} {
		if got := formatSubscriptionCost(tc.item); got != tc.want {
			t.Errorf("formatSubscriptionCost(%+v) = %q, want %q", tc.item, got, tc.want)
		}
	}
}
