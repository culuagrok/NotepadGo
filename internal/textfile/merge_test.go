package textfile

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// apply makes the edits of m to mine.
func apply(mine string, m Merged) string {
	var b strings.Builder
	at := 0
	for _, e := range m.Edits {
		b.WriteString(mine[at:e.Start])
		b.WriteString(e.Text)
		at = e.End
	}
	b.WriteString(mine[at:])
	return b.String()
}

func TestMerge(t *testing.T) {
	base := "one\ntwo\nthree\nfour\nfive\n"
	tests := []struct {
		name, mine, theirs, want string
		conflicts                int
	}{
		{"apart", "one\nTWO\nthree\nfour\nfive\n", "one\ntwo\nthree\nfour\nFIVE\n", "one\nTWO\nthree\nfour\nFIVE\n", 0},
		{"theirs only", base, "zero\none\ntwo\nthree\nfour\nfive\nsix\n", "zero\none\ntwo\nthree\nfour\nfive\nsix\n", 0},
		{"mine only", "one\ntwo\nfive\n", base, "one\ntwo\nfive\n", 0},
		{"alike", "one\n2\nthree\nfour\nfive\n", "one\n2\nthree\nfour\nfive\n", "one\n2\nthree\nfour\nfive\n", 0},
		{"insert and delete apart", "one\ntwo\nthree\nmine\nfour\nfive\n", "one\nthree\nfour\nfive\n", "one\nthree\nmine\nfour\nfive\n", 0},
		{"clash", "one\ntwo\nTHREE\nfour\nfive\n", "one\ntwo\nthird\nfour\nfive\n",
			"one\ntwo\n" + MarkerMine + "\nTHREE\n" + MarkerSep + "\nthird\n" + MarkerTheirs + "\nfour\nfive\n", 1},
		{"clash and merge", "ONE\ntwo\nthree\nfour\nmine\n", "one\ntwo\nTHREE\nfour\ntheirs\n",
			"ONE\ntwo\nTHREE\nfour\n" + MarkerMine + "\nmine\n" + MarkerSep + "\ntheirs\n" + MarkerTheirs + "\n", 1},
		{"adjacent lines clash", "one\nTWO\nthree\nfour\nfive\n", "uno\ntwo\nthree\nfour\nfive\n",
			MarkerMine + "\none\nTWO\n" + MarkerSep + "\nuno\ntwo\n" + MarkerTheirs + "\nthree\nfour\nfive\n", 1},
		{"no final newline", "one\ntwo\nthree\nfour\nfive\nmine", "one\ntwo\nthree\nfour\nfive\ntheirs",
			"one\ntwo\nthree\nfour\nfive\n" + MarkerMine + "\nmine\n" + MarkerSep + "\ntheirs\n" + MarkerTheirs + "\n", 1},
	}
	for _, tt := range tests {
		m := Merge(base, tt.mine, tt.theirs)
		if m.Text != tt.want || m.Conflicts != tt.conflicts {
			t.Errorf("%s: got %q, %d conflicts; want %q, %d", tt.name, m.Text, m.Conflicts, tt.want, tt.conflicts)
		}
		if got := apply(tt.mine, m); got != m.Text {
			t.Errorf("%s: the edits make %q, not %q", tt.name, got, m.Text)
		}
	}
}

func TestMergeEmpty(t *testing.T) {
	if m := Merge("", "mine\n", "theirs\n"); m.Conflicts != 1 {
		t.Errorf("both added to an empty file: %q", m.Text)
	}
	if m := Merge("a\n", "", "a\n"); m.Text != "" || m.Conflicts != 0 {
		t.Errorf("mine emptied the file: %q", m.Text)
	}
	if m := Merge("a\n", "a\n", ""); m.Text != "" || m.Conflicts != 0 {
		t.Errorf("theirs emptied the file: %q", m.Text)
	}
}

func TestCompare(t *testing.T) {
	m := Compare("a\nmine\nc\n", "a\nc\nd\n")
	want := "a\n" + MarkerMine + "\nmine\n" + MarkerSep + "\n" + MarkerTheirs + "\nc\n" + MarkerMine + "\n" + MarkerSep + "\nd\n" + MarkerTheirs + "\n"
	if m.Text != want || m.Conflicts != 2 {
		t.Errorf("got %q, %d conflicts; want %q", m.Text, m.Conflicts, want)
	}
	if m := Compare("same\n", "same\n"); m.Conflicts != 0 || len(m.Edits) != 0 {
		t.Errorf("equal texts differ: %+v", m)
	}
}

// Random edits on either side of a long text merge to the text with both,
// when they touch lines apart.
func TestMergeRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for round := 0; round < 200; round++ {
		var lines []string
		for i := 0; i < 60; i++ {
			lines = append(lines, fmt.Sprintf("line %d\n", r.IntN(1000)))
		}
		mine, theirs, want := append([]string(nil), lines...), append([]string(nil), lines...), append([]string(nil), lines...)
		for i := range lines {
			switch r.IntN(10) {
			case 0:
				mine[i], want[i] = "mine\n", "mine\n"
			case 1:
				theirs[i], want[i] = "theirs\n", "theirs\n"
			case 2:
				mine[i], want[i] = "", ""
			case 3:
				theirs[i], want[i] = "", ""
			}
		}
		// Keep lines apart from each change unchanged on both sides, so
		// that no two changes touch.
		for i := range lines {
			if theirs[i] == lines[i] {
				continue
			}
			for j := max(i-1, 0); j <= min(i+1, len(lines)-1); j++ {
				if mine[j] != lines[j] {
					theirs[i], want[i] = lines[i], mine[i]
					break
				}
			}
		}
		b, m, th, w := strings.Join(lines, ""), strings.Join(mine, ""), strings.Join(theirs, ""), strings.Join(want, "")
		got := Merge(b, m, th)
		if got.Text != w {
			t.Fatalf("round %d:\nbase %q\nmine %q\ntheirs %q\ngot  %q\nwant %q", round, b, m, th, got.Text, w)
		}
		if apply(m, got) != got.Text {
			t.Fatalf("round %d: the edits differ from the text", round)
		}
	}
}

// match finds a shortest edit script.
func TestMatch(t *testing.T) {
	a := splitLines("a\nb\nc\na\nb\nb\na\n")
	b := splitLines("c\nb\na\nb\na\nc\n")
	to := match(a, b)
	kept := 0
	last := -1
	for i, j := range to {
		if j < 0 {
			continue
		}
		if j <= last || a[i] != b[j] {
			t.Fatalf("bad pairing %v", to)
		}
		last = j
		kept++
	}
	if kept != 4 { // the classic example: 7+6-2*4 = 5 edits
		t.Errorf("kept %d lines, want 4: %v", kept, to)
	}
}

func BenchmarkMerge(b *testing.B) {
	var base strings.Builder
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&base, "line %d\n", i)
	}
	s := base.String()
	mine := strings.Replace(s, "line 100\n", "mine\n", 1)
	theirs := strings.Replace(s, "line 19000\n", "theirs\n", 1)
	for b.Loop() {
		Merge(s, mine, theirs)
	}
}
