package app

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

const taskSrc = "top\n\n<!-- tasks -->\n\n" +
	"| Task | Due | Repeat |\n" +
	"| --- | --- | --- |\n" +
	"| Pay rent | 2026-12-20 | monthly |\n" +
	"| Call mom | 2026-12-15 19:30 | weekly |\n" +
	"| Buy milk | | |\n" +
	"| Submit report | 2026-12-14 | |\n\nend"

var taskNow = time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local)

func snapshot(t *testing.T, tt *ui.Tester, env string) {
	if path := os.Getenv(env); path != "" {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
}

func TestTaskTrackerCard(t *testing.T) {
	n, tt := newSubTestEditor(t, taskSrc, 340, 480, taskNow)
	n.code.Select(len(taskSrc), len(taskSrc))
	n.code.Refresh()
	tt.Frame()
	tt.Frame()
	if blocks := n.code.Blocks(); len(blocks) != 1 || blocks[0].Label != "Tasks" {
		t.Fatalf("blocks: %+v", blocks)
	}
	joined := strings.Join(tt.Texts(), " | ")
	for _, want := range []string{"Tasks", "1 overdue · 1 due today", "Submit report", "Yesterday", "Overdue 1 day",
		"Call mom", "Today 19:30", "in 10h ", "Weekly", "Pay rent", "Sun, Dec 20", "in 5 days", "Monthly", "Buy milk"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %q", want, joined)
		}
	}
	if strings.Index(joined, "Submit report") > strings.Index(joined, "Call mom") || strings.Index(joined, "Pay rent") > strings.Index(joined, "Buy milk") {
		t.Errorf("not sorted by due: %q", joined)
	}
	snapshot(t, tt, "NOTEPAD_TASK_SNAPSHOT")

	// A one-off task gets a Done column; the card moves it under Completed.
	if err := tt.Click("Complete Submit report"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	text := n.code.Buffer.String()
	if !strings.Contains(text, "| Task | Due | Repeat | Done |\n| --- | --- | --- | --- |\n") ||
		!strings.Contains(text, "| Submit report | 2026-12-14 | | 2026-12-15 |") {
		t.Fatalf("not completed: %s", text)
	}
	if !tt.HasText("Completed (1)") || tt.HasText("Overdue 1 day") {
		t.Fatalf("card not refreshed: %q", tt.Texts())
	}
	if err := tt.Click("Show completed"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Done 2026-12-15") || !n.showDoneTasks {
		t.Fatalf("completed hidden: %q", tt.Texts())
	}
	snapshot(t, tt, "NOTEPAD_TASK_DONE_SNAPSHOT")
	if err := tt.Click("Mark Submit report not done"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Overdue 1 day") || tt.HasText("Completed (1)") {
		t.Fatalf("not reopened: %q", tt.Texts())
	}

	// A repeating task moves to its next date and stays open.
	if err := tt.Click("Actions for Call mom"); err != nil {
		t.Fatal(err)
	}
	if got, want := tt.Menu(), []string{"Complete · next Weekly", "-", "Edit", "Delete"}; !slices.Equal(got, want) {
		t.Fatalf("menu %q", got)
	}
	if err := tt.ChooseMenuItem("Complete · next Weekly"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !strings.Contains(n.code.Buffer.String(), "| Call mom | 2026-12-22 19:30 | weekly |") || !tt.HasText("Tue, Dec 22 19:30") {
		t.Fatalf("not advanced: %s %q", n.code.Buffer.String(), tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if !strings.Contains(n.code.Buffer.String(), "| Call mom | 2026-12-15 19:30 | weekly |") {
		t.Fatal("undo did not restore the date")
	}
}

func TestTaskTrackerAddAndEdit(t *testing.T) {
	n, tt := newSubTestEditor(t, taskSrc, 900, 520, taskNow)
	n.code.Select(len(taskSrc), len(taskSrc))
	n.code.Refresh()
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Add task"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("Renew passport")
	if err := tt.Focus("Due time"); err != nil {
		t.Fatal(err)
	}
	tt.Type("10:00")
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Enter a date for the time.") {
		t.Fatalf("time without date accepted: %q", tt.Texts())
	}
	if err := tt.Focus("Due date"); err != nil {
		t.Fatal(err)
	}
	tt.Type("2027-01-05")
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if text := n.code.Buffer.String(); !strings.Contains(text, "| Renew passport | 2027-01-05 10:00 |  |\n\nend") {
		t.Fatalf("add: %q", text)
	}
	if !tt.HasText("Tue, Jan 5, 2027 10:00") || !tt.HasText("in 21 days") {
		t.Fatalf("new task missing: %q", tt.Texts())
	}
	snapshot(t, tt, "NOTEPAD_TASK_WIDE_SNAPSHOT")
}

func TestInsertTaskTracker(t *testing.T) {
	n := newNote("", untitledFile(), textfile.Stamp{})
	w := newGroup(nil).newWorkspace()
	w.add(n, false)
	tt := ui.NewTester(w.view, 900, 520)
	defer tt.Close()
	tt.Frame()
	runPalette(t, tt, "insert task tracker")
	tt.Frame()
	tt.Frame()
	if !n.liveOn() || !strings.Contains(n.code.Buffer.String(), "<!-- tasks -->") || !tt.HasText("Team meeting") {
		t.Fatalf("insert failed: %q %q", n.code.Buffer.String(), tt.Texts())
	}
}

func TestAccountAndTaskReminders(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(newSession(filepath.Join(dir, "Session")))
	w := g.newWorkspace()
	n := testNote(t, filepath.Join(dir, "todo.md"), accountSrc+"\n\n"+taskSrc)
	w.add(n, false)
	now := time.Date(2026, 12, 15, 7, 40, 0, 0, time.Local)
	var sent []mygo.NotificationOptions
	r := reminderRunner{main: func(fn func()) { fn() }, send: func(_ context.Context, o mygo.NotificationOptions) error { sent = append(sent, o); return nil }}
	check := func(now time.Time) {
		t.Helper()
		if err := r.check(t.Context(), g, 7, now); err != nil {
			t.Fatal(err)
		}
	}
	check(now)
	check(now)
	// mega.nz expires in 6 days; Submit report was due yesterday.
	if len(sent) != 1 || sent[0].Title != "2 reminders" ||
		!strings.Contains(sent[0].Body, "mega.nz (me@example.com) · 6 days left (2026-12-21)") ||
		!strings.Contains(sent[0].Body, "Submit report · Overdue 1 day (2026-12-14)") {
		t.Fatalf("first check: %#v", sent)
	}
	check(time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local))
	if len(sent) != 1 {
		t.Fatalf("09:00 is not a due time today: %#v", sent[1:])
	}
	check(time.Date(2026, 12, 15, 19, 30, 0, 0, time.Local))
	if len(sent) != 2 || sent[1].Title != "Task due" || sent[1].Body != "Call mom · Due now (2026-12-15 19:30)" {
		t.Fatalf("due time: %#v", sent[1:])
	}
	check(time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local))
	if len(sent) != 3 || sent[2].Title != "Task due" || !strings.Contains(sent[2].Body, "Pay rent · Today (2026-12-20)") {
		t.Fatalf("date at 09:00: %#v", sent[2:])
	}
	check(time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local))
	if len(sent) != 4 || sent[3].Title != "Account expired" || !strings.Contains(sent[3].Body, "Expires today") {
		t.Fatalf("expiry day: %#v", sent[3:])
	}
}
