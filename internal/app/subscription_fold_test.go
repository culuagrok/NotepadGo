package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSubscriptionSummaryFold(t *testing.T) {
	const src = "top\n\n<!-- subscriptions -->\n\n" +
		"| Name | Price | Currency | Cycle | Next | Status |\n" +
		"| --- | --- | --- | --- | --- | --- |\n" +
		"| Claude | 20 | USD | monthly | 2027-01-04 | active |\n\nend"
	dir := t.TempDir()
	g := newGroup(newSession(filepath.Join(dir, "Session")))
	w := g.newWorkspace()
	n := testNote(t, filepath.Join(dir, "subs.md"), src)
	sticky := w.noteWith(n)
	n.preview = true
	tt := ui.NewTesterWith(sticky.view, 340, 340, ui.TesterOptions{Now: time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local)})
	defer tt.Close()
	n.code.Select(len(src), len(src))
	n.code.Refresh()
	tt.Frame()
	tt.Frame()
	if !tt.HasText("1 active") || !tt.HasText("20.00/mo") {
		t.Fatalf("summary not shown: %q", tt.Texts())
	}
	if err := tt.Click("Hide summary"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if tt.HasText("1 active") || tt.HasText("20.00/mo") || !tt.HasText("Claude") || !tt.HasText("Subscriptions") {
		t.Fatalf("summary still shown or rows gone: %q", tt.Texts())
	}
	if len(n.code.Blocks()) != 1 || n.edited {
		t.Fatal("folding revealed or changed the source")
	}
	if err := w.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(newSession(g.session.dir))
	r.newWorkspace().restore()
	var restored *note
	for _, rw := range r.windows {
		for _, rn := range rw.notes {
			if rn.path == n.path {
				restored = rn
			}
		}
	}
	if restored == nil || !restored.subSummaryHidden {
		t.Fatalf("fold not restored: %+v", restored)
	}
	if err := tt.Click("Show summary"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("1 active") {
		t.Fatalf("summary not shown again: %q", tt.Texts())
	}
}
