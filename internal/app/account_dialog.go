package app

import (
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/account"
)

// accountDialog adds or edits one account row; it fits a 340x340 sticky note.
type accountDialog struct {
	open    *ui.Signal[bool]
	editing *ui.Signal[bool]
	site    *ui.Signal[string]
	login   *ui.Signal[string]
	last    *ui.Signal[string]
	days    *ui.Signal[string]
	err     *ui.Signal[string]

	row  int
	save func(account.Item) error
}

func (d *accountDialog) show(it account.Item, save func(account.Item) error) {
	d.row, d.save = it.Row, save
	d.editing.Set(it.Row != 0)
	d.site.Set(it.Site)
	d.login.Set(it.Account)
	d.last.Set(it.LastAccess)
	days := ""
	if it.Days > 0 {
		days = strconv.Itoa(it.Days)
	}
	d.days.Set(days)
	d.err.Set("")
	d.open.Set(true)
}

func (d *accountDialog) mount() {
	d.open = ui.NewSignal(false)
	d.editing = ui.NewSignal(false)
	d.site = ui.NewSignal("")
	d.login = ui.NewSignal("")
	d.last = ui.NewSignal("")
	d.days = ui.NewSignal("")
	d.err = ui.NewSignal("")
	ui.Watch(d.open.Get, func(open, _ bool) {
		if !open {
			d.row, d.save = 0, nil
		}
	})
	clearErr := func() {
		if d.err.Peek() != "" {
			d.err.Set("")
		}
	}
	submit := func() {
		days, err := strconv.Atoi(strings.TrimSpace(d.days.Peek()))
		if err != nil || days < 1 {
			d.err.Set("Enter how many days without a sign-in close the account, such as 90.")
			return
		}
		it := account.Item{Row: d.row, Site: strings.TrimSpace(d.site.Peek()), Account: strings.TrimSpace(d.login.Peek()),
			LastAccess: strings.TrimSpace(d.last.Peek()), Days: days}
		if it.Site == "" {
			d.err.Set("Enter a site, such as https://filen.io.")
			return
		}
		if _, _, _, ok := account.ParseAccess(it.LastAccess, time.Local); !ok {
			d.err.Set("Enter the last access as YYYY-MM-DD, optionally with a time: YYYY-MM-DD HH:MM.")
			return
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
		panel.Label("Account").Style(s.Width(360), s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.MaxHeight(s.Percent(100)),
			s.Padding(10, 12), s.Gap(6)).Children(func() {
			ui.Text(func() string {
				if d.editing.Get() {
					return "Edit Account"
				}
				return "Add Account"
			}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.NoShrink(true))
			field := func(label string, control func()) {
				ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Grow(1)).Children(func() {
					ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
					control()
				})
			}
			input := func(sig *ui.Signal[string], label, placeholder string, focus bool) {
				el := ui.TextInput(sig).Placeholder(placeholder).OnChange(clearErr).OnSubmit(submit).Label(label).
					Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(4, 8))
				if focus {
					el.AutoFocus()
				}
			}
			ui.ScrollView().Key("account-form-scroll").Style(s.Width(s.Fill), s.Shrink(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.PaddingRight(10), s.Gap(5)).Children(func() {
					field("Site", func() { input(d.site, "Site address", "https://filen.io", true) })
					field("Account", func() { input(d.login, "Account login", "name@example.com", false) })
					ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						field("Last access", func() { input(d.last, "Last access date", "YYYY-MM-DD", false) })
						field("Expires after (days)", func() { input(d.days, "Days until expiry", "90", false) })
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
