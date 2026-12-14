package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

func TestSubscriptionStickyMidnight(t *testing.T) {
	const src = "My subscriptions\n\n<!-- subscriptions -->\n\n" +
		"| Name | Price | Currency | Cycle | Next | Status |\n" +
		"| --- | --- | --- | --- | --- | --- |\n" +
		"| Music | 9.99 | USD | monthly | 2027-01-01 | active |\n" +
		"| Storage | 120 | USD | yearly | 2027-01-03 | active |\n" +
		"| Hosting | 150000 | VND | monthly | 2027-01-14 | active |\n\n"
	w := newGroup(nil).newWorkspace()
	n := testNote(t, filepath.Join(t.TempDir(), "subscriptions.md"), src)
	sticky := w.noteWith(n)
	tt := ui.NewTesterWith(sticky.view, 340, 340, ui.TesterOptions{
		Now: time.Date(2026, 12, 31, 23, 59, 58, 0, time.Local),
	})
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	check := func(want string) {
		t.Helper()
		if !strings.Contains(strings.Join(tt.Texts(), " "), want) {
			t.Fatalf("missing %q in sticky note: %q", want, tt.Texts())
		}
	}
	check("Tomorrow")
	check("19.99")
	if path := os.Getenv("NOTEPAD_SUBSCRIPTION_SNAPSHOT"); path != "" {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	tt.Advance(3 * time.Second)
	tt.Frame()
	check("Today")
	if n.code.Buffer.String() != src || n.edited {
		t.Fatal("updating countdown edited Markdown")
	}
}

// Each redraw replaces the previous timer. Leaving the preview cancels it.
func TestSubscriptionDayLifecycle(t *testing.T) {
	on := ui.NewSignal(true)
	version := ui.NewSignal(0)
	changes := 0
	tt := ui.NewTesterWith(func() {
		ui.Effect(func() {
			if on.Get() {
				version.Get()
				watchSubscriptionDay(ui.Current().Now().Local(), func() {
					changes++
					version.Update(func(n int) int { return n + 1 })
				})
			}
		})
	}, 340, 340, ui.TesterOptions{Now: time.Date(2026, 12, 31, 23, 58, 59, 0, time.Local)})
	defer tt.Close()
	tt.Frame()
	version.Set(1)
	tt.Frame()
	if tt.Timers() != 1 {
		t.Fatalf("after redraw: %d timers", tt.Timers())
	}
	tt.Advance(time.Minute)
	if changes != 0 {
		t.Fatal("preview refreshed before midnight")
	}
	tt.Advance(2 * time.Second)
	if changes != 1 || tt.Timers() != 1 {
		t.Fatalf("after midnight: %d changes, %d timers", changes, tt.Timers())
	}
	on.Set(false)
	tt.Frame()
	if tt.Timers() != 0 {
		t.Fatalf("after closing: %d timers", tt.Timers())
	}
}

// A restored note starts with its caret on the first line. An inserted
// tracker should already be visible before the user clicks anything.
func TestSubscriptionStickyRestore(t *testing.T) {
	session := newSession(filepath.Join(t.TempDir(), "Session"))
	desk := newGroup(session).newWorkspace()
	n := newNote("", untitledFile(), textfile.Stamp{})
	sticky := desk.noteWith(n)
	tt := ui.NewTester(sticky.view, 340, 340)
	defer tt.Close()
	tt.Frame()
	runPalette(t, tt, "insert subscription tracker")
	tt.Frame()
	if !tt.HasText("Subscriptions") {
		t.Fatalf("after insert: %q", tt.Texts())
	}
	if err := sticky.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	restored := newGroup(session)
	restored.newWorkspace().restore()
	for _, w := range restored.windows {
		if !w.sticky {
			continue
		}
		view := ui.NewTester(w.view, 340, 340)
		defer view.Close()
		view.Frame()
		view.Frame()
		if !view.HasText("Subscriptions") {
			t.Fatalf("after restart: %q", view.Texts())
		}
		return
	}
	t.Fatal("missing sticky note after restart")
}
