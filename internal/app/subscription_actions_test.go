package app

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const actionExample = "\n<!-- subscriptions -->\n\n" +
	"| Name | Price | Currency | Cycle | Next | Status | URL | AutoRenew |\n" +
	"| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
	"| Hosting | 150000 | VND | monthly | 2027-02-15 | active | | no |\n" +
	"| Music | 9.99 | USD | monthly | 2027-01-31 | trial | https://example.org/manage | yes |\n\nAfter the table"

func actionTracker(t *testing.T, sticky bool) (*note, *ui.Tester) {
	t.Helper()
	n := testNote(t, filepath.Join(t.TempDir(), "subscriptions.md"), actionExample)
	w := newGroup(nil).newWorkspace()
	w.sticky = sticky
	w.add(n, false)
	var width, height float32 = 920, 510
	if sticky {
		width, height = 340, 340
	}
	tt := ui.NewTesterWith(w.view, width, height, ui.TesterOptions{Now: time.Date(2027, 1, 30, 10, 0, 0, 0, time.Local)})
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.Frame()
	return n, tt
}

func trackerClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	var err error
	if len(tt.Menu()) != 0 {
		err = tt.ChooseMenuItem(label)
	} else {
		err = tt.Click(label)
	}
	if err != nil {
		t.Fatalf("click %q: %v; %q", label, err, tt.Texts())
	}
	tt.Frame()
	tt.Frame()
}

func trackerSnapshot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if path := os.Getenv("NOTEPAD_TRACKER_DIR"); path != "" {
		f, err := os.Create(filepath.Join(path, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTrackerStickyActions(t *testing.T) {
	n, tt := actionTracker(t, true)
	trackerSnapshot(t, tt, "compact")
	click := func(label string) { t.Helper(); trackerClick(t, tt, label) }
	click("Actions for Music")
	click("Mark as paid")
	paid := n.code.Buffer.String()
	if !strings.Contains(paid, "2027-02-28 | active") || !strings.Contains(paid, "| 31 |") || !strings.HasSuffix(paid, "\n\nAfter the table") {
		t.Fatalf("paid: %q", paid)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if n.code.Buffer.String() != actionExample {
		t.Fatalf("undo: %q", n.code.Buffer.String())
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	tt.Frame()
	if n.code.Buffer.String() != paid {
		t.Fatalf("redo: %q", n.code.Buffer.String())
	}
	for _, action := range []string{"Pause", "Resume", "Cancel subscription", "Delete"} {
		click("Actions for Music")
		click(action)
		text := n.code.Buffer.String()
		switch action {
		case "Pause":
			if !strings.Contains(text, "2027-02-28 | paused") {
				t.Fatal(text)
			}
		case "Resume":
			if text != paid {
				t.Fatal(text)
			}
		case "Cancel subscription":
			if !strings.Contains(text, "2027-02-28 | cancelled") || strings.Contains(text, "| yes |") {
				t.Fatal(text)
			}
		case "Delete":
			if strings.Contains(text, "Music") || !strings.Contains(text, "Hosting") {
				t.Fatal(text)
			}
		}
	}
}

func TestTrackerDashboardInteractions(t *testing.T) {
	n, tt := actionTracker(t, false)
	trackerSnapshot(t, tt, "dashboard")
	click := func(label string) { t.Helper(); trackerClick(t, tt, label) }
	rect, found := tt.Find("Music")
	if !found {
		t.Fatal(tt.Texts())
	}
	tt.RightClickAt(rect.Center())
	tt.Frame()
	if !slices.Contains(tt.Menu(), "Manage subscription") {
		t.Fatalf("right click at %v opened %q", rect.Center(), tt.Menu())
	}
	click("Manage subscription")
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != "https://example.org/manage" || n.edited {
		t.Fatalf("manage: %v", urls)
	}
	click("Actions for Music")
	click("Edit")
	trackerSnapshot(t, tt, "edit")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Audio")
	click("Save")
	if text := n.code.Buffer.String(); text != strings.Replace(actionExample, "Music", "Audio", 1) {
		t.Fatalf("edit: %q", text)
	}
}

func TestTrackerAddFromSticky(t *testing.T) {
	n, tt := actionTracker(t, true)
	trackerClick(t, tt, "Add subscription")
	trackerSnapshot(t, tt, "form")
	tt.Type("Books")
	tt.Key(0, ui.KeyTab)
	tt.Type("5")
	trackerClick(t, tt, "Save")
	if text := n.code.Buffer.String(); !strings.Contains(text, "| Books | 5 | USD | monthly | 2027-01-30 | active |") || !strings.HasSuffix(text, "\n\nAfter the table") {
		t.Fatalf("add: %q %q", text, tt.Texts())
	}
}

func TestTrackerStaleForm(t *testing.T) {
	n, tt := actionTracker(t, true)
	trackerClick(t, tt, "Add subscription")
	tt.Type("Old edit")
	tt.Key(0, ui.KeyTab)
	tt.Type("1")
	newer := "Another edit\n" + actionExample
	n.setText(newer)
	tt.Frame()
	trackerClick(t, tt, "Save")
	if n.code.Buffer.String() != newer || !tt.HasText("The note changed. Reopen the tracker.") {
		t.Fatalf("stale save: %q %q", n.code.Buffer.String(), tt.Texts())
	}
}

func TestTrackerLastRowAndNewRow(t *testing.T) {
	n, tt := actionTracker(t, true)
	for _, name := range []string{"Music", "Hosting"} {
		trackerClick(t, tt, "Actions for "+name)
		trackerClick(t, tt, "Delete")
	}
	if want := actionExample[:strings.Index(actionExample, "\n| Hosting")] + "\n\nAfter the table"; n.code.Buffer.String() != want {
		t.Fatal(n.code.Buffer.String())
	}
	trackerClick(t, tt, "Add subscription")
	tt.Type("New")
	tt.Key(0, ui.KeyTab)
	tt.Type("7")
	trackerClick(t, tt, "Save")
	if !tt.HasText("New") || !strings.HasSuffix(n.code.Buffer.String(), "\n\nAfter the table") {
		t.Fatalf("after add %q %q", n.code.Buffer.String(), tt.Texts())
	}
}

func TestTrackerMultipleTables(t *testing.T) {
	const first = "\n<!-- subscriptions -->\n\nName | Price | Currency | Cycle | Next | Status\n---|---|---|---|---|---\nOther | 5 | USD | monthly | 2027-01-20 | active\n\n"
	n, tt := newSubTestEditor(t, first+actionExample, 900, 850, time.Date(2027, 1, 30, 10, 0, 0, 0, time.Local))
	for _, name := range []string{"Hosting", "Other"} {
		trackerClick(t, tt, "Actions for "+name)
		trackerClick(t, tt, "Pause")
	}
	if got, want := n.code.Buffer.String(), strings.ReplaceAll(first+actionExample, "| active", "| paused"); got != want {
		t.Fatalf("multiple tables: %q, want %q", got, want)
	}
}
