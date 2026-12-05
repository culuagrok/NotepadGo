package main

import (
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestReplacementFor(t *testing.T) {
	for _, tc := range []struct {
		typed string
		regex bool
		want  string
	}{
		{"a\\1b", false, "a\\1b"},
		{"$1-\\2", true, "$1-${2}"},
		{"\\0!", true, "${0}!"},
		{"x\\ny\\tz", true, "x\ny\tz"},
		{"\\\\1", true, "\\1"},
		{"\\$5", true, "$$5"},
		{"\\d", true, "\\d"},
		{"end\\", true, "end\\"},
	} {
		if got := replacementFor(tc.typed, tc.regex); got != tc.want {
			t.Errorf("replacementFor(%q, %v) = %q, want %q", tc.typed, tc.regex, got, tc.want)
		}
	}
}

// Ctrl+H opens the panel below the text; a regular expression finds and
// replaces with Sublime Text's \1 groups. NOTEPAD_SNAPSHOT=<file.png>
// saves the frame.
func TestFindPanel(t *testing.T) {
	text := "name: Alice\nname: Bob\nage: 42\n"
	n := &note{code: newEditor(text), text: text, split: 50}
	n.seen = n.code.Buffer.Version()
	n.code.RenderFindBar = n.renderFindBar
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			editor.View(c.Key("editor"), n.code).Grow(1).FillWidth().AutoFocus()
			n.findPanelView(c)
		})
	}, 900, 360)
	tt.Frame()
	if tt.HasText("Find All") {
		t.Fatal("the panel shows before it is opened")
	}
	tt.Key(ui.Ctrl, ui.KeyH)
	tt.Frame()
	for _, want := range []string{"Find:", "Replace:", "Find All", "Replace All", ".*", "Aa"} {
		if !tt.HasText(want) {
			t.Fatalf("the panel lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click(".*"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Frame()
	tt.Type("name: (\\w+)")
	tt.Frame()
	tt.Frame()
	if !tt.HasText("1 of 2") {
		t.Fatalf("regex matches: %q", tt.Texts())
	}
	n.find.replace = "who=\\1"
	tt.Frame()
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
	if err := tt.Click("Replace All"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got, want := n.code.Buffer.String(), "who=Alice\nwho=Bob\nage: 42\n"; got != want {
		t.Fatalf("after Replace All: %q, want %q", got, want)
	}
	// An invalid expression says why.
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Type("(")
	tt.Frame()
	tt.Frame()
	found := false
	for _, s := range tt.Texts() {
		if len(s) > 14 && s[:14] == "Invalid regex:" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no error for an invalid regex: %q", tt.Texts())
	}
	// Escape closes the panel.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if tt.HasText("Find All") {
		t.Fatalf("the panel stays after Escape: %q", tt.Texts())
	}
}
