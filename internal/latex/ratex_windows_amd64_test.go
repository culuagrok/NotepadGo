package latex

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"golang.org/x/sys/windows"
)

func TestUnpackRaTeX(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ratex")
	old := filepath.Join(dir, "notepad_ratex-0123456789abcdef.dll")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	path, err := unpackRaTeX(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("the library of another version is still there")
	}
	// A damaged one is written again.
	if err := os.WriteFile(path, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := unpackRaTeX(dir); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || !isRaTeX(b) {
		t.Errorf("the library is not whole: %v", err)
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Errorf("%d files left, want the library alone", len(files))
	}
}

// Every Vietnamese letter is drawn, with its marks, in each style of text.
func TestRaTeXVietnamese(t *testing.T) {
	const letters = "àáảãạăằắẳẵặâầấẩẫậđèéẻẽẹêềếểễệìíỉĩịòóỏõọôồốổỗộơờớởỡợùúủũụưừứửữựỳýỷỹỵÀÁẢÃẠĂẰẮẲẴẶÂẦẤẨẪẬĐÈÉẺẼẸÊỀẾỂỄỆÌÍỈĨỊÒÓỎÕỌÔỒỐỔỖỘƠỜỚỞỠỢÙÚỦŨỤƯỪỨỬỮỰỲÝỶỸỴ"
	styles := map[string]string{}
	for _, font := range []string{"text", "textbf", "textit"} {
		seen := map[string]rune{}
		for _, r := range letters + "aeiouydAEIOUYD" {
			tex := "\\" + font + "{" + string(r) + "}"
			m, err := drawRaTeX(tex, false)
			if err != nil {
				t.Fatalf("%s: %v", tex, err)
			}
			if !strings.Contains(m.SVG, "<path") {
				t.Errorf("%s is blank", tex)
			}
			if same, ok := seen[m.SVG]; ok {
				t.Errorf("%s looks like %c", tex, same)
			}
			seen[m.SVG] = r
			if same, ok := styles[m.SVG]; ok {
				t.Errorf("%s looks as in \\%s", tex, same)
			}
			styles[m.SVG] = font
		}
	}
	// The hole of a letter is in the same path, or it would be filled.
	if m, err := drawRaTeX(`\text{đ}`, false); err != nil || !regexp.MustCompile(`<path d="M[^"]*M`).MatchString(m.SVG) {
		t.Errorf("đ is not one path: %v %s", err, m.SVG)
	}
	// A letter and its marks apart, as macOS writes file names, are the same.
	one, err := drawRaTeX(`\text{ệ}`, false)
	if err != nil {
		t.Fatal(err)
	}
	dotBelow, circumflex := string(rune(0x323)), string(rune(0x302))
	apart, err := drawRaTeX(`\text{e`+dotBelow+circumflex+`}`, false)
	if err != nil || apart != one {
		t.Errorf("ệ in parts is not ệ: %v", err)
	}
	// Errors have the letters, not what stands for them.
	_, err = drawRaTeX(`\text{ệ} \nosuch{ệ}`, false)
	if err == nil || strings.ContainsFunc(err.Error(), func(r rune) bool { return r >= 0xF0000 }) {
		t.Errorf("error %q", err)
	}
}

// A formula nested too deep is an error, and must not end the app.
func TestRaTeXDeep(t *testing.T) {
	for _, c := range [][2]string{{"{", "}"}, {`\sqrt{`, "}"}, {`\frac{1}{`, "}"}, {`\left(`, `\right)`}, {"x^{", "}"}, {`\text{`, "}"}} {
		for _, n := range []int{100, (raTeXMost - 1) / len(c[0]+c[1])} {
			drawRaTeX(strings.Repeat(c[0], n)+"x"+strings.Repeat(c[1], n), true)
		}
	}
	if _, err := drawRaTeX("x", false); err != nil {
		t.Fatal(err)
	}
}

// NotepadGos started together all get the library, though the first to have it
// loads it, which keeps it from being replaced.
func TestUnpackRaTeXTogether(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			path, err := unpackRaTeX(dir)
			if err != nil {
				t.Error(err)
				return
			}
			h, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
			if err != nil {
				t.Error(err)
				return
			}
			t.Cleanup(func() { windows.FreeLibrary(h) })
		})
	}
	wg.Wait()
}

// Common formulas are RaTeX's to draw, without loading MathJax.
func TestRaTeXDraws(t *testing.T) {
	for _, tex := range []string{
		`\iint_D f\,dA + \oint_C \vec{F}\cdot d\vec{r}`, `\ce{H2SO4 + 2NaOH -> Na2SO4 + 2H2O}`,
		`\cancel{x}+\cfrac{1}{1+x}`, `\overbrace{a+b}^{n}+\underbrace{x}_{k}+\widehat{ABC}`,
		`\begin{array}{c|c} a & b \\ \hline c & d \end{array}`, `\mathbb{R}\mathcal{L}\mathfrak{g}\mathsf{A}\mathtt{B}\boldsymbol{\alpha}`,
		`\big(\Big(\bigg(\Bigg(\left\{\frac{a}{b}\right\}`, `\xrightarrow{f}\iff\notin\neq\coloneqq\angle\vdots\ddots`,
		`α+β≤γ×√±°`, `\sqrt[3]{\prod_{i=1}^n x_i}\sum_{i}\hat{x}\ddot{w}\text{é ü ñ “a” – b}`, `20\,^\circ\text{C}\ \Omega\%`,
	} {
		if _, err := drawRaTeX(tex, true); err != nil {
			t.Errorf("%s: %v", tex, err)
		}
	}
}

// What RaTeX would draw wrong is an error, for MathJax to draw it.
func TestRaTeXLeaves(t *testing.T) {
	for _, tex := range []string{`\text{Привет}`, `\text{漢字}`, `\operatorname{Ổn}`, `\rule{` + strings.Repeat("9", 400) + `em}{1em}`, strings.Repeat("x", raTeXMost+1)} {
		if m, err := drawRaTeX(tex, false); err == nil {
			t.Errorf("%.40s: drawn, %v wide", tex, m.Width)
		}
	}
}

func TestRaTeXSame(t *testing.T) {
	draw := func(tex string) string {
		t.Helper()
		m, err := drawRaTeX(tex, true)
		if err != nil {
			t.Fatalf("%s: %v", tex, err)
		}
		return m.SVG
	}
	// Equations have no numbers.
	if draw(`\begin{align} a &= b \\ c &= d \end{align}`) != draw(`\begin{align*} a &= b \\ c &= d \end{align*}`) {
		t.Error("align is numbered")
	}
	// Black is black, and the rest the color of the text around.
	if svg := draw(`\colorbox{black}{\color{white}x} y đ`); !strings.Contains(svg, "rgba(0,0,0,1)") || strings.Count(svg, "currentColor") != 2 {
		t.Errorf("colors: %s", svg)
	}
	// A letter right after a command keeps its style.
	if bold := draw(`\alphađ+\mathbf{đ}`); bold == draw(`\alphađ+\mathrm{đ}`) {
		t.Error("đ is not bold")
	}
}

// What RaTeX can't draw, MathJax does, and goes once idle.
func TestFallback(t *testing.T) {
	const tex = `\text{Привет}`
	if _, err := drawRaTeX(tex, false); err == nil {
		t.Fatal("RaTeX draws it: choose another formula")
	}
	for range 2 { // the second time, loaded again
		if _, err := Render(t.Context(), tex, false); err != nil {
			t.Fatal(err)
		}
		if mathjax.vm == nil || unload == nil {
			t.Fatal("MathJax is not loaded, or stays so")
		}
		unloadMathJax()
		if mathjax.vm != nil {
			t.Fatal("MathJax is still loaded")
		}
	}
}
