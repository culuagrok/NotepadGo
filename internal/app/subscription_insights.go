package app

import (
	"context"
	"fmt"
	"iter"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"notepad/internal/subscription"
)

// trackerReports keeps background scans consistent with live preview, including
// the rule that a marker in a fenced example or a quote never starts a tracker.
func trackerReports(text string, now time.Time) iter.Seq2[int, subscription.Report] {
	return func(yield func(int, subscription.Report) bool) {
		if !strings.Contains(text, subscriptionMarker) {
			return
		}
		d := parser.New(markdownSyntax)
		d.Set(text)
		for i := range d.Children(0) {
			bl := d.Block(i)
			if bl.Kind != parser.HTMLBlock {
				continue
			}
			table := subscriptionTable(d, bl)
			if table == nil {
				continue
			}
			start := strings.LastIndexByte(text[:table.Start], '\n') + 1
			if !yield(start, subscription.FromTable(d, bl.Next, now)) {
				return
			}
		}
	}
}

// Capture immutable text on the main thread. The dialog owns the lifetime
// of the calculation, even if another tab is opened while it runs.
type insightsSource struct {
	table string
	notes []string
}

func (w *workspace) openSubscriptionInsights() {
	n := w.active()
	if n == nil || n.subDialog == nil {
		return
	}
	source := new(insightsSource)
	for _, win := range w.group().windows {
		if win.closed {
			continue
		}
		for _, tab := range win.notes {
			if tab.path == "" || isMarkdown(tab.path) {
				text := tab.text()
				if tab.seen != tab.code.Buffer.Version() {
					text = tab.code.Buffer.String()
				}
				source.notes = append(source.notes, text)
			}
		}
	}
	n.subDialog.insights.Set(source)
}

type insightsReport struct {
	trackers, invalid int
	costs             []subscription.Budget
	forecast          map[string]subscription.Projection
}

func (src *insightsSource) analyze(ctx context.Context, now time.Time) (*insightsReport, error) {
	r := &insightsReport{forecast: make(map[string]subscription.Projection)}
	var items []subscription.Item
	add := func(rep subscription.Report) {
		r.trackers++
		r.invalid += len(rep.Errors)
		items = append(items, rep.Items...)
	}
	if src.table != "" {
		add(subscription.Parse(src.table, now))
	}
	for _, text := range src.notes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, report := range trackerReports(text, now) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			add(report)
		}
	}
	r.costs = subscription.Spending(items)
	for _, p := range subscription.Forecast(items, now) {
		r.forecast[p.Currency] = p
	}
	return r, nil
}

func (d *subscriptionDialog) mountInsights() {
	d.insights = ui.NewSignal[*insightsSource](nil)
	ui.DialogFor(d.insights, func(src *insightsSource, panel ui.Element) {
		now := ui.Current().Now().Local()
		result := ui.NewAsync(nil, func(ctx context.Context, _ int) (*insightsReport, error) {
			return src.analyze(ctx, now)
		})
		panel.Label("Subscription insights").Style(
			s.Width(510), s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.MaxHeight(s.Percent(100)),
			s.Padding(10, 14), s.Gap(8),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Width(s.Fill), s.NoShrink(true), s.Gap(8)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text("Subscription insights").Style(s.FontSize(15), s.FontWeight(s.Semibold))
					scope := "This tracker"
					if src.table == "" {
						scope = "All open trackers"
					}
					ui.Text(scope+" · "+now.Format("2 Jan 2006")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(11))
				})
				ui.Button("Close").Label("Close insights").Style(s.Padding(4, 8)).OnClick(func() { d.insights.Set(nil) })
			})
			ui.Loading(func() { ui.Text("Calculating…") }, func() {
				ui.DynamicOn(result.Get, func(r *insightsReport) { r.view() })
			})
		})
	})
}

func (r *insightsReport) view() {
	if r.trackers == 0 {
		ui.Text("Open a note with a tracker or run Insert Subscription Tracker.").Style(s.FontSize(13))
		return
	}
	if r.invalid > 0 {
		ui.Text(fmt.Sprintf("Invalid entries skipped · %d", r.invalid)).Style(s.FontSize(11), s.TextColor(s.Palette.Warning))
	}
	if len(r.costs) == 0 {
		ui.Text("No active paid subscriptions. Trials, free plans, paused and cancelled services are excluded.").Style(s.FontSize(13))
		return
	}
	page := ui.NewSignal(0)
	// Keep the same month when comparing amounts in different currencies.
	month := ui.NewSignal(0)
	selected := ui.NewSignal(0)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Segmented(page, "Costs", "Forecast").FillEqually().Label("Insights view")
		})
		if len(r.costs) == 1 {
			ui.Text(r.costs[0].Currency).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.Padding(4, 6))
		} else {
			ui.ButtonBase().Label("Insights currency").Style(
				s.Radius(5), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(5, 8),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)),
			).Menu(func(m *ui.Menu) {
				for i, b := range r.costs {
					m.Item(b.Currency).Radio(i == selected.Peek()).OnClick(func() { selected.Set(i) })
				}
			}).Children(func() {
				ui.Text(func() string { return r.costs[selected.Get()].Currency + " ▾" }).Style(s.FontSize(12), s.FontWeight(s.Medium))
			})
		}
	})
	type view struct{ page, currency int }
	ui.DynamicOn(func() view { return view{page.Get(), selected.Get()} }, func(v view) {
		b := r.costs[v.currency]
		ui.ScrollView().Style(s.Width(s.Fill), s.MinHeight(0), s.Shrink(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.PaddingRight(9), s.Gap(10)).Children(func() {
				if v.page == 0 {
					subscriptionSpending(b)
					return
				}
				p := r.forecast[b.Currency]
				insightTotals("Next 30 days", p.Next30, "Overdue", p.Overdue, b.Currency)
				subscriptionForecast(p, month)
				ui.Text("Projected from today. Overdue counts one payment for each past due date listed in the tracker.").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}

func insightTotals(left, a, right, b, currency string) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(9, 10), s.Radius(7), s.Gap(10), s.Background(s.Palette.Accent.Alpha(0.08))).Children(func() {
		stat := func(label, value string) {
			amount := subscriptionAmount(value, currency)
			ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				ui.Text(amount).Tooltip(amount+" "+currency).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.SingleLine(true), s.Ellipsis("…"), s.Width(s.Fill))
			})
		}
		stat(left, a)
		stat(right, b)
	})
}

func subscriptionSpending(b subscription.Budget) {
	insightTotals("Monthly average", b.Monthly, "Annual estimate", b.Yearly, b.Currency)
	auto := "Auto-renew · " + subscriptionAmount(b.AutoMonthly, b.Currency) + " " + b.Currency + "/mo"
	ui.Text(auto).Tooltip(auto).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill), s.SingleLine(true), s.Ellipsis("…"))
	ui.Text("Monthly cost by service").Style(s.FontSize(13), s.FontWeight(s.Semibold))
	for _, cost := range b.Services {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(cost.Name).Tooltip(cost.Name).Style(s.FontSize(12), s.MinWidth(0), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
				ui.Text(fmt.Sprintf("%.1f%%", cost.Share*100)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				amount := subscriptionAmount(cost.Monthly, b.Currency)
				ui.Text(amount).Tooltip(amount+" "+b.Currency).Style(s.FontSize(12), s.FontWeight(s.Medium), s.MaxWidth(s.Percent(45)), s.SingleLine(true), s.Ellipsis("…"))
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(5), s.Background(s.Palette.Border), s.Radius(3)).Children(func() {
				if cost.Share > 0 {
					ui.Box().Style(s.Width(s.Percent(float32(cost.Share*100))), s.Height(5), s.Radius(3), s.Background(s.Palette.Accent))
				}
			})
		})
	}
	ui.Text("Estimates use active paid plans only. Weekly plans count as 52 payments per year.").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
}
