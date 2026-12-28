package app

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	hideToTrayCommandID    = "window.hideToTrayForReminders"
	hideToTrayCommandTitle = "Hide to Tray for Reminders"

	enableOpenAtLoginCommandID    = "app.enableOpenAtLogin"
	enableOpenAtLoginCommandTitle = "Enable Open at Login"

	disableOpenAtLoginCommandID    = "app.disableOpenAtLogin"
	disableOpenAtLoginCommandTitle = "Disable Open at Login"
)

type reminderBackgroundOps struct {
	remindersEnabled func() bool
	hasTray          func() bool
	createTray       func(onShow, onQuit func()) error
	destroyTray      func()
	hasWindow        func(*workspace) bool
	hideWindow       func(*workspace)
	showWindow       func(*workspace)
	focusWindow      func(*workspace)
	quit             func()
	toast            func(string)
}

type openAtLoginOps struct {
	set   func(bool) error
	toast func(string)
}

func toastWith(c *ui.Context) func(string) {
	return func(msg string) {
		if c != nil && msg != "" {
			c.Toast(msg)
		}
	}
}

func (g *group) reminderBackgroundOps(c *ui.Context) reminderBackgroundOps {
	return reminderBackgroundOps{
		remindersEnabled: func() bool { return g.reminderLead() > 0 },
		hasTray:          func() bool { return g.reminderTray != nil },
		createTray: func(onShow, onQuit func()) error {
			if !mygo.App.IsReady() {
				return errors.New("system tray unavailable")
			}
			trayMenu := mygo.NewMenu([]*mygo.MenuItem{
				{Label: "Show", Click: func(*mygo.MenuItem, *mygo.Window) { onShow() }},
				mygo.Separator(),
				{Label: "Quit", Click: func(*mygo.MenuItem, *mygo.Window) { onQuit() }},
			})
			tray, err := mygo.NewTray(mygo.TrayOptions{
				ID:             "reminders",
				Icon:           reminderTrayIconPNG(),
				IconIsTemplate: true,
				ToolTip:        appName + " — Subscription Reminders",
				Menu:           trayMenu,
			})
			if err != nil {
				return err
			}
			if tray == nil {
				return errors.New("system tray unavailable")
			}
			if !tray.Visible() {
				tray.Destroy()
				return errors.New("system tray icon hidden")
			}
			tray.OnClick(onShow)
			g.reminderTray = tray
			return nil
		},
		destroyTray: g.destroyReminderTray,
		hasWindow:   func(w *workspace) bool { return w != nil && !w.closed && w.win != nil },
		hideWindow:  func(w *workspace) { w.win.Hide() },
		showWindow:  func(w *workspace) { w.win.Show() },
		focusWindow: func(w *workspace) { w.win.Focus() },
		quit: func() {
			if g.quit != nil {
				g.quit()
				return
			}
			if mygo.App.IsReady() {
				mygo.App.Quit()
			}
		},
		toast: toastWith(c),
	}
}

func (g *group) destroyReminderTray() {
	if g == nil || g.reminderTray == nil {
		return
	}
	tray := g.reminderTray
	g.reminderTray = nil
	tray.Destroy()
}

// hideToTrayForReminders hides every open note window once a native tray icon
// is available so subscription reminders continue running in the background.
func (w *workspace) hideToTrayForReminders(c *ui.Context) bool {
	if w == nil {
		return false
	}
	g := w.group()
	return g.hideToTrayForRemindersWith(g.reminderBackgroundOps(c))
}

func (g *group) hideToTrayForRemindersWith(ops reminderBackgroundOps) bool {
	if g == nil {
		return false
	}
	toast := func(msg string) {
		if ops.toast != nil {
			ops.toast(msg)
		}
	}
	if !ops.remindersEnabled() {
		toast("Enable subscription reminders in Preferences before hiding to the tray.")
		return false
	}

	var open []*workspace
	for _, w := range slices.Clone(g.windows) {
		if w.fronts() && ops.hasWindow(w) { // once per window
			open = append(open, w)
		}
	}
	if len(open) == 0 {
		toast("System tray is unavailable. Keeping windows open.")
		return false
	}

	onShow := func() { g.restoreReminderWindowsWith(ops) }
	// Restore windows before quitting so a cancelled quit never leaves the app hidden.
	onQuit := func() {
		g.restoreReminderWindowsWith(ops)
		ops.quit()
	}

	if !ops.hasTray() {
		if err := ops.createTray(onShow, onQuit); err != nil {
			toast("Could not create a system tray icon. Keeping windows open.")
			return false
		}
	}

	for _, w := range open {
		ops.hideWindow(w)
	}
	return true
}

// restoreReminderWindows removes the reminder tray icon and restores every
// open note window when hidden to the tray; it is a no-op otherwise.
func (g *group) restoreReminderWindows() {
	if g == nil {
		return
	}
	g.restoreReminderWindowsWith(g.reminderBackgroundOps(nil))
}

func (g *group) restoreReminderWindowsWith(ops reminderBackgroundOps) {
	if g == nil || !ops.hasTray() {
		return
	}
	ops.destroyTray()
	for _, w := range slices.Clone(g.windows) {
		if w.fronts() && ops.hasWindow(w) {
			ops.showWindow(w)
		}
	}
	if t := g.target(); ops.hasWindow(t) {
		ops.focusWindow(t)
	}
}

func (w *workspace) setOpenAtLogin(enable bool, c *ui.Context) bool {
	return applyOpenAtLogin(enable, testBuild, openAtLoginOps{
		set: func(on bool) error {
			if !mygo.App.IsReady() {
				return errors.New("application is not ready")
			}
			return mygo.App.SetOpenAtLogin(on)
		},
		toast: toastWith(c),
	})
}

func applyOpenAtLogin(enable, isTestBuild bool, ops openAtLoginOps) bool {
	toast := func(msg string) {
		if ops.toast != nil {
			ops.toast(msg)
		}
	}
	if isTestBuild {
		toast("Open at Login is disabled in test builds.")
		return false
	}
	if err := ops.set(enable); err != nil {
		toast("Could not update Open at Login: " + err.Error())
		return false
	}
	if enable {
		toast("Open at Login enabled.")
	} else {
		toast("Open at Login disabled.")
	}
	return true
}

// reminderTrayIconPNG draws a 32x32 monochrome page silhouette for template
// tray rendering across light and dark taskbars/menu bars.
func reminderTrayIconPNG() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ink := color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	fill := func(x0, y0, x1, y1 int) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				img.SetNRGBA(x, y, ink)
			}
		}
	}
	fill(6, 4, 26, 7)
	fill(6, 25, 26, 28)
	fill(6, 4, 9, 28)
	fill(23, 4, 26, 28)
	fill(11, 11, 21, 13)
	fill(11, 16, 21, 18)
	fill(11, 21, 18, 23)

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
