package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/subscription"
)

var (
	subscriptionCycleOptions  = []string{"weekly", "monthly", "quarterly", "yearly", "free"}
	subscriptionStatusOptions = []string{"active", "trial", "paused", "cancelled"}
)

// subscriptionDialog manages a compact modal dialog for adding or editing a
// subscription item in both regular editors and 340x340 sticky notes.
type subscriptionDialog struct {
	insights  *ui.Signal[*insightsSource]
	open      *ui.Signal[bool]
	editing   *ui.Signal[bool]
	name      *ui.Signal[string]
	price     *ui.Signal[string]
	currency  *ui.Signal[string]
	cycle     *ui.Signal[string]
	next      *ui.Signal[string]
	status    *ui.Signal[string]
	url       *ui.Signal[string]
	autoRenew *ui.Signal[bool]
	err       *ui.Signal[string]

	row    int
	anchor int
	save   func(subscription.Item) error
}

func (d *subscriptionDialog) init() {
	if d.open != nil {
		return
	}
	d.open = ui.NewSignal(false)
	d.editing = ui.NewSignal(false)
	d.name = ui.NewSignal("")
	d.price = ui.NewSignal("")
	d.currency = ui.NewSignal("")
	d.cycle = ui.NewSignal("monthly")
	d.next = ui.NewSignal("")
	d.status = ui.NewSignal("active")
	d.url = ui.NewSignal("")
	d.autoRenew = ui.NewSignal(false)
	d.err = ui.NewSignal("")
}

func (d *subscriptionDialog) reset() {
	d.row = 0
	d.anchor = 0
	d.save = nil
	d.editing.Set(false)
	d.name.Set("")
	d.price.Set("")
	d.currency.Set("")
	d.cycle.Set("monthly")
	d.next.Set("")
	d.status.Set("active")
	d.url.Set("")
	d.autoRenew.Set(false)
	d.err.Set("")
}

// show opens the dialog populated with it. A zero it.Row opens in Add mode;
// a non-zero it.Row opens in Edit mode and preserves Row and Anchor on save.
func (d *subscriptionDialog) show(it subscription.Item, save func(subscription.Item) error) {
	d.init()
	d.row = it.Row
	d.anchor = it.Anchor
	d.save = save

	cycle := it.Cycle
	if cycle == "" {
		cycle = "monthly"
	}
	status := it.Status
	if status == "" {
		status = "active"
	}

	d.editing.Set(it.Row != 0)
	d.name.Set(it.Name)
	d.price.Set(it.Price)
	d.currency.Set(it.Currency)
	d.cycle.Set(cycle)
	d.next.Set(it.Next)
	d.status.Set(status)
	d.url.Set(it.URL)
	d.autoRenew.Set(it.AutoRenew)
	d.err.Set("")
	d.open.Set(true)
}

// mount initializes dialog state and registers the modal dialog overlay once
// during editorPane construction.
func (d *subscriptionDialog) mount() {
	d.init()
	ui.Watch(d.open.Get, func(open, _ bool) {
		if !open {
			d.reset()
		}
	})

	clearErr := func() {
		if d.err.Peek() != "" {
			d.err.Set("")
		}
	}
	submit := func() {
		it := subscription.Item{
			Row:       d.row,
			Name:      strings.TrimSpace(d.name.Peek()),
			Price:     strings.TrimSpace(d.price.Peek()),
			Currency:  strings.TrimSpace(d.currency.Peek()),
			Cycle:     d.cycle.Peek(),
			Next:      strings.TrimSpace(d.next.Peek()),
			Status:    d.status.Peek(),
			URL:       strings.TrimSpace(d.url.Peek()),
			AutoRenew: d.autoRenew.Peek(),
			Anchor:    d.anchor,
		}
		if d.save != nil {
			if err := d.save(it); err != nil {
				d.err.Set(err.Error())
				return
			}
		}
		d.err.Set("")
		d.open.Set(false)
	}

	ui.Dialog(d.open, func(panel ui.Element) {
		panel.Label("Subscription").Style(
			s.Width(380),
			s.MinWidth(0),
			s.MaxWidth(s.Percent(100)),
			s.MaxHeight(s.Percent(100)),
			s.Padding(10, 12),
			s.Gap(6),
		).Children(func() {
			ui.Text(func() string {
				if d.editing.Get() {
					return "Edit Subscription"
				}
				return "Add Subscription"
			}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.NoShrink(true))

			field := func(label string, grow bool, w float32, control func()) {
				col := ui.Column().Style(s.Gap(2), s.MinWidth(0))
				switch {
				case grow:
					col.Style(s.Grow(1))
				case w > 0:
					col.Style(s.Width(w), s.NoShrink(true))
				default:
					col.Style(s.Width(s.Fill))
				}
				col.Children(func() {
					ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
					control()
				})
			}
			compactControl := s.Of(s.Width(s.Fill), s.MinWidth(0), s.Padding(4, 8))
			textInput := func(sig *ui.Signal[string], label, placeholder string, autoFocus bool) ui.Element {
				el := ui.TextInput(sig).
					Placeholder(placeholder).
					OnChange(clearErr).
					OnSubmit(submit).
					Label(label).
					Style(compactControl)
				if autoFocus {
					el.AutoFocus()
				}
				return el
			}

			ui.ScrollView().Key("subscription-form-scroll").Style(
				s.Width(s.Fill),
				s.Shrink(1),
				s.MinHeight(0),
			).Children(func() {
				// Reserve right padding so the overlay scrollbar never overlaps input edges.
				ui.Column().Style(s.Width(s.Fill), s.PaddingRight(10), s.Gap(5)).Children(func() {
					field("Name", false, 0, func() {
						textInput(d.name, "Name", "Cloud Storage", true)
					})

					ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						field("Price", true, 0, func() {
							textInput(d.price, "Price", "9.99", false)
						})
						field("Currency", false, 78, func() {
							textInput(d.currency, "Currency", "USD", false)
						})
					})

					ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						field("Cycle", true, 0, func() {
							ui.Select(d.cycle, subscriptionCycleOptions).
								Label("Cycle").
								OnChange(clearErr).
								Style(compactControl)
						})
						field("Status", true, 0, func() {
							ui.Select(d.status, subscriptionStatusOptions).
								Label("Status").
								OnChange(clearErr).
								Style(compactControl)
						})
					})

					field("Next", false, 0, func() {
						textInput(d.next, "Next", "YYYY-MM-DD or YYYY-MM-DD HH:MM", false)
					})

					field("URL", false, 0, func() {
						textInput(d.url, "URL", "https://...", false)
					})

					ui.Checkbox(d.autoRenew, "Auto-renew").OnChange(clearErr)
				})
			})

			ui.Show(func() bool { return d.err.Get() != "" }, func() {
				// Cap error height and scroll internally so oversized errors cannot push Save/Cancel off-screen.
				ui.Box().Style(
					s.Width(s.Fill),
					s.MaxHeight(52),
					s.Overflow(s.Scroll),
					s.Padding(5, 8),
					s.Radius(6),
					s.Background(s.Palette.Danger.Alpha(0.12)),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Danger.Alpha(0.35)),
					s.NoShrink(true),
				).Children(func() {
					ui.Text(d.err.Get).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End), s.NoShrink(true)).Children(func() {
				ui.Button("Cancel").OnClick(func() { d.open.Set(false) })
				ui.PrimaryButton("Save").OnClick(submit)
			})
		})
	})
}
