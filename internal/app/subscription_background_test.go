package app

import (
	"bytes"
	"errors"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestHideToTrayForRemindersGuards(t *testing.T) {
	t.Run("reminders disabled", func(t *testing.T) {
		g := newGroup(nil)
		w := g.newWorkspace()
		var toasts []string
		trayCreated, hidden := false, 0

		ok := g.hideToTrayForRemindersWith(reminderBackgroundOps{
			remindersEnabled: func() bool { return false },
			hasTray:          func() bool { return false },
			createTray:       func(_, _ func()) error { trayCreated = true; return nil },
			hasWindow:        func(o *workspace) bool { return o == w },
			hideWindow:       func(*workspace) { hidden++ },
			toast:            func(msg string) { toasts = append(toasts, msg) },
		})

		if ok || trayCreated || hidden != 0 || len(toasts) != 1 || !strings.Contains(toasts[0], "reminders") {
			t.Fatalf("ok=%v trayCreated=%v hidden=%d toasts=%q", ok, trayCreated, hidden, toasts)
		}
	})

	t.Run("tray unavailable leaves windows visible", func(t *testing.T) {
		g := newGroup(nil)
		w1, w2 := g.newWorkspace(), g.newWorkspace()
		var toasts []string
		hidden := 0

		ok := g.hideToTrayForRemindersWith(reminderBackgroundOps{
			remindersEnabled: func() bool { return true },
			hasTray:          func() bool { return false },
			createTray:       func(_, _ func()) error { return errors.New("no tray") },
			hasWindow:        func(o *workspace) bool { return o == w1 || o == w2 },
			hideWindow:       func(*workspace) { hidden++ },
			toast:            func(msg string) { toasts = append(toasts, msg) },
		})

		if ok || hidden != 0 || len(toasts) != 1 || !strings.Contains(toasts[0], "tray") {
			t.Fatalf("ok=%v hidden=%d toasts=%q", ok, hidden, toasts)
		}
	})

	t.Run("no open windows skips tray creation", func(t *testing.T) {
		g := newGroup(nil)
		g.newWorkspace()
		var toasts []string
		trayCreated := false

		ok := g.hideToTrayForRemindersWith(reminderBackgroundOps{
			remindersEnabled: func() bool { return true },
			hasTray:          func() bool { return false },
			createTray:       func(_, _ func()) error { trayCreated = true; return nil },
			hasWindow:        func(*workspace) bool { return false },
			toast:            func(msg string) { toasts = append(toasts, msg) },
		})

		if ok || trayCreated || len(toasts) != 1 {
			t.Fatalf("ok=%v trayCreated=%v toasts=%q", ok, trayCreated, toasts)
		}
	})
}

func TestHideToTrayRestoreAndQuitLifecycle(t *testing.T) {
	g := newGroup(nil)
	desk := g.newWorkspace()
	sticky := g.newWorkspace()
	sticky.sticky = true
	closed := g.newWorkspace()
	closed.closed = true
	g.focus(sticky)

	trayActive := false
	trayCreates, trayDestroys, quits := 0, 0, 0
	var events []string
	var onShow, onQuit func()

	nameOf := func(w *workspace) string {
		if w == desk {
			return "desk"
		}
		return "sticky"
	}

	ops := reminderBackgroundOps{
		remindersEnabled: func() bool { return true },
		hasTray:          func() bool { return trayActive },
		createTray: func(showFn, quitFn func()) error {
			trayCreates++
			trayActive = true
			onShow, onQuit = showFn, quitFn
			events = append(events, "tray:create")
			return nil
		},
		destroyTray: func() {
			trayActive = false
			trayDestroys++
			events = append(events, "tray:destroy")
		},
		hasWindow:   func(w *workspace) bool { return w != nil && !w.closed },
		hideWindow:  func(w *workspace) { events = append(events, "hide:"+nameOf(w)) },
		showWindow:  func(w *workspace) { events = append(events, "show:"+nameOf(w)) },
		focusWindow: func(w *workspace) { events = append(events, "focus:"+nameOf(w)) },
		quit:        func() { quits++; events = append(events, "quit") },
	}

	// Restore with no tray active is a strict no-op (does not reveal all windows).
	g.restoreReminderWindowsWith(ops)
	if len(events) != 0 || trayDestroys != 0 {
		t.Fatalf("restore without tray touched windows: destroys=%d events=%v", trayDestroys, events)
	}

	if !g.hideToTrayForRemindersWith(ops) {
		t.Fatal("first hide failed")
	}
	if !slices.Equal(events, []string{"tray:create", "hide:desk", "hide:sticky"}) {
		t.Fatalf("hide events = %v", events)
	}

	// Hiding again while tray already exists reuses it.
	events = nil
	if !g.hideToTrayForRemindersWith(ops) || trayCreates != 1 || !slices.Equal(events, []string{"hide:desk", "hide:sticky"}) {
		t.Fatalf("repeat hide: creates=%d events=%v", trayCreates, events)
	}

	// Clicking tray / Show destroys tray, restores all open windows, and focuses target.
	events = nil
	onShow()
	wantRestore := []string{"tray:destroy", "show:desk", "show:sticky", "focus:sticky"}
	if trayActive || trayDestroys != 1 || !slices.Equal(events, wantRestore) {
		t.Fatalf("restore: active=%v destroys=%d events=%v", trayActive, trayDestroys, events)
	}

	// Subsequent restore with tray gone is a no-op.
	events = nil
	g.restoreReminderWindowsWith(ops)
	if len(events) != 0 || trayDestroys != 1 {
		t.Fatalf("second restore touched windows: destroys=%d events=%v", trayDestroys, events)
	}

	// Tray Quit restores windows and removes tray BEFORE calling quit (safe if quit is cancelled).
	events = nil
	if !g.hideToTrayForRemindersWith(ops) || trayCreates != 2 {
		t.Fatalf("second hide: creates=%d", trayCreates)
	}
	events = nil
	onQuit()
	wantQuit := []string{"tray:destroy", "show:desk", "show:sticky", "focus:sticky", "quit"}
	if trayActive || trayDestroys != 2 || quits != 1 || !slices.Equal(events, wantQuit) {
		t.Fatalf("tray quit: active=%v destroys=%d quits=%d events=%v", trayActive, trayDestroys, quits, events)
	}
}

func TestOpenAtLoginCommands(t *testing.T) {
	t.Run("enable and disable", func(t *testing.T) {
		var calls []bool
		var toasts []string
		ops := openAtLoginOps{
			set:   func(on bool) error { calls = append(calls, on); return nil },
			toast: func(msg string) { toasts = append(toasts, msg) },
		}

		if !applyOpenAtLogin(true, false, ops) || !applyOpenAtLogin(false, false, ops) {
			t.Fatal("enable/disable failed")
		}
		if !slices.Equal(calls, []bool{true, false}) {
			t.Fatalf("calls = %v, want [true false]", calls)
		}
		if len(toasts) != 2 || !strings.Contains(toasts[0], "enabled") || !strings.Contains(toasts[1], "disabled") {
			t.Fatalf("toasts = %q", toasts)
		}
	})

	t.Run("error reports toast", func(t *testing.T) {
		var toasts []string
		ok := applyOpenAtLogin(true, false, openAtLoginOps{
			set:   func(bool) error { return errors.New("permission denied") },
			toast: func(msg string) { toasts = append(toasts, msg) },
		})
		if ok || len(toasts) != 1 || !strings.Contains(toasts[0], "permission denied") {
			t.Fatalf("ok=%v toasts=%q", ok, toasts)
		}
	})

	t.Run("blocked in testBuild", func(t *testing.T) {
		called := false
		var toasts []string
		ops := openAtLoginOps{
			set:   func(bool) error { called = true; return nil },
			toast: func(msg string) { toasts = append(toasts, msg) },
		}
		if applyOpenAtLogin(true, true, ops) || applyOpenAtLogin(false, true, ops) || called || len(toasts) != 2 {
			t.Fatalf("testBuild guard failed: called=%v toasts=%q", called, toasts)
		}
	})
}

func TestBackgroundCommandsInPalette(t *testing.T) {
	km := newKeymap()
	info, ok := km.info[hideToTrayCommandID]
	if !ok || info.title != hideToTrayCommandTitle || info.scope != "window" {
		t.Fatalf("hide command catalog = %+v (ok=%v)", info, ok)
	}
	for _, want := range []struct{ id, title string }{
		{enableOpenAtLoginCommandID, enableOpenAtLoginCommandTitle},
		{disableOpenAtLoginCommandID, disableOpenAtLoginCommandTitle},
	} {
		entry, exists := km.info[want.id]
		if testBuild {
			if exists {
				t.Fatalf("Open at Login command %q exposed in testBuild", want.id)
			}
			continue
		}
		if !exists || entry.title != want.title || entry.scope != "window" {
			t.Fatalf("login command %q = %+v (ok=%v)", want.id, entry, exists)
		}
	}

	w := newGroup(nil).newWorkspace()
	w.newTab()
	tt := ui.NewTester(w.view, 900, 520)
	defer tt.Close()
	tt.Frame()

	runPalette(t, tt, "hide to tray for reminders")
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), " "), "Enable subscription reminders") {
		t.Fatalf("expected toast when reminders disabled: %q", tt.Texts())
	}
	if w.group().reminderTray != nil {
		t.Fatal("tray created when reminders were disabled")
	}
}

func TestReminderTrayIconPNG(t *testing.T) {
	img, err := png.Decode(bytes.NewReader(reminderTrayIconPNG()))
	if err != nil {
		t.Fatalf("decode tray icon: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Fatalf("bounds = %v, want 32x32", b)
	}
}
