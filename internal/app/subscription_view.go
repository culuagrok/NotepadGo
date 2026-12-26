package app

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/subscription"
)

// subscriptionCompactWidth is the editor text width below which, at the
// default text size, each subscription row stacks onto two lines so the
// tracker stays legible inside a 340px sticky note.
const subscriptionCompactWidth float32 = 520

// trackerScale is how much larger than at the default text size of 13 a
// tracker's columns are for text of size. It follows the badges, whose text
// grows the most.
func trackerScale(size float32) float32 { return max(size-2, 11) / 11 }

// trackerCompact reports whether a tracker of width stacks its rows.
func trackerCompact(size, width float32) bool {
	return width > 0 && width < subscriptionCompactWidth*trackerScale(size)
}

// Dashboard column widths shared by the header and each wide row so
// columns stay aligned from width 520 upward, at the default text size: see
// trackerScale.
const (
	subColCost      float32 = 104
	subColNext      float32 = 74
	subColNextTime  float32 = 106 // a date with HH:MM
	subColCountdown float32 = 78
	subColStatus    float32 = 64
	subColActions   float32 = 24
)

var subscriptionIcons = sync.OnceValue(func() (ic struct{ more, bell, bellOff, chart *ui.SVG }) {
	svg := func(body string) *ui.SVG {
		return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16">` + body + `</svg>`))
	}
	ic.more = svg(`<circle cx="3.5" cy="8" r="1.25" fill="#000"/><circle cx="8" cy="8" r="1.25" fill="#000"/><circle cx="12.5" cy="8" r="1.25" fill="#000"/>`)
	ic.bell = svg(`<path d="M8 2.2a3.6 3.6 0 0 0-3.6 3.6v2.1c0 .7-.25 1.35-.7 1.85l-.7.8h10l-.7-.8a2.7 2.7 0 0 1-.7-1.85V5.8A3.6 3.6 0 0 0 8 2.2Z" fill="none" stroke="#000" stroke-width="1.3" stroke-linejoin="round"/><path d="M6.4 12.2a1.7 1.7 0 0 0 3.2 0" fill="none" stroke="#000" stroke-width="1.3" stroke-linecap="round"/>`)
	ic.bellOff = svg(`<path d="M4.6 5.8v2.1c0 .7-.25 1.35-.7 1.85l-.7.8h7.2M11.6 8.3V5.8A3.6 3.6 0 0 0 6.5 2.5" fill="none" stroke="#000" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"/><path d="M6.4 12.2a1.7 1.7 0 0 0 3.2 0M2.5 2.5l11 11" fill="none" stroke="#000" stroke-width="1.3" stroke-linecap="round"/>`)
	ic.chart = svg(`<rect x="2.5" y="9" width="2.6" height="4.5" rx="0.6" fill="#000"/><rect x="6.7" y="5.5" width="2.6" height="8" rx="0.6" fill="#000"/><rect x="10.9" y="2.5" width="2.6" height="11" rx="0.6" fill="#000"/>`)
	return ic
})

// subscriptionReminders supplies read-only reminder state getters from the
// note/app without storing reminder fields on subscription.Item.
type subscriptionReminders struct {
	lead        func() int
	snoozeUntil func(subscription.Item) time.Time
}

func (r subscriptionReminders) reminderLead() int {
	if r.lead == nil {
		return 0
	}
	return r.lead()
}

func (r subscriptionReminders) rowSnoozeUntil(it subscription.Item) time.Time {
	if r.snoozeUntil == nil {
		return time.Time{}
	}
	return r.snoozeUntil(it)
}

func subscriptionRemindable(it subscription.Item) bool {
	return it.Next != "" && ((it.Status == "active" && it.Cycle != "free") || it.Status == "trial")
}

func formatSnoozeUntil(until time.Time) string {
	return until.Local().Format("Jan 2 15:04")
}

func reminderTooltip(lead int) string {
	if lead == 0 {
		return "Reminders (all open trackers): Off"
	}
	if lead == 1 {
		return "Reminders (all open trackers): 1 day before"
	}
	return fmt.Sprintf("Reminders (all open trackers): %d days before", lead)
}

// buildReminderMenu offers the one reminder setting every tracker shares.
// note, when set, ends the menu with how this tracker uses it.
func buildReminderMenu(m *ui.Menu, lead int, note string, pick func(action string)) {
	m.Item("Reminders (all open trackers)").Disabled(true)
	m.Separator()
	choices := []struct {
		label  string
		days   int
		action string
	}{
		{"Off", 0, "remind-off"},
		{"1 day before", 1, "remind-1"},
		{"3 days before", 3, "remind-3"},
		{"7 days before", 7, "remind-7"},
	}
	for _, ch := range choices {
		m.Item(ch.label).Radio(lead == ch.days).OnClick(func() { pick(ch.action) })
	}
	if note != "" {
		m.Separator()
		m.Item(note).Disabled(true)
	}
}

// reminderBell is the header button that shows and sets reminders.
func reminderBell(label string, current func() int, note string, pick func(action string)) {
	lead := current()
	icon, color, bg, border := subscriptionIcons().bellOff, s.Palette.TextMuted, s.Palette.Background, s.Palette.Border
	if lead > 0 {
		icon, color, bg, border = subscriptionIcons().bell, s.Palette.Accent, s.Palette.Accent.Alpha(0.10), s.Palette.Accent.Alpha(0.35)
	}
	ui.ButtonBase().KeepFocus().Label(label).Tooltip(reminderTooltip(lead)).
		Style(
			s.Width(26), s.Height(24), s.Radius(5), s.Align(s.Center), s.Justify(s.Center),
			s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
			s.Cursor(s.CursorPointer), s.NoShrink(true),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		).
		Menu(func(m *ui.Menu) { buildReminderMenu(m, current(), note, pick) }).
		Children(func() {
			ui.Icon(icon).Style(s.Width(13), s.Height(13), s.TextColor(color))
		})
}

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

// buildSubscriptionRowMenu fills the native menu for both the per-row
// action button and the row's right-click context menu.
func buildSubscriptionRowMenu(m *ui.Menu, it subscription.Item, onAction func(string, subscription.Item), rem subscriptionReminders) {
	m.Item("Edit").OnClick(func() { onAction("edit", it) })
	if (it.Status == "active" || it.Status == "trial") && it.Cycle != "free" {
		m.Item("Mark as paid").OnClick(func() { onAction("paid", it) })
	}
	if it.URL != "" {
		m.Item("Manage subscription").OnClick(func() { onAction("manage", it) })
	}
	if rem.reminderLead() > 0 && subscriptionRemindable(it) {
		m.Separator()
		until := rem.rowSnoozeUntil(it)
		if !until.IsZero() {
			m.Item("Snoozed until " + formatSnoozeUntil(until)).Disabled(true)
		}
		m.Item("Snooze 1 hour").OnClick(func() { onAction("snooze-hour", it) })
		m.Item("Snooze 1 day").OnClick(func() { onAction("snooze-day", it) })
		if !until.IsZero() {
			m.Item("Clear snooze").OnClick(func() { onAction("unsnooze", it) })
		}
	}
	if it.Status != "cancelled" {
		m.Separator()
		if it.Status == "active" {
			m.Item("Pause").OnClick(func() { onAction("pause", it) })
		}
		if it.Status == "paused" {
			m.Item("Resume").OnClick(func() { onAction("resume", it) })
		}
		m.Item("Cancel subscription").OnClick(func() { onAction("cancel", it) })
	}
	m.Separator()
	m.Item("Delete").OnClick(func() { onAction("delete", it) })
}

// subscriptionHeight estimates the rendered height of a subscription
// block before its first layout pass.
func subscriptionHeight(rep subscription.Report, size, width float32, hidden bool) float32 {
	if size <= 0 {
		size = 13
	}
	scale := size / 13
	compact := trackerCompact(size, width)
	h := float32(44)
	if compact {
		h = 52
	}
	if hidden {
		h = 40
	} else if len(rep.Totals) > 0 {
		rows := len(rep.Totals)
		if !compact {
			rows = (rows + 1) / 2
		}
		h += float32(rows) * 30
	}
	if sum := summarizeSubscriptions(rep.Items); sum.nextItem != nil && !hidden {
		h += 22
	}
	if len(rep.Errors) > 0 {
		h += 18 + float32(len(rep.Errors))*18
	}
	if len(rep.Items) > 0 {
		if !compact {
			h += 24
		}
		rowH := float32(34)
		if compact {
			rowH = 52
		}
		h += float32(len(rep.Items)) * rowH
	} else if len(rep.Errors) == 0 {
		h += 32
	}
	return h * scale
}

// subscriptionView renders a parsed subscription Report as a themed
// dashboard (or compact card in sticky notes) inside the live preview.
// Background clicks bubble to the wrapping box to edit Markdown; action
// buttons and row menus handle their own input without bubbling.
func subscriptionView(rep subscription.Report, size, width float32, onAction func(string, subscription.Item), rem subscriptionReminders, hover *subscriptionHover) {
	subscriptionViewWith(rep, size, width, onAction, rem, hover, subscriptionFold{})
}

// subscriptionFold hides the summary under the title (the count, totals and
// next renewal) when hidden; toggle, when set, adds an arrow that flips it.
type subscriptionFold struct {
	hidden bool
	toggle func()
}

func subscriptionViewWith(rep subscription.Report, size, width float32, onAction func(string, subscription.Item), rem subscriptionReminders, hover *subscriptionHover, fold subscriptionFold) {
	if size <= 0 {
		size = 13
	}
	titleSize := max(size, 12)
	rowSize := max(size-0.5, 11.5)
	smallSize := max(size-1.5, 10.5)
	badgeSize := max(size-2, 10)
	compact := trackerCompact(size, width)
	scale := trackerScale(size)
	nextW := subscriptionNextWidth(rep.Items) * scale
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
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
				titleAndCount := func() {
					ui.Text("Subscriptions").Style(
						s.FontSize(titleSize), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.NoShrink(true),
					)
					if !fold.hidden {
						ui.Text(subscriptionCountLabel(sum)).Style(
							s.FontSize(smallSize), s.TextColor(s.Palette.TextMuted),
							s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0),
						)
					}
				}
				if compact {
					ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(titleAndCount)
				} else {
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(titleAndCount)
				}
				if onAction != nil {
					ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
						if fold.toggle != nil {
							label, icon := "Hide summary", peakIcons().less
							if fold.hidden {
								label, icon = "Show summary", peakIcons().more
							}
							ui.ButtonBase().KeepFocus().Label(label).Tooltip(label).
								Style(s.Width(22), s.Height(24), s.Radius(5), s.Align(s.Center), s.Justify(s.Center),
									s.Cursor(s.CursorPointer), s.NoShrink(true), s.Hover(s.Background(s.Palette.SurfaceHover))).
								OnClick(fold.toggle).
								Children(func() {
									ui.Icon(icon).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
								})
						}
						ui.ButtonBase().KeepFocus().Label("Subscription insights").Tooltip("Subscription insights").
							Style(
								s.Width(26), s.Height(24), s.Radius(5), s.Align(s.Center), s.Justify(s.Center),
								s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
								s.Cursor(s.CursorPointer), s.NoShrink(true),
								s.Hover(s.Background(s.Palette.SurfaceHover)),
							).
							OnClick(func() { onAction("insights", subscription.Item{}) }).
							Children(func() {
								ui.Icon(subscriptionIcons().chart).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
							})
						reminderBell("Subscription reminders", rem.reminderLead, "", func(action string) {
							onAction(action, subscription.Item{})
						})
						ui.ButtonBase().KeepFocus().Label("Add subscription").Tooltip("Add subscription").
							Style(
								s.Padding(3, 8), s.Radius(5), s.Align(s.Center), s.Justify(s.Center),
								s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
								s.Cursor(s.CursorPointer), s.NoShrink(true),
								s.Hover(s.Background(s.Palette.SurfaceHover)),
							).
							OnClick(func() { onAction("add", subscription.Item{}) }).
							Children(func() {
								ui.Text("+ Add").Style(
									s.FontSize(smallSize), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.SingleLine(true),
								)
							})
					})
				}
			})

			if len(rep.Totals) > 0 && !fold.hidden {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
					for _, tot := range rep.Totals {
						subscriptionTotalChip(tot, rowSize, smallSize, badgeSize)
					}
				})
			}

			if upText, upCol := subscriptionUpcoming(sum); upText != "" && !fold.hidden {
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
				if !compact {
					subscriptionColumnHeader(badgeSize, scale, nextW, onAction != nil)
				}
				for i, it := range rep.Items {
					subscriptionItemRow(it, i > 0 || !compact, compact, scale, nextW, rowSize, smallSize, badgeSize, onAction, rem, hover)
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

// subscriptionNextWidth fits the Next column to the widest date.
func subscriptionNextWidth(items []subscription.Item) float32 {
	if slices.ContainsFunc(items, func(it subscription.Item) bool { return it.Timed }) {
		return subColNextTime
	}
	return subColNext
}

func subscriptionColumnHeader(size, scale, nextW float32, showActions bool) {
	colHead := s.Of(s.FontSize(size), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(5, 10), s.Align(s.Center), s.Gap(8),
		s.Background(s.Palette.Surface.Alpha(0.5)),
	).Children(func() {
		ui.Text("Name").Style(colHead, s.Grow(1), s.MinWidth(0))
		ui.Text("Cost").Style(colHead, s.Width(subColCost*scale), s.TextAlign(s.End), s.NoShrink(true))
		ui.Text("Next").Style(colHead, s.Width(nextW), s.NoShrink(true))
		ui.Text("Countdown").Style(colHead, s.Width(subColCountdown*scale), s.NoShrink(true))
		ui.Text("Status").Style(colHead, s.Width(subColStatus*scale), s.NoShrink(true))
		if showActions {
			ui.Box().Style(s.Width(subColActions), s.NoShrink(true))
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

func subscriptionItemRow(it subscription.Item, divider, compact bool, scale, nextW, rowSize, smallSize, badgeSize float32, onAction func(string, subscription.Item), rem subscriptionReminders, hover *subscriptionHover) {
	inactive := it.Status == "paused" || it.Status == "cancelled"
	nameColor, costColor := s.Palette.Text, s.Palette.Text
	if inactive {
		nameColor, costColor = s.Palette.TextMuted, s.Palette.TextMuted
	}
	nameStyle := s.Of(
		s.FontSize(rowSize), s.FontWeight(s.Medium), s.TextColor(nameColor),
		s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0),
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

	var menu func(*ui.Menu)
	if onAction != nil {
		menu = func(m *ui.Menu) { buildSubscriptionRowMenu(m, it, onAction, rem) }
	}

	nameCell := func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(it.Name).Style(nameStyle)
			if it.AutoRenew {
				fg, bg := s.Palette.Accent, s.Palette.Accent.Alpha(0.12)
				if inactive {
					fg, bg = s.Palette.TextMuted, s.Palette.Text.Alpha(0.08)
				}
				ui.Text("Auto").Tooltip("Auto-renew").Style(
					s.FontSize(max(badgeSize-0.5, 9.5)), s.FontWeight(s.Medium),
					s.TextColor(fg), s.Background(bg), s.Padding(1, 5), s.Radius(4),
					s.SingleLine(true), s.NoShrink(true),
				)
			}
		})
	}

	if compact {
		row := ui.Column().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(3), border)
		if menu != nil {
			row.ContextMenu(menu)
			hover.bind(row, menu)
		}
		row.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				nameCell()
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
				ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
					subscriptionPill(statusLabel, badgeSize, statusFG, statusBG)
					if menu != nil {
						subscriptionRowActionButton(it.Name, menu)
					}
				})
			})
		})
		return
	}

	row := ui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Align(s.Center), s.Gap(8), border)
	if menu != nil {
		row.ContextMenu(menu)
		hover.bind(row, menu)
	}
	row.Children(func() {
		nameCell()
		ui.Text(costText).Style(
			s.Width(subColCost*scale), s.TextAlign(s.End), s.FontSize(rowSize), s.FontWeight(s.Semibold),
			s.FontFeatures("tnum"), s.TextColor(costColor), s.SingleLine(true), s.Ellipsis("…"), s.NoShrink(true),
		)
		ui.Text(dateText).Style(
			s.Width(nextW), s.FontSize(smallSize), s.FontFeatures("tnum"),
			s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true),
		)
		ui.Row().Style(s.Width(subColCountdown*scale), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if !inactive && it.Countdown != "" {
				subscriptionPill(it.Countdown, badgeSize, cdColor, cdColor.Alpha(0.14))
			}
		})
		ui.Row().Style(s.Width(subColStatus*scale), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			subscriptionPill(statusLabel, badgeSize, statusFG, statusBG)
		})
		if menu != nil {
			ui.Row().Style(s.Width(subColActions), s.Align(s.Center), s.Justify(s.End), s.NoShrink(true)).Children(func() {
				subscriptionRowActionButton(it.Name, menu)
			})
		}
	})
}

func subscriptionRowActionButton(name string, menu func(*ui.Menu)) {
	label := "Actions for " + name
	ui.ButtonBase().KeepFocus().Label(label).Tooltip(label).
		Style(
			s.Width(24), s.Height(22), s.Align(s.Center), s.Justify(s.Center),
			s.Radius(4), s.Cursor(s.CursorPointer), s.NoShrink(true),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		).
		Menu(menu).
		Children(func() {
			ui.Icon(subscriptionIcons().more).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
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
