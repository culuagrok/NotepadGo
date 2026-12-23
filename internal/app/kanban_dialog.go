package app

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/kanban"
	"notepad/internal/task"
)

// kanbanDialog adds or edits one card; it fits a 340x340 sticky note.
type kanbanDialog struct {
	open    *ui.Signal[bool]
	editing *ui.Signal[bool]
	name    *ui.Signal[string]
	lane    *ui.Signal[string]
	date    *ui.Signal[string]
	clock   *ui.Signal[string]
	err     *ui.Signal[string]
	today   *ui.Signal[string]

	item  kanban.Item
	first string // the first lane, where a card with no status is
	save  func(kanban.Item) error
	lanes []string
}

// kanbanLaneKey matches lane names as the board does.
func kanbanLaneKey(name string) string {
	return strings.Join(strings.Fields(strings.ToLower(name)), " ")
}

func (d *kanbanDialog) show(it kanban.Item, lanes []string, now time.Time, save func(kanban.Item) error) {
	d.item, d.save = it, save
	d.lanes = append([]string(nil), lanes...)
	if len(d.lanes) == 0 {
		d.lanes = append(d.lanes, kanban.DefaultLanes...)
	}
	d.first = d.lanes[0]
	lane := d.first
	if it.Status != "" {
		lane = it.Status
		for _, name := range d.lanes {
			if kanbanLaneKey(name) == kanbanLaneKey(it.Status) {
				lane = name
			}
		}
	}
	d.editing.Set(it.Row != 0)
	d.name.Set(it.Name)
	date, clock, _ := strings.Cut(strings.TrimSpace(it.Due), " ")
	d.date.Set(date)
	d.clock.Set(strings.TrimSpace(clock))
	d.lane.Set(lane)
	d.today.Set(now.Format(time.DateOnly))
	d.err.Set("")
	d.open.Set(true)
}

func (d *kanbanDialog) mount() {
	d.open = ui.NewSignal(false)
	d.editing = ui.NewSignal(false)
	d.name = ui.NewSignal("")
	d.lane = ui.NewSignal("")
	d.date = ui.NewSignal("")
	d.clock = ui.NewSignal("")
	d.err = ui.NewSignal("")
	d.today = ui.NewSignal("")
	ui.Watch(d.open.Get, func(open, _ bool) {
		if !open {
			d.item, d.save = kanban.Item{}, nil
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
		// Keep the status as written while the card stays in its lane.
		lane := d.lane.Peek()
		current := it.Status
		if current == "" {
			current = d.first
		}
		if it.Row == 0 || kanbanLaneKey(lane) != kanbanLaneKey(current) {
			it.Status = lane
		}
		switch {
		case it.Name == "":
			d.err.Set("Enter what the card says.")
			return
		case clock != "" && date == "":
			d.err.Set("Enter a date for the time.")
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
		panel.Label("Card").Style(s.Width(360), s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.MaxHeight(s.Percent(100)),
			s.Padding(10, 12), s.Gap(6)).Children(func() {
			ui.Text(func() string {
				if d.editing.Get() {
					return "Edit Card"
				}
				return "Add Card"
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
			ui.ScrollView().Key("kanban-form-scroll").Style(s.Width(s.Fill), s.Shrink(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.PaddingRight(10), s.Gap(5)).Children(func() {
					field("Card", func() { input(d.name, "Card text", fixed("Write report"), true) })
					field("Lane", func() {
						ui.Select(d.lane, func() []string {
							lanes := d.lanes
							if cur := d.lane.Get(); cur != "" && !slices.Contains(lanes, cur) {
								lanes = append(append([]string(nil), lanes...), cur)
							}
							return lanes
						}).Label("Lane").OnChange(clearErr).Style(s.Width(s.Fill), s.MinWidth(0))
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						field("Due (optional)", func() { input(d.date, "Due date", d.today.Get, false) })
						field("Time (optional)", func() { input(d.clock, "Due time", fixed("HH:MM"), false) })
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
