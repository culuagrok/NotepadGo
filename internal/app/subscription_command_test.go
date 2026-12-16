package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"notepad/internal/textfile"
)

func TestInsertSubscriptionTrackerFormattingAndUndo(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)
	wantBlock := subscriptionMarker + "\n" +
		"| Name | Price | Currency | Cycle | Next | Status |\n" +
		"| --- | --- | --- | --- | --- | --- |\n" +
		"| Cloud Storage | 9.99 | USD | monthly | 2027-01-03 | active |"

	for _, tc := range []struct {
		name      string
		text      string
		sel       editor.Selection
		wantText  string
		wantCaret int
	}{
		{"empty", "", sel(0, 0), "\n" + wantBlock + "\n\n", 1 + len(wantBlock) + 2},
		{"start before text", "Notes", sel(0, 0), "\n" + wantBlock + "\n\nNotes", 1 + len(wantBlock) + 2},
		{"end of line", "Notes", sel(5, 5), "Notes\n\n" + wantBlock + "\n\n", len("Notes\n\n") + len(wantBlock) + 2},
		{"after newline", "Notes\n", sel(6, 6), "Notes\n\n" + wantBlock + "\n\n", len("Notes\n\n") + len(wantBlock) + 2},
		{"after blank line", "Notes\n\n", sel(7, 7), "Notes\n\n" + wantBlock + "\n\n", len("Notes\n\n") + len(wantBlock) + 2},
		{"middle of line", "AboveBelow", sel(5, 5), "Above\n\n" + wantBlock + "\n\nBelow", len("Above\n\n") + len(wantBlock) + 2},
		{"between lines", "Above\nBelow", sel(6, 6), "Above\n\n" + wantBlock + "\n\nBelow", len("Above\n\n") + len(wantBlock) + 2},
		{"between blank lines", "Above\n\n\n\nBelow", sel(7, 7), "Above\n\n" + wantBlock + "\n\nBelow", len("Above\n\n") + len(wantBlock) + 2},
		{"replace selection", "Top\nreplace me\nBottom", sel(4, 14), "Top\n\n" + wantBlock + "\n\nBottom", len("Top\n\n") + len(wantBlock) + 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := editNote(tc.text, tc.sel)
			n.insertSubscriptionTracker(now)

			if got := n.code.Buffer.String(); got != tc.wantText || n.text() != tc.wantText {
				t.Fatalf("text = %q (note %q), want %q", got, n.text(), tc.wantText)
			}
			gotSel := n.code.Selection()
			if !gotSel.Empty() || gotSel.Head != tc.wantCaret {
				t.Fatalf("caret = %+v, want %d", gotSel, tc.wantCaret)
			}
			tableEnd := strings.Index(tc.wantText, wantBlock) + len(wantBlock)
			if n.code.Buffer.Pos(gotSel.Head).Line <= n.code.Buffer.Pos(tableEnd).Line {
				t.Fatalf("caret line %d not after table line %d", n.code.Buffer.Pos(gotSel.Head).Line, n.code.Buffer.Pos(tableEnd).Line)
			}
			if !n.preview || !n.liveOn() {
				t.Fatalf("live preview not enabled: preview=%v liveOn=%v", n.preview, n.liveOn())
			}

			n.code.Run(editor.Undo)
			if got := n.code.Buffer.String(); got != tc.text {
				t.Fatalf("after one undo = %q, want %q", got, tc.text)
			}
		})
	}
}

func TestInsertSubscriptionTrackerPaletteAndPreview(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.Local)
	wantNext := now.AddDate(0, 0, 14).Format("2006-01-02")

	t.Run("untitled enables preview and renders block", func(t *testing.T) {
		w := newGroup(nil).newWorkspace()
		n := newNote("", textfile.File{Text: "Budget", Encoding: textfile.DefaultEncoding, EOL: "lf"}, textfile.Stamp{})
		w.add(n, false)
		n.code.Select(len("Budget"), len("Budget"))

		tt := ui.NewTesterWith(w.view, 900, 520, ui.TesterOptions{Now: now})
		defer tt.Close()
		tt.Frame()

		runPalette(t, tt, "insert subscription tracker")
		tt.Frame()

		got := n.code.Buffer.String()
		if !strings.HasPrefix(got, "Budget\n\n"+subscriptionMarker+"\n| Name | Price | Currency | Cycle | Next | Status |") ||
			!strings.Contains(got, "| "+wantNext+" | active |") ||
			!strings.HasSuffix(got, "\n\n") {
			t.Fatalf("unexpected inserted text: %q", got)
		}
		if !n.preview || !n.liveOn() {
			t.Fatalf("live preview not enabled: preview=%v liveOn=%v", n.preview, n.liveOn())
		}
		if l := n.code.Buffer.Language(); l == nil || l.Name != "Markdown" {
			t.Fatalf("language = %v, want Markdown", l)
		}
		if len(n.code.Blocks()) == 0 {
			t.Fatalf("expected rendered preview block; sel=%+v", n.code.Selection())
		}

		tt.Key(ui.Cmd, ui.KeyZ)
		tt.Frame()
		if n.code.Buffer.String() != "Budget" {
			t.Fatalf("single undo failed: %q", n.code.Buffer.String())
		}
		if len(tt.OwnedWrites())+len(tt.StaticEffects()) != 0 {
			t.Fatalf("reactivity: %v %v", tt.OwnedWrites(), tt.StaticEffects())
		}
	})

	t.Run("markdown with preview off turns preview on", func(t *testing.T) {
		w := newGroup(nil).newWorkspace()
		n := testNote(t, filepath.Join(t.TempDir(), "subs.md"), "# Bills")
		n.togglePreview()
		w.add(n, false)
		n.code.Select(len("# Bills"), len("# Bills"))

		tt := ui.NewTesterWith(w.view, 900, 520, ui.TesterOptions{Now: now})
		defer tt.Close()
		tt.Frame()

		runPalette(t, tt, "insert subscription tracker")
		tt.Frame()

		if !n.preview || !n.liveOn() || len(n.code.Blocks()) == 0 || !strings.Contains(n.code.Buffer.String(), wantNext) {
			t.Fatalf("markdown insert failed: preview=%v liveOn=%v blocks=%d text=%q", n.preview, n.liveOn(), len(n.code.Blocks()), n.code.Buffer.String())
		}
	})
}

func TestInsertSubscriptionTrackerAvailability(t *testing.T) {
	km := newKeymap()
	info, ok := km.info["edit.insertSubscriptionTracker"]
	if !ok || info.title != "Insert Subscription Tracker" || info.scope != "editor" {
		t.Fatalf("catalog entry = %+v (ok=%v)", info, ok)
	}

	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.Local)
	for _, tc := range []struct {
		name  string
		make  func(t *testing.T) *note
		text  string
		paper bool
	}{
		{
			name: "plain text",
			make: func(t *testing.T) *note { return testNote(t, filepath.Join(t.TempDir(), "notes.txt"), "plain") },
			text: "plain",
		},
		{
			name: "paper untitled",
			make: func(t *testing.T) *note {
				n := newNote("", textfile.File{Text: "journal", Encoding: textfile.DefaultEncoding, EOL: "lf"}, textfile.Stamp{})
				n.paper = true
				return n
			},
			text:  "journal",
			paper: true,
		},
		{
			name: "paper markdown",
			make: func(t *testing.T) *note {
				n := testNote(t, filepath.Join(t.TempDir(), "notes.md"), "# Journal")
				n.paper = true
				return n
			},
			text:  "# Journal",
			paper: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := tc.make(t)
			w := newGroup(nil).newWorkspace()
			w.add(n, false)
			tt := ui.NewTester(w.view, 900, 520)
			defer tt.Close()
			tt.Frame()

			tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
			tt.Frame()
			tt.Type("insert subscription tracker")
			tt.Frame()
			if tt.HasText("Insert Subscription Tracker") {
				t.Fatal("command shown when unavailable")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()

			if w.collectCommands(nil, nil, nil, false).index("edit.insertSubscriptionTracker") >= 0 {
				t.Fatal("command collected when unavailable")
			}
			wasPreview := n.preview
			n.insertSubscriptionTracker(now)
			if n.code.Buffer.String() != tc.text || n.preview != wasPreview || n.paper != tc.paper {
				t.Fatalf("unavailable note changed: text=%q preview=%v paper=%v", n.code.Buffer.String(), n.preview, n.paper)
			}
		})
	}
}
