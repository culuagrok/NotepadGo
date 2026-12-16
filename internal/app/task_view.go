package app

import (
	"fmt"
	"strconv"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/task"
)

var taskIcons = sync.OnceValue(func() (ic struct{ check, repeat *ui.SVG }) {
	svg := func(body string) *ui.SVG {
		return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16">` + body + `</svg>`))
	}
	ic.check = svg(`<path d="M3.5 8.4l3 3 6-6.4" fill="none" stroke="#000" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>`)
	ic.repeat = svg(`<path d="M3 7.2V6a2 2 0 0 1 2-2h7M10.2 2l2 2-2 2M13 8.8V10a2 2 0 0 1-2 2H4M5.8 14l-2-2 2-2" fill="none" stroke="#000" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/>`)
	return ic
})

// taskTracker carries a task card's state and callbacks.
type taskTracker struct {
	now      time.Time
	lead     int
	showDone bool
	onAction func(string, task.Item) // nil leaves the card read-only
	toggle   func()                  // shows or hides finished tasks
	hover    *subscriptionHover
}

func taskColor(level task.Level) s.Color {
	switch level {
	case task.Overdue:
		return s.Palette.Danger
	case task.Today:
		return s.Palette.Warning
	case task.Later:
		return s.Palette.Accent
	}
	return s.Palette.TextMuted
}

// taskSummary is the line under the title, e.g. "1 overdue · 2 due today".
func taskSummary(open []task.Item, total int, now time.Time) (string, s.Color) {
	overdue, today := 0, 0
	for _, it := range open {
		switch _, level := task.Left(it, now); level {
		case task.Overdue:
			overdue++
		case task.Today:
			today++
		}
	}
	switch {
	case total == 0:
		return "", s.Palette.TextMuted
	case len(open) == 0:
		return "All done", s.Palette.Success
	case overdue > 0 && today > 0:
		return fmt.Sprintf("%d overdue · %d due today", overdue, today), s.Palette.Danger
	case overdue > 0:
		return fmt.Sprintf("%d overdue", overdue), s.Palette.Danger
	case today > 0:
		return fmt.Sprintf("%d due today", today), s.Palette.Warning
	case open[0].Dated():
		return "Next: " + open[0].Name + " · " + task.When(open[0], now), s.Palette.TextMuted
	}
	return fmt.Sprintf("%d to do", len(open)), s.Palette.TextMuted
}

func taskHeight(rep task.Report, size float32, showDone bool) float32 {
	if size <= 0 {
		size = 13
	}
	h := float32(48)
	if len(rep.Errors) > 0 {
		h += 18 + float32(len(rep.Errors))*18
	}
	open, done := 0, 0
	for _, it := range rep.Items {
		if it.Completed() {
			done++
		} else {
			open++
		}
	}
	if open == 0 && len(rep.Errors) == 0 {
		h += 32
	}
	h += float32(open) * 48
	if done > 0 {
		h += 30
		if showDone {
			h += float32(done) * 34
		}
	}
	return h * size / 13
}

// taskView shows a task table as a to-do card. Background clicks bubble to
// the wrapping box to edit the Markdown; buttons and row menus take their own.
func taskView(rep task.Report, size float32, tr taskTracker) {
	if size <= 0 {
		size = 13
	}
	rowSize := max(size-0.5, 11.5)
	smallSize := max(size-1.5, 10.5)
	badgeSize := max(size-2, 10)
	open, done := rep.Open(), rep.Finished()

	ui.Column().Style(s.Width(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Radius(8), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("Tasks").Style(s.FontSize(max(size, 12)), s.FontWeight(s.Semibold), s.NoShrink(true))
					ui.Text(strconv.Itoa(len(open))).Style(s.FontSize(smallSize), s.TextColor(s.Palette.TextMuted))
				})
				if text, color := taskSummary(open, len(rep.Items), tr.now); text != "" {
					ui.Text(text).Style(s.FontSize(smallSize), s.TextColor(color), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
				}
			})
			if tr.onAction != nil {
				reminderBell("Task reminders", func() int { return tr.lead }, "Tasks remind at their due time, or 09:00", func(action string) {
					tr.onAction(action, task.Item{})
				})
				ui.ButtonBase().KeepFocus().Label("Add task").Tooltip("Add task").
					Style(s.Padding(3, 8), s.Radius(5), s.Align(s.Center), s.Background(s.Palette.Background),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorPointer), s.NoShrink(true),
						s.Hover(s.Background(s.Palette.SurfaceHover))).
					OnClick(func() { tr.onAction("add", task.Item{}) }).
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
			if len(open) == 0 && len(rep.Errors) == 0 {
				msg := "No tasks yet. Click + Add."
				if len(done) > 0 {
					msg = "All tasks done."
				}
				ui.Text(msg).Style(s.Padding(8, 10), s.FontSize(smallSize), s.TextColor(s.Palette.TextMuted))
			}
			for i, it := range open {
				taskRow(it, i > 0, rowSize, smallSize, badgeSize, tr)
			}
			if len(done) == 0 {
				return
			}
			label := "Show completed"
			if tr.showDone {
				label = "Hide completed"
			}
			toggle := ui.ButtonBase().KeepFocus().Label(label).Tooltip(label).
				Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(6), s.Align(s.Center), s.Cursor(s.CursorPointer),
					s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(0.6)),
					s.Hover(s.Background(s.Palette.SurfaceHover)))
			if tr.toggle != nil {
				toggle.OnClick(tr.toggle)
			}
			toggle.Children(func() {
				icon := peakIcons().more
				if tr.showDone {
					icon = peakIcons().less
				}
				ui.Icon(icon).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
				ui.Text(fmt.Sprintf("Completed (%d)", len(done))).Style(s.FontSize(smallSize), s.FontWeight(s.Medium),
					s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
			if tr.showDone {
				for _, it := range done {
					taskRow(it, true, rowSize, smallSize, badgeSize, tr)
				}
			}
		})
	})
}

// taskCheck is the round check box in front of a task.
func taskCheck(it task.Item, tr taskTracker) {
	done := it.Completed()
	label, action := "Complete "+it.Name, "complete"
	if done {
		label, action = "Mark "+it.Name+" not done", "reopen"
	}
	box := s.Of(s.Width(18), s.Height(18), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.BorderWidth(1.5))
	el := ui.ButtonBase().KeepFocus().Label(label).Tooltip(label)
	if done {
		el.Style(box, s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent), s.Cursor(s.CursorPointer))
	} else {
		el.Style(box, s.BorderColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
			s.Hover(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.12))))
	}
	if tr.onAction != nil {
		el.OnClick(func() { tr.onAction(action, it) })
	}
	el.Children(func() {
		if done {
			ui.Icon(taskIcons().check).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.Background))
		}
	})
}

func taskRow(it task.Item, divider bool, rowSize, smallSize, badgeSize float32, tr taskTracker) {
	var border s.Attr
	if divider {
		border = s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(0.6)))
	}
	var menu func(*ui.Menu)
	if tr.onAction != nil {
		menu = func(m *ui.Menu) { buildTaskMenu(m, it, tr.onAction) }
	}
	row := ui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Align(s.Center), s.Gap(9), border)
	if menu != nil {
		row.ContextMenu(menu)
		tr.hover.bind(row, menu)
	}
	completed := it.Completed()
	var left string
	var level task.Level
	if !completed {
		left, level = task.Left(it, tr.now)
	}
	row.Children(func() {
		taskCheck(it, tr)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			name := s.Of(s.FontSize(rowSize), s.FontWeight(s.Medium), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			if completed {
				name = s.Of(name, s.Strikethrough(true), s.TextColor(s.Palette.TextMuted), s.FontWeight(400))
			}
			ui.Text(it.Name).Tooltip(it.Name).Style(name)
			var when, repeat string
			if completed {
				if _, _, ok := task.ParseDue(it.Done, time.Local); ok {
					when = "Done " + it.Done
				}
			} else {
				when = task.When(it, tr.now)
				repeat = it.Rule.Label()
			}
			if when == "" && repeat == "" {
				return
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
				if when != "" {
					color := s.Palette.TextMuted
					if !completed {
						color = taskColor(level)
					}
					ui.Text(when).Style(s.FontSize(smallSize), s.FontFeatures("tnum"), s.TextColor(color), s.SingleLine(true), s.NoShrink(true))
				}
				if repeat != "" {
					ui.Row().Style(s.Align(s.Center), s.Gap(3), s.MinWidth(0)).Children(func() {
						ui.Icon(taskIcons().repeat).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
						ui.Text(repeat).Style(s.FontSize(smallSize), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
					})
				}
			})
		})
		if left != "" && !it.Completed() {
			color := taskColor(level)
			subscriptionPill(left, badgeSize, color, color.Alpha(0.14))
		}
		if menu != nil {
			subscriptionRowActionButton(it.Name, menu)
		}
	})
}

func buildTaskMenu(m *ui.Menu, it task.Item, onAction func(string, task.Item)) {
	if it.Completed() {
		m.Item("Mark not done").OnClick(func() { onAction("reopen", it) })
	} else if it.Rule.Unit != "" {
		m.Item("Complete · next " + it.Rule.Label()).OnClick(func() { onAction("complete", it) })
	} else {
		m.Item("Complete").OnClick(func() { onAction("complete", it) })
	}
	m.Separator()
	m.Item("Edit").OnClick(func() { onAction("edit", it) })
	m.Item("Delete").OnClick(func() { onAction("delete", it) })
}
