package app

import (
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

const mathMarkdown = "# Euler $e^{i\\pi}+1=0$\n\nThe area is $\\pi r^2$, and \\(\\frac{a}{b}\\) too; it costs $5 and $6.\n\n$$\n\\int_0^\\infty e^{-x^2}\\,dx = \\frac{\\sqrt{\\pi}}{2}\n$$\n\n| x | x² |\n|---|---|\n| $a$ | $a^2$ |\n\nWrong: $\\frac{a}$\n\nend\n"

// The live preview draws TeX: display math in place of its lines, math
// within text in place of its source, but while a caret is on its line.
// NOTEPAD_SNAPSHOT_MATH=<file.png> saves the frame.
func TestLivePreviewMath(t *testing.T) {
	n := newNote("math.md", textfile.File{Text: mathMarkdown, Encoding: textfile.DefaultEncoding, EOL: "lf"}, textfile.Stamp{})
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { n.body() })
	}, 700, 600)
	tt.Frame()
	end := len(mathMarkdown)
	n.code.Select(end, end)
	n.code.Refresh()
	formulas := func() map[string]bool {
		got := map[string]bool{}
		for _, r := range n.code.Replacements() {
			if r.Label == "Formula" {
				got[mathMarkdown[r.Start:r.End]] = true
			}
		}
		return got
	}
	want := []string{"$e^{i\\pi}+1=0$", "$\\pi r^2$", "\\(\\frac{a}{b}\\)"}
	for deadline := time.Now().Add(15 * time.Second); ; {
		tt.Frame()
		got := formulas()
		done := tt.HasExactText("Formula") && len(n.code.Blocks()) == 2
		for _, w := range want {
			done = done && got[w]
		}
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("formulas %v, blocks %d, texts %q", got, len(n.code.Blocks()), tt.Texts())
		}
		time.Sleep(20 * time.Millisecond)
	}
	tt.Frame()
	for src := range formulas() {
		if strings.Contains(src, "$5") || strings.Contains(src, "frac{a}$") {
			t.Errorf("%q shows as a formula", src)
		}
	}
	if out := os.Getenv("NOTEPAD_SNAPSHOT_MATH"); out != "" {
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	// The caret on the heading shows its TeX to edit.
	n.code.Select(3, 3)
	n.code.Refresh()
	tt.Frame()
	if formulas()["$e^{i\\pi}+1=0$"] {
		t.Error("the heading's formula stays drawn with the caret on it")
	}
}
