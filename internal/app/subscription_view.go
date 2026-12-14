package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/subscription"
)

// subscriptionCompactWidth is the editor text width below which each
// subscription row stacks onto two lines so the tracker stays legible
// inside a 340px sticky note.
const subscriptionCompactWidth float32 = 520

// subscriptionSummary holds counts and the soonest renewal derived from
// a parsed Report's sorted items.
type subscriptionSummary struct {
	active   int
	trial    int
	overdue  int
	soon     int
	nextItem *subscription.Item
}

func summarizeSubscriptions(items []subscription.Item) subscriptionSummary {
	var sum subscriptionSummary
	for i := range items {
		it := &items[i]
		switch it.Status {
		case "active":
			sum.active++
		case "trial":
			sum.trial++
		}
		if (it.Status == "active" || it.Status == "trial") && it.Next != "" {
			if sum.nextItem == nil {
				sum.nextItem = it
			}
			if it.Days < 0 {
				sum.overdue++
			} else if it.Days <= 3 {
				sum.soon++
			}
		}
	}
	return sum
}

func subscriptionCountLabel(sum subscriptionSummary) string {
	if sum.trial > 0 {
		return fmt.Sprintf("%d active · %d trial", sum.active, sum.trial)
	}
	return fmt.Sprintf("%d active", sum.active)
}

func subscriptionUpcoming(sum subscriptionSummary) (string, s.Color) {
	if sum.nextItem == nil {
		return "", s.Palette.TextMuted
	}
	it := *sum.nextItem
	switch {
	case sum.overdue > 0:
		return fmt.Sprintf("%d overdue · %s", sum.overdue, it.Name), s.Palette.Danger
	case sum.soon > 1:
		return fmt.Sprintf("%d due within 3 days", sum.soon), subscriptionCountdownColor(it)
	default:
		return it.Name + " · " + it.Countdown, subscriptionCountdownColor(it)
	}
}

// Group large amounts for narrow notes without converting decimals to floats.
func subscriptionAmount(amount, currency string) string {
	if currency == "VND" {
		amount = strings.TrimSuffix(amount, ".00")
	}
	whole, _, _ := strings.Cut(amount, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		amount = amount[:i] + "," + amount[i:]
	}
	return amount
}

// subscriptionCountdownColor chooses the semantic color for an item's
// deadline countdown: <=1 day danger, 2-3 days warning, later success.
// Paused, cancelled and undated items stay muted.
func subscriptionCountdownColor(it subscription.Item) s.Color {
	if it.Next == "" || it.Status == "paused" || it.Status == "cancelled" {
		return s.Palette.TextMuted
	}
	switch {
	case it.Days <= 1:
		return s.Palette.Danger
	case it.Days <= 3:
		return s.Palette.Warning
	default:
		return s.Palette.Success
	}
}

func subscriptionStatusBadge(status string) (label string, fg, bg s.Color) {
	switch status {
	case "active":
		return "Active", s.Palette.Success, s.Palette.Success.Alpha(0.14)
	case "trial":
		return "Trial", s.Palette.Accent, s.Palette.Accent.Alpha(0.14)
	case "paused":
		return "Paused", s.Palette.TextMuted, s.Palette.Text.Alpha(0.08)
	case "cancelled":
		return "Cancelled", s.Palette.TextMuted, s.Palette.Text.Alpha(0.08)
	default:
		return status, s.Palette.TextMuted, s.Palette.Text.Alpha(0.08)
	}
}

func formatSubscriptionCost(it subscription.Item) string {
	if it.Cycle == "free" {
		return "Free"
	}
	return subscriptionAmount(it.Price, it.Currency) + " " + it.Currency + cycleSuffix(it.Cycle)
}

func cycleSuffix(cycle string) string {
	switch cycle {
	case "weekly":
		return "/wk"
	case "monthly":
		return "/mo"
	case "quarterly":
		return "/qtr"
	case "yearly":
		return "/yr"
	default:
		return ""
	}
}

// subscriptionHeight estimates the rendered height of a subscription
// block before its first layout pass.
func subscriptionHeight(rep subscription.Report, size, width float32) float32 {
	if size <= 0 {
		size = 13
	}
	scale := size / 13
	compact := width > 0 && width < subscriptionCompactWidth
	h := float32(42)
	if len(rep.Totals) > 0 {
		rows := len(rep.Totals)
		if !compact {
			rows = (rows + 1) / 2
		}
		h += float32(rows) * 30
	}
	if sum := summarizeSubscriptions(rep.Items); sum.nextItem != nil {
		h += 22
	}
	if len(rep.Errors) > 0 {
		h += 18 + float32(len(rep.Errors))*18
	}
	if len(rep.Items) > 0 {
		rowH := float32(30)
		if compact {
			rowH = 48
		}
		h += float32(len(rep.Items)) * rowH
	} else if len(rep.Errors) == 0 {
		h += 32
	}
	return h * scale
}

// subscriptionView renders a parsed subscription Report as a compact
// themed card inside the live preview. It has no interactive controls;
// the wrapping inPlace box handles click-to-edit.
func subscriptionView(rep subscription.Report, size, width float32) {
	if size <= 0 {
		size = 13
	}
	titleSize := max(size, 12)
	rowSize := max(size-0.5, 11.5)
	smallSize := max(size-1.5, 10.5)
	badgeSize := max(size-2, 10)
	compact := width > 0 && width < subscriptionCompactWidth
	sum := summarizeSubscriptions(rep.Items)

	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(8),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Text("Subscriptions").Style(
					s.FontSize(titleSize), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.NoShrink(true),
				)
				ui.Text(subscriptionCountLabel(sum)).Style(
					s.FontSize(smallSize), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"),
				)
			})

			if len(rep.Totals) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
					for _, tot := range rep.Totals {
						subscriptionTotalChip(tot, rowSize, smallSize, badgeSize)
					}
				})
			}

			if upText, upCol := subscriptionUpcoming(sum); upText != "" {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(upCol), s.NoShrink(true))
					ui.Text(upText).Style(
						s.FontSize(smallSize), s.TextColor(upCol), s.FontWeight(s.Medium),
						s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0),
					)
				})
			}
		})

		if len(rep.Errors) > 0 {
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, 10, 8, 10)).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(6, 8),
					s.Gap(3),
					s.Radius(6),
					s.Background(s.Palette.Danger.Alpha(0.10)),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Danger.Alpha(0.35)),
				).Children(func() {
					for _, msg := range rep.Errors {
						ui.Text(msg).Style(s.Width(s.Fill), s.FontSize(smallSize), s.TextColor(s.Palette.Danger))
					}
				})
			})
		}

		if len(rep.Items) > 0 {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(s.Palette.Background),
				s.BorderWidth(1, 0, 0, 0),
				s.BorderColor(s.Palette.Border),
			).Children(func() {
				for i, it := range rep.Items {
					subscriptionItemRow(it, i > 0, compact, rowSize, smallSize, badgeSize)
				}
			})
		} else if len(rep.Errors) == 0 {
			ui.Box().Style(
				s.Width(s.Fill),
				s.Padding(8, 10),
				s.Background(s.Palette.Background),
				s.BorderWidth(1, 0, 0, 0),
				s.BorderColor(s.Palette.Border),
			).Children(func() {
				ui.Text("No subscriptions yet. Click to edit.").Style(
					s.FontSize(smallSize), s.TextColor(s.Palette.TextMuted),
				)
			})
		}
	})
}

func subscriptionTotalChip(tot subscription.Total, rowSize, smallSize, badgeSize float32) {
	ui.Row().Style(
		s.Align(s.Center),
		s.Gap(5),
		s.Padding(4, 8),
		s.Radius(6),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	).Children(func() {
		if tot.Currency != "" {
			ui.Text(tot.Currency).Style(
				s.FontSize(badgeSize), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
			)
		}
		ui.Text(subscriptionAmount(tot.Monthly, tot.Currency)+"/mo").Style(
			s.FontSize(rowSize), s.FontWeight(s.Semibold), s.FontFeatures("tnum"),
			s.TextColor(s.Palette.Text), s.NoShrink(true),
		)
		ui.Text("· "+subscriptionAmount(tot.Yearly, tot.Currency)+"/yr").Style(
			s.FontSize(smallSize), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
		)
	})
}

func subscriptionItemRow(it subscription.Item, divider, compact bool, rowSize, smallSize, badgeSize float32) {
	inactive := it.Status == "paused" || it.Status == "cancelled"
	nameColor, costColor := s.Palette.Text, s.Palette.Text
	if inactive {
		nameColor, costColor = s.Palette.TextMuted, s.Palette.TextMuted
	}
	nameStyle := s.Of(
		s.FontSize(rowSize), s.FontWeight(s.Medium), s.TextColor(nameColor),
		s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0),
	)
	if it.Status == "cancelled" {
		nameStyle = s.Of(nameStyle, s.Strikethrough(true))
	}
	costText := formatSubscriptionCost(it)
	cdColor := subscriptionCountdownColor(it)
	statusLabel, statusFG, statusBG := subscriptionStatusBadge(it.Status)
	dateText := it.Next
	if dateText == "" {
		dateText = "—"
	}

	var border s.Attr
	if divider {
		border = s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(0.6)))
	}

	if compact {
		ui.Column().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(3), border).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Text(it.Name).Style(nameStyle)
				ui.Text(costText).Style(
					s.FontSize(rowSize), s.FontWeight(s.Semibold), s.FontFeatures("tnum"),
					s.TextColor(costColor), s.NoShrink(true),
				)
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0), s.Shrink(1)).Children(func() {
					if !inactive && it.Countdown != "" {
						subscriptionPill(it.Countdown, badgeSize, cdColor, cdColor.Alpha(0.14))
					}
					ui.Text(dateText).Style(
						s.FontSize(smallSize), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted),
						s.SingleLine(true), s.Ellipsis("…"),
					)
				})
				subscriptionPill(statusLabel, badgeSize, statusFG, statusBG)
			})
		})
		return
	}

	ui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Align(s.Center), s.Gap(10), border).Children(func() {
		ui.Text(it.Name).Style(nameStyle)
		ui.Text(costText).Style(
			s.FontSize(rowSize), s.FontWeight(s.Semibold), s.FontFeatures("tnum"),
			s.TextColor(costColor), s.NoShrink(true),
		)
		ui.Text(dateText).Style(
			s.FontSize(smallSize), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
		)
		if !inactive && it.Countdown != "" {
			subscriptionPill(it.Countdown, badgeSize, cdColor, cdColor.Alpha(0.14))
		}
		subscriptionPill(statusLabel, badgeSize, statusFG, statusBG)
	})
}

func subscriptionPill(text string, size float32, fg, bg s.Color) {
	ui.Text(text).Style(
		s.FontSize(size),
		s.FontWeight(s.Medium),
		s.TextColor(fg),
		s.Background(bg),
		s.Padding(2, 6),
		s.Radius(4),
		s.SingleLine(true),
		s.NoShrink(true),
	)
}
