package app

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/account"
)

// accountColor is red for an expired account or one expiring today, amber
// within warn days and green otherwise.
func accountColor(left, warn int) s.Color {
	switch {
	case left <= 0:
		return s.Palette.Danger
	case left <= warn:
		return s.Palette.Warning
	default:
		return s.Palette.Success
	}
}

// accountSummary is the line under the title, e.g. "1 expired · 2 within 7 days".
func accountSummary(rep account.Report, warn int) (string, s.Color) {
	expired, soon := 0, 0
	for _, it := range rep.Items {
		switch {
		case it.Left <= 0:
			expired++
		case it.Left <= warn:
			soon++
		}
	}
	switch {
	case len(rep.Items) == 0:
		return "", s.Palette.TextMuted
	case expired > 0 && soon > 0:
		return fmt.Sprintf("%d expired or due today · %d within %d days", expired, soon, warn), s.Palette.Danger
	case expired > 0:
		return fmt.Sprintf("%d expired or due today", expired), s.Palette.Danger
	case soon > 0:
		return fmt.Sprintf("%d expiring within %d days · sign in to keep", soon, warn), s.Palette.Warning
	}
	first := rep.Items[0]
	if first.Timed {
		return fmt.Sprintf("All active · next: %s · %s", account.Name(first.Site), first.Countdown), s.Palette.TextMuted
	}
	return fmt.Sprintf("All active · next: %s in %d days", account.Name(first.Site), first.Left), s.Palette.TextMuted
}

func accountHeight(rep account.Report, size, width float32) float32 {
	if size <= 0 {
		size = 13
	}
	compact := trackerCompact(size, width)
	h := float32(48)
	if len(rep.Errors) > 0 {
		h += 18 + float32(len(rep.Errors))*18
	}
	rowH := float32(34)
	if compact {
		rowH = 50
	} else if len(rep.Items) > 0 {
		h += 24
	}
	h += float32(max(len(rep.Items), 1)) * rowH
	return h * size / 13
}

// accountView shows an account table as a card. Background clicks bubble to
// the wrapping box to edit the Markdown; buttons and row menus take their own.
func accountView(rep account.Report, warn int, size, width float32, lead int, onAction func(string, account.Item), hover *subscriptionHover) {
	if size <= 0 {
		size = 13
	}
	rowSize := max(size-0.5, 11.5)
	smallSize := max(size-1.5, 10.5)
	badgeSize := max(size-2, 10)
	compact := trackerCompact(size, width)
	scale := trackerScale(size)
	dateW := accountDateWidth(rep.Items) * scale

	ui.Column().Style(s.Width(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Radius(8), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("Accounts").Style(s.FontSize(max(size, 12)), s.FontWeight(s.Semibold), s.NoShrink(true))
					ui.Text(fmt.Sprintf("%d", len(rep.Items))).Style(s.FontSize(smallSize), s.TextColor(s.Palette.TextMuted))
				})
				if text, color := accountSummary(rep, warn); text != "" {
					ui.Text(text).Style(s.FontSize(smallSize), s.TextColor(color), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
				}
			})
			if onAction != nil {
				reminderBell("Account reminders", func() int { return lead }, "", func(action string) { onAction(action, account.Item{}) })
				ui.ButtonBase().KeepFocus().Label("Add account").Tooltip("Add account").
					Style(s.Padding(3, 8), s.Radius(5), s.Align(s.Center), s.Background(s.Palette.Background),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorPointer), s.NoShrink(true),
						s.Hover(s.Background(s.Palette.SurfaceHover))).
					OnClick(func() { onAction("add", account.Item{}) }).
					Children(func() {
						ui.Text("+ Add").Style(s.FontSize(smallSize), s.FontWeight(s.Medium), s.SingleLine(true))
					})
			}
		})
		if len(rep.Errors) > 0 {
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, 10, 8, 10)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(3), s.Radius(6),
					s.Background(s.Palette.Danger.Alpha(0.10)), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.35))).Children(func() {
					for _, msg := range rep.Errors {
						ui.Text(msg).Style(s.Width(s.Fill), s.FontSize(smallSize), s.TextColor(s.Palette.Danger))
					}
				})
			})
		}
		ui.Column().Style(s.Width(s.Fill), s.Background(s.Palette.Background), s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(s.Palette.Border)).Children(func() {
			if len(rep.Items) == 0 {
				if len(rep.Errors) == 0 {
					ui.Text("No accounts yet. Click + Add.").Style(s.Padding(8, 10), s.FontSize(smallSize), s.TextColor(s.Palette.TextMuted))
				}
				return
			}
			if !compact {
				head := s.Of(s.FontSize(badgeSize), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				ui.Row().Style(s.Width(s.Fill), s.Padding(5, 10), s.Align(s.Center), s.Gap(8), s.Background(s.Palette.Surface.Alpha(0.5))).Children(func() {
					ui.Text("Site").Style(head, s.Grow(1), s.MinWidth(0))
					ui.Text("Account").Style(head, s.Grow(1.3), s.MinWidth(0))
					ui.Text("Last access").Style(head, s.Width(dateW), s.NoShrink(true))
					ui.Text("Expires").Style(head, s.Width(dateW), s.NoShrink(true))
					ui.Text("Left").Style(head, s.Width(accColLeft*scale), s.NoShrink(true))
					if onAction != nil {
						ui.Box().Style(s.Width(subColActions), s.NoShrink(true))
					}
				})
			}
			for i, it := range rep.Items {
				accountRow(it, warn, i > 0 || !compact, compact, scale, dateW, rowSize, smallSize, badgeSize, onAction, hover)
			}
		})
	})
}

const (
	accColDate float32 = 80
	accColTime float32 = 112 // a date with HH:MM
	accColLeft float32 = 112
)

// accountDateWidth fits the date columns to the widest date.
func accountDateWidth(items []account.Item) float32 {
	if slices.ContainsFunc(items, func(it account.Item) bool { return it.Timed || len(it.LastAccess) > 10 }) {
		return accColTime
	}
	return accColDate
}

func accountRow(it account.Item, warn int, divider, compact bool, scale, dateW, rowSize, smallSize, badgeSize float32, onAction func(string, account.Item), hover *subscriptionHover) {
	color := accountColor(it.Left, warn)
	name := account.Name(it.Site)
	var border s.Attr
	if divider {
		border = s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(0.6)))
	}
	var menu func(*ui.Menu)
	if onAction != nil {
		menu = func(m *ui.Menu) { buildAccountMenu(m, it, onAction) }
	}
	siteText := func(grow float32) {
		ui.Text(name).Tooltip(it.Site).Style(s.FontSize(rowSize), s.FontWeight(s.Medium), s.SingleLine(true),
			s.Ellipsis("…"), s.Grow(grow), s.Shrink(1), s.MinWidth(0))
	}
	accountText := func(grow float32) {
		label := it.Account
		if label == "" {
			label = "—"
		}
		ui.Text(label).Style(s.FontSize(smallSize), s.TextColor(s.Palette.TextMuted), s.SingleLine(true),
			s.Ellipsis("…"), s.Grow(grow), s.Shrink(1), s.MinWidth(0))
	}
	date := s.Of(s.FontSize(smallSize), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
	if compact {
		row := ui.Column().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(3), border)
		if menu != nil {
			row.ContextMenu(menu)
			hover.bind(row, menu)
		}
		row.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				siteText(1)
				subscriptionPill(it.Countdown, badgeSize, color, color.Alpha(0.14))
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				accountText(1)
				ui.Text("until " + it.Expires).Tooltip("Last access " + it.LastAccess).Style(date)
				if menu != nil {
					subscriptionRowActionButton(name, menu)
				}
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
		siteText(1)
		accountText(1.3)
		ui.Text(it.LastAccess).Style(date, s.Width(dateW))
		ui.Text(it.Expires).Style(date, s.Width(dateW))
		ui.Row().Style(s.Width(accColLeft*scale), s.NoShrink(true)).Children(func() {
			subscriptionPill(it.Countdown, badgeSize, color, color.Alpha(0.14))
		})
		if menu != nil {
			ui.Row().Style(s.Width(subColActions), s.Justify(s.End), s.NoShrink(true)).Children(func() {
				subscriptionRowActionButton(name, menu)
			})
		}
	})
}

func buildAccountMenu(m *ui.Menu, it account.Item, onAction func(string, account.Item)) {
	m.Item("Mark accessed today").OnClick(func() { onAction("accessed", it) })
	if account.SiteURL(it.Site) != "" {
		m.Item("Open site").OnClick(func() { onAction("open", it) })
	}
	if it.Account != "" {
		m.Item("Copy account").OnClick(func() { onAction("copy", it) })
	}
	m.Separator()
	m.Item("Edit").OnClick(func() { onAction("edit", it) })
	m.Item("Delete").OnClick(func() { onAction("delete", it) })
}
