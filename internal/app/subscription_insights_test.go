package app

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const insightExample = "\n<!-- subscriptions -->\n\n" +
	"| Name | Price | Currency | Cycle | Next | Status | URL | AutoRenew |\n" +
	"| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
	"| Workspace | 12 | USD | monthly | 2027-01-31 | active | | yes |\n" +
	"| Cloud backup | 96 | USD | yearly | 2027-03-10 | active | | no |\n" +
	"| Music | 15 | USD | quarterly | 2027-02-01 | active | | no |\n" +
	"| Hosting | 150000 | VND | monthly | 2027-02-15 | active | | no |\n" +
	"| Trial | 99 | USD | monthly | 2027-01-30 | trial | | no |\n\n"

var insightNow = time.Date(2027, 1, 30, 10, 0, 0, 0, time.Local)

func awaitInsights(t *testing.T, tt *ui.Tester, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText(want) {
			tt.Frame()
			return
		}
		runtime.Gosched()
	}
	t.Fatalf("missing %q in %q", want, tt.Texts())
}

func TestTrackerInsights(t *testing.T) {
	for _, size := range []struct {
		name          string
		width, height float32
	}{{"sticky", 340, 340}, {"desktop", 920, 620}} {
		t.Run(size.name, func(t *testing.T) {
			w := newGroup(nil).newWorkspace()
			w.sticky = size.name == "sticky"
			n := testNote(t, filepath.Join(t.TempDir(), "budget.md"), insightExample)
			w.add(n, false)
			tt := ui.NewTesterWith(w.view, size.width, size.height, ui.TesterOptions{Now: insightNow})
			defer tt.Close()
			tt.Frame()
			tt.Frame()
			click := func(label string) { t.Helper(); trackerClick(t, tt, label) }
			click("Subscription insights")
			awaitInsights(t, tt, "Monthly average")
			trackerSnapshot(t, tt, "costs-"+size.name)
			for _, want := range []string{"25.00", "300.00", "Auto-renew · 12.00 USD/mo", "48.0%"} {
				if !tt.HasText(want) {
					t.Fatalf("missing %s: %q", want, tt.Texts())
				}
			}
			click("Forecast")
			trackerSnapshot(t, tt, "chart-"+size.name)
			if !tt.HasText("39.00") || !tt.HasText("January 2027") {
				t.Fatalf("forecast: %q", tt.Texts())
			}
			click("Forecast Mar 2027")
			trackerSnapshot(t, tt, "march-"+size.name)
			if !tt.HasText("March 2027") || !tt.HasText("108.00 USD") {
				t.Fatalf("march: %q", tt.Texts())
			}
			click("Insights currency")
			click("VND")
			if !tt.HasText("150,000") || !tt.HasText("March 2027") || !tt.HasText("150,000 VND") {
				t.Fatalf("currency: %q", tt.Texts())
			}
			click("Costs")
			if !tt.HasText("1,800,000") {
				t.Fatalf("yearly: %q", tt.Texts())
			}
			click("Close insights")
			if tt.HasText("Monthly average") || n.edited || n.code.Buffer.String() != insightExample {
				t.Fatal("insights should close without edits")
			}
		})
	}
}

func TestTrackerInsightsOpenNotes(t *testing.T) {
	g := newGroup(nil)
	w := g.newWorkspace()
	dir := t.TempDir()
	w.add(testNote(t, filepath.Join(dir, "data.md"), insightExample+insightExample), false)
	w.add(testNote(t, filepath.Join(dir, "plain.txt"), insightExample), false)
	w.add(testNote(t, filepath.Join(dir, "index.md"), "No tracker here"), false)
	sticky := g.newWorkspace()
	sticky.sticky = true
	sticky.add(testNote(t, filepath.Join(dir, "sticky.md"), insightExample), false)
	closed := g.newWorkspace()
	closed.add(testNote(t, filepath.Join(dir, "closed.md"), insightExample), false)
	closed.closed = true
	tt := ui.NewTesterWith(w.view, 920, 620, ui.TesterOptions{Now: insightNow})
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	runPalette(t, tt, "subscription insights")
	awaitInsights(t, tt, "Monthly average")
	if !tt.HasText("75.00") || !tt.HasText("900.00") {
		t.Fatalf("open scope: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("Monthly average") {
		t.Fatal("dialog stayed open")
	}
}

func TestInsightsSource(t *testing.T) {
	text := "~~~md\n" + insightExample + "~~~\n\n" + strings.Replace(insightExample, "150000", "bad", 1)
	r, err := (&insightsSource{notes: []string{text}}).analyze(t.Context(), insightNow)
	if err != nil || r.trackers != 1 || r.invalid != 1 || len(r.costs) != 1 || r.costs[0].Monthly != "25.00" {
		t.Fatalf("unexpected scan: %+v %v", r, err)
	}
}

func TestTrackerInsightsScopeAndEmpty(t *testing.T) {
	src := insightExample + strings.Replace(insightExample, "12 | USD", "20 | USD", 1)
	n, tt := newSubTestEditor(t, src, 900, 850, insightNow)
	tt.Frame()
	trackerClick(t, tt, "Subscription insights")
	awaitInsights(t, tt, "Monthly average")
	if !tt.HasText("25.00") || tt.HasText("58.00") {
		t.Fatalf("unexpected table scope: %q", tt.Texts())
	}
	if n.subDialog.insights.Peek() == nil {
		t.Fatal("dialog not mounted")
	}
	trackerClick(t, tt, "Close insights")
	if n.code.Buffer.String() != src {
		t.Fatal("markdown changed")
	}

	_, empty := newSubTestEditor(t, strings.ReplaceAll(insightExample, "active", "paused"), 340, 340, insightNow)
	empty.Frame()
	trackerClick(t, empty, "Subscription insights")
	awaitInsights(t, empty, "No active paid subscriptions. Trials, free plans, paused and cancelled services are excluded.")
	trackerClick(t, empty, "Close insights")
}
