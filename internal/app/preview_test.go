package app

import (
	"image/png"
	"os"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"notepad/internal/textfile"
)

const sampleMarkdown = "# NotepadGo\n\nSome **bold**, *italic* and `code` text, with a [link](https://example.com).\n\n- one\n- two\n  - nested\n- [ ] a task\n- [x] done\n\n> A quote.\n\n---\n\n| Column | Value |\n|---|---|\n| a | 1 |\n\n```go\nfunc main() {}\n```\n\n```mermaid\nflowchart LR\n  A[Write] --> B[Read]\n```\n\nend\n"

// The live preview draws the Markdown in the editor: the marks hide off
// the caret's line, the table and the diagram show in place of their
// source, and a caret on a line shows its source again.
// NOTEPAD_SNAPSHOT=<file.png> saves the frame.
func TestMarkdownLivePreview(t *testing.T) {
	n := newNote("README.md", textfile.File{Text: sampleMarkdown, Encoding: textfile.DefaultEncoding, EOL: "lf"}, textfile.Stamp{})
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { n.body() })
	}, 900, 900)
	tt.Frame()
	end := len(sampleMarkdown)
	n.code.Select(end, end)
	n.code.Refresh()
	tt.Frame()
	hidden := map[string]bool{}
	for _, r := range n.code.Replacements() {
		if r.Text == "" && r.Content == nil {
			hidden[sampleMarkdown[r.Start:r.End]] = true
		}
	}
	for _, want := range []string{"# ", "**", "*", "`", "[", "](https://example.com)", "---\n", "| Column | Value |\n|---|---|\n| a | 1 |\n"} {
		if !hidden[want] {
			t.Errorf("the live preview shows %q", want)
		}
	}
	if len(n.code.LineStyles()) != 1 || n.code.LineStyles()[0].Line != 0 {
		t.Errorf("heading styles %+v", n.code.LineStyles())
	}
	if n.code.LineNumbers != editor.LineNumbersOff || !n.code.SoftWrap {
		t.Error("the live preview shows line numbers, or does not wrap")
	}
	waitForDiagram(t, tt)
	for _, want := range []string{"Not done", "Done", "Column"} {
		if !tt.HasText(want) {
			t.Errorf("the live preview lacks %q: %q", want, tt.Texts())
		}
	}
	if out := os.Getenv("NOTEPAD_SNAPSHOT"); out != "" {
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	// The caret on the heading shows its marks to edit.
	n.code.Select(2, 2)
	n.code.Refresh()
	tt.Frame()
	for _, r := range n.code.Replacements() {
		if r.Start == 0 {
			t.Errorf("the heading's marks hide with the caret on it")
		}
	}
	// Turned off, the editor shows the text as it is.
	n.togglePreview()
	tt.Frame()
	if len(n.code.Replacements()) != 0 || len(n.code.Blocks()) != 0 || len(n.code.LineStyles()) != 0 {
		t.Error("the live preview stays when turned off")
	}
	if n.code.LineNumbers != editor.LineNumbersOn {
		t.Error("no line numbers once the live preview is off")
	}
}

// The loading placeholder also contains "Mermaid diagram". Wait for
// the exact label on the rendered image before checking or capturing it.
func waitForDiagram(t *testing.T, tt *ui.Tester) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !tt.HasExactText("Mermaid diagram"); {
		if time.Now().After(deadline) {
			t.Fatalf("Mermaid diagram did not load: %q", tt.Texts())
		}
		time.Sleep(20 * time.Millisecond)
		tt.Frame()
	}
	tt.Frame()
}

// A click on a table drawn in place puts the caret in it, which shows
// its source to edit.
func TestLivePreviewTableClick(t *testing.T) {
	src := "top\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\nend"
	n := newNote("t.md", textfile.File{Text: src, Encoding: textfile.DefaultEncoding, EOL: "lf"}, textfile.Stamp{})
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { n.body() })
	}, 500, 300)
	tt.Frame()
	n.code.Select(0, 0)
	n.code.Refresh()
	tt.Frame()
	if len(n.code.Blocks()) != 1 {
		t.Fatalf("blocks %+v", n.code.Blocks())
	}
	r, ok := tt.Find("Table")
	if !ok {
		t.Fatalf("no table: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	tt.Frame()
	if got := n.code.Selection().Head; got != 5 {
		t.Errorf("caret at %d, want 5", got)
	}
	if len(n.code.Blocks()) != 0 || len(n.code.Replacements()) != 0 {
		t.Errorf("the table still shows drawn: %+v", n.code.Replacements())
	}
}

// A click on a task's check box toggles it in the text.
func TestLivePreviewTask(t *testing.T) {
	n := newNote("todo.md", textfile.File{Text: "- [ ] milk\n\nend", Encoding: textfile.DefaultEncoding, EOL: "lf"}, textfile.Stamp{})
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { n.body() })
	}, 400, 200)
	tt.Frame()
	n.code.Select(len(n.text()), len(n.text()))
	n.code.Refresh()
	tt.Frame()
	if err := tt.Click("Not done"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := n.code.Buffer.String(); got != "- [x] milk\n\nend" {
		t.Fatalf("text %q", got)
	}
}

// An untitled document reads as Markdown once the live preview is on.
func TestLivePreviewUntitled(t *testing.T) {
	n := newNote("", untitledFile(), textfile.Stamp{})
	if n.liveOn() {
		t.Fatal("an untitled document starts in the live preview")
	}
	n.togglePreview()
	n.syncPath()
	if l := n.code.Buffer.Language(); l == nil || l.Name != "Markdown" {
		t.Fatalf("language %v", l)
	}
}
