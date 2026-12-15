package app

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/task"
)

// taskRepeats are the dialog's repeat choices and what each writes.
var taskRepeats = []struct{ label, value string }{
	{"Does not repeat", ""},
	{"Daily", "daily"},
	{"Weekdays", "weekdays"},
	{"Weekly", "weekly"},
	{"Monthly", "monthly"},
	{"Yearly", "yearly"},
}

// taskDialog adds or edits one task row; it fits a 340x340 sticky note.
type taskDialog struct {
	open    *ui.Signal[bool]
	editing *ui.Signal[bool]
	name    *ui.Signal[string]
	date    *ui.Signal[string]
	clock   *ui.Signal[string]
	repeat  *ui.Signal[string]
	err     *ui.Signal[string]
	today   *ui.Signal[string]

	item    task.Item
	save    func(task.Item) error
	choices []string
}

func (d *taskDialog) show(it task.Item, now time.Time, save func(task.Item) error) {
	d.item, d.save = it, save
	d.editing.Set(it.Row != 0)
	d.name.Set(it.Name)
	date, clock, _ := strings.Cut(strings.TrimSpace(it.Due), " ")
	d.date.Set(date)
	d.clock.Set(strings.TrimSpace(clock))
	labels := make([]string, 0, len(taskRepeats)+1)
	label := ""
	for _, r := range taskRepeats {
		labels = append(labels, r.label)
		if rule, _ := task.ParseRule(r.value); rule == it.Rule {
			label = r.label
		}
	}
	if label == "" {
		// Keep a custom rule such as "every 2 weeks" as written.
		label = it.Repeat
		labels = append(labels, label)
	}
	d.choices = labels
	d.repeat.Set(label)
	d.today.Set(now.Format(time.DateOnly))
	d.err.Set("")
	d.open.Set(true)
}

func (d *taskDialog) mount() {
	d.open = ui.NewSignal(false)
	d.editing = ui.NewSignal(false)
	d.name = ui.NewSignal("")
	d.date = ui.NewSignal("")
	d.clock = ui.NewSignal("")
	d.repeat = ui.NewSignal(taskRepeats[0].label)
	d.choices = []string{taskRepeats[0].label}
	d.err = ui.NewSignal("")
	d.today = ui.NewSignal("")
	ui.Watch(d.open.Get, func(open, _ bool) {
		if !open {
			d.item, d.save = task.Item{}, nil
		}
	})
	clearErr := func() {
		if d.err.Peek() != "" {
			d.err.Set("")
		}
	}
	submit := func() {
		it := d.item
		it.Name = strings.TrimSpace(d.name.Peek())
		date, clock := strings.TrimSpace(d.date.Peek()), strings.TrimSpace(d.clock.Peek())
		it.Repeat = d.repeat.Peek()
		if i := slices.IndexFunc(taskRepeats, func(r struct{ label, value string }) bool { return r.label == it.Repeat }); i >= 0 {
			it.Repeat = taskRepeats[i].value
		}
		switch {
		case it.Name == "":
			d.err.Set("Enter what to do.")
			return
		case clock != "" && date == "":
			d.err.Set("Enter a date for the time.")
			return
		case it.Repeat != "" && date == "":
			d.err.Set("Enter a date for a repeating task.")
			return
		}
		it.Due = date
		if clock != "" {
			it.Due += " " + clock
		}
		if it.Due != "" {
			if _, _, ok := task.ParseDue(it.Due, time.Local); !ok {
				d.err.Set("Enter the date as YYYY-MM-DD and the time as HH:MM.")
				return
			}
		}
		if d.save != nil {
			if err := d.save(it); err != nil {
				d.err.Set(err.Error())
				return
			}
		}
		d.open.Set(false)
	}
	ui.Dialog(d.open, func(panel ui.Element) {
		panel.Label("Task").Style(s.Width(360), s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.MaxHeight(s.Percent(100)),
			s.Padding(10, 12), s.Gap(6)).Children(func() {
			ui.Text(func() string {
				if d.editing.Get() {
					return "Edit Task"
				}
				return "Add Task"
			}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.NoShrink(true))
			field := func(label string, control func()) {
				ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Grow(1)).Children(func() {
					ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
					control()
				})
			}
			input := func(sig *ui.Signal[string], label string, placeholder func() string, focus bool) {
				el := ui.TextInput(sig).Placeholder(placeholder).OnChange(clearErr).OnSubmit(submit).Label(label).
					Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(4, 8))
				if focus {
					el.AutoFocus()
				}
			}
			fixed := func(v string) func() string { return func() string { return v } }
			ui.ScrollView().Key("task-form-scroll").Style(s.Width(s.Fill), s.Shrink(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.PaddingRight(10), s.Gap(5)).Children(func() {
					field("Task", func() { input(d.name, "Task name", fixed("Pay rent"), true) })
					ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						field("Date", func() { input(d.date, "Due date", d.today.Get, false) })
						field("Time (optional)", func() { input(d.clock, "Due time", fixed("HH:MM"), false) })
					})
					field("Repeat", func() {
						ui.Select(d.repeat, func() []string { return d.choices }).Label("Repeat").OnChange(clearErr).Style(s.Width(s.Fill), s.MinWidth(0))
					})
				})
			})
			ui.Show(func() bool { return d.err.Get() != "" }, func() {
				ui.Box().Style(s.Width(s.Fill), s.MaxHeight(52), s.Overflow(s.Scroll), s.Padding(5, 8), s.Radius(6),
					s.Background(s.Palette.Danger.Alpha(0.12)), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.35)), s.NoShrink(true)).
					Children(func() { ui.Text(d.err.Get).Style(s.FontSize(12), s.TextColor(s.Palette.Danger)) })
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End), s.NoShrink(true)).Children(func() {
				ui.Button("Cancel").OnClick(func() { d.open.Set(false) })
				ui.PrimaryButton("Save").OnClick(submit)
			})
		})
	})
}
