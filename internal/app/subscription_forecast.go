package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/subscription"
)

const (
	forecastBarHeight        float32 = 72
	forecastCompactBarHeight float32 = 34
	forecastCompactWinHeight float32 = 380
)

func forecastTrackHeight(winH float32) float32 {
	if winH > 0 && winH <= forecastCompactWinHeight {
		return forecastCompactBarHeight
	}
	return forecastBarHeight
}

func formatForecastAmount(amount, currency string) string {
	if amount == "" {
		amount = "0.00"
	}
	v := subscriptionAmount(amount, currency)
	if currency == "" {
		return v
	}
	return v + " " + currency
}

func forecastMonthShort(m time.Time, idx int) string {
	if m.IsZero() {
		return fmt.Sprintf("Month %d", idx+1)
	}
	return m.UTC().Format("Jan 2006")
}

func forecastMonthFull(m time.Time, idx int) string {
	if m.IsZero() {
		return fmt.Sprintf("Month %d", idx+1)
	}
	return m.UTC().Format("January 2006")
}

func forecastMonthInitial(m time.Time) string {
	if m.IsZero() {
		return "—"
	}
	return m.UTC().Format("Jan")[:1]
}

// subscriptionForecast renders an interactive 12-month bar chart and
// itemized monthly renewal breakdown for p inside the insights modal.
func subscriptionForecast(p subscription.Projection, selected *ui.Signal[int]) {
	winSize := ui.Current().Size()
	trackH := func() float32 { return forecastTrackHeight(winSize.Get().Height) }

	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		// 12-month vertical bar chart.
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(8, 6, 6, 6),
			s.Radius(7),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				for i := range p.Months {
					bm := p.Months[i]
					short := forecastMonthShort(bm.Month, i)
					label := "Forecast " + short
					tip := short + ": " + formatForecastAmount(bm.Amount, p.Currency)
					ratio := min(max(bm.PeakRatio, 0), 1)
					hasValue := ratio > 0

					ui.ButtonBase().KeepFocus().Label(label).Tooltip(tip).
						Checked(func() bool { return selected.Get() == i }).
						Style(
							s.Grow(1), s.Basis(0), s.MinWidth(0),
							s.Direction(s.Vertical), s.Align(s.Center),
							s.Padding(4, 1, 3, 1), s.Gap(4), s.Radius(4),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
							s.Checked(s.Background(s.Palette.Accent.Alpha(0.14))),
						).
						OnClick(func() { selected.Set(i) }).
						Children(func() {
							ui.Box().Style(
								s.Width(s.Fill), s.Height(func() s.Length { return s.Px(trackH()) }),
								s.Direction(s.Vertical), s.Justify(s.End), s.Align(s.Center),
								s.Padding(0, 1),
							).Children(func() {
								if !hasValue {
									ui.Box().Style(
										s.Width(s.Fill), s.Height(2), s.Radius(1),
										s.Background(s.Palette.Border),
									)
									return
								}
								ui.Box().Style(
									s.Width(s.Fill), s.Height(func() s.Length { return s.Px(max(float32(ratio)*trackH(), 4)) }),
									s.Radius(3, 3, 1, 1),
									s.Background(func() s.Color {
										if selected.Get() == i {
											return s.Palette.Accent
										}
										return s.Palette.Accent.Alpha(0.45)
									}),
								)
							})
							ui.Text(forecastMonthInitial(bm.Month)).Style(
								s.FontSize(10), s.SingleLine(true),
								s.TextColor(func() s.Color {
									if selected.Get() == i {
										return s.Palette.Text
									}
									return s.Palette.TextMuted
								}),
								s.FontWeight(func() s.Weight {
									if selected.Get() == i {
										return s.Semibold
									}
									return s.Regular
								}),
							)
						})
				}
			})
		})

		// Selected month total and chronological itemized renewals.
		ui.DynamicOn(selected.Get, func(idx int) {
			if idx < 0 || idx >= len(p.Months) {
				idx = 0
			}
			bm := p.Months[idx]
			ui.Column().Style(
				s.Width(s.Fill),
				s.Radius(7),
				s.Background(s.Palette.Background),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Overflow(s.Clip),
			).Children(func() {
				monthFull := forecastMonthFull(bm.Month, idx)
				totalText := formatForecastAmount(bm.Amount, p.Currency)
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(7, 10), s.Align(s.Center),
					s.Justify(s.SpaceBetween), s.Gap(8), s.Background(s.Palette.Surface),
				).Children(func() {
					ui.Text(monthFull).Tooltip(monthFull).Style(
						s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text),
						s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.Shrink(1), s.MinWidth(76),
					)
					ui.Text(totalText).Tooltip(totalText).Style(
						s.FontSize(12), s.FontWeight(s.Semibold), s.FontFeatures("tnum"),
						s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"),
						s.MaxWidth(s.Percent(55)), s.Shrink(1), s.MinWidth(0), s.TextAlign(s.End),
					)
				})

				if len(bm.Charges) == 0 {
					ui.Box().Style(
						s.Width(s.Fill), s.Padding(10, 10),
						s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(0.6)),
					).Children(func() {
						ui.Text("No scheduled renewals this month.").Style(
							s.FontSize(11.5), s.TextColor(s.Palette.TextMuted),
						)
					})
					return
				}

				for _, ch := range bm.Charges {
					priceText := formatForecastAmount(ch.Amount, p.Currency)
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(6, 10), s.Align(s.Center), s.Gap(6),
						s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(0.6)),
					).Children(func() {
						ui.Text(ch.Date).Style(
							s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted),
							s.SingleLine(true), s.NoShrink(true),
						)
						ui.Text(ch.Name).Tooltip(ch.Name).Style(
							s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text),
							s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(44),
						)
						ui.Text(priceText).Tooltip(priceText).Style(
							s.FontSize(12), s.FontWeight(s.Semibold), s.FontFeatures("tnum"),
							s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"),
							s.MaxWidth(s.Percent(42)), s.Shrink(1), s.MinWidth(0), s.TextAlign(s.End),
						)
					})
				}
			})
		})
	})
}
