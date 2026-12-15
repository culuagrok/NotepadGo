package textfile

import "strings"

// Merged is the result of merging two versions of a text.
type Merged struct {
	// Text is the merged text. Each part that clashes holds both versions
	// between conflict markers (MarkerMine, MarkerSep, MarkerTheirs).
	Text string
	// Conflicts counts the parts that clash.
	Conflicts int
	// Edits turn mine into Text, in ascending order: their offsets are
	// bytes of mine, as it was before any of them.
	Edits []Replace
}

// Replace replaces the bytes Start to End of a text with Text.
type Replace struct {
	Start, End int
	Text       string
}

// The lines that surround a part that clashes, as Git writes them.
const (
	MarkerMine   = "<<<<<<< yours"
	MarkerSep    = "======="
	MarkerTheirs = ">>>>>>> on disk"
)

// Merge merges the changes theirs made to base into mine, line by line,
// as a three-way merge does: a part only one side changed takes that
// change, a part both changed alike takes it once, and a part both changed
// differently clashes and holds both versions between conflict markers.
func Merge(base, mine, theirs string) Merged {
	return merge(splitLines(base), splitLines(mine), splitLines(theirs), false)
}

// Compare marks every part where mine and theirs differ with conflict
// markers, for when the text both started from is not known.
func Compare(mine, theirs string) Merged {
	m := splitLines(mine)
	return merge(m, m, splitLines(theirs), true)
}

// splitLines cuts s into lines, each with its "\n" but the last.
func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// merge walks the lines that base, mine and theirs all keep, and decides
// each part between them. With all, every part where mine and theirs
// differ clashes.
func merge(base, mine, theirs []string, all bool) Merged {
	toMine, toTheirs := match(base, mine), match(base, theirs)
	offsets := make([]int, len(mine)+1)
	for i, l := range mine {
		offsets[i+1] = offsets[i] + len(l)
	}
	var out strings.Builder
	var res Merged
	o, a, b := 0, 0, 0
	for {
		i := o
		for i < len(base) && (toMine[i] < 0 || toTheirs[i] < 0) {
			i++
		}
		ae, be := len(mine), len(theirs)
		if i < len(base) {
			ae, be = toMine[i], toTheirs[i]
		}
		if i > o || ae > a || be > b {
			o0, m, t := base[o:i], mine[a:ae], theirs[b:be]
			var part string
			switch {
			case equal(m, t) || !all && equal(t, o0):
				part = strings.Join(m, "")
			case !all && equal(m, o0):
				part = strings.Join(t, "")
			default:
				part = conflict(m, t)
				res.Conflicts++
			}
			if mineText := strings.Join(m, ""); part != mineText {
				res.Edits = append(res.Edits, Replace{offsets[a], offsets[ae], part})
			}
			out.WriteString(part)
		}
		if i == len(base) {
			break
		}
		out.WriteString(mine[ae])
		o, a, b = i+1, ae+1, be+1
	}
	res.Text = out.String()
	return res
}

// conflict is a part that clashes: both versions between markers, each
// on lines of its own.
func conflict(mine, theirs []string) string {
	var b strings.Builder
	side := func(lines []string) {
		for _, l := range lines {
			b.WriteString(l)
		}
		if len(lines) > 0 && !strings.HasSuffix(lines[len(lines)-1], "\n") {
			b.WriteString("\n")
		}
	}
	b.WriteString(MarkerMine + "\n")
	side(mine)
	b.WriteString(MarkerSep + "\n")
	side(theirs)
	b.WriteString(MarkerTheirs + "\n")
	return b.String()
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// maxDiff bounds the lines two texts may differ by for match to pair
// those between: past it, the lines between the ends they share are all
// taken as changed, which keeps the memory a diff takes small.
const maxDiff = 2000

// match pairs the lines of a and b that a shortest edit script between
// them keeps (Myers' algorithm): to[i] is the line of b that a's line i
// stays as, or -1 when it is removed. Pairs ascend in both.
func match(a, b []string) []int {
	to := make([]int, len(a))
	for i := range to {
		to[i] = -1
	}
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		to[pre] = pre
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		to[len(a)-1-suf] = len(b) - 1 - suf
		suf++
	}
	x, y := intern(a[pre:len(a)-suf], b[pre:len(b)-suf])
	for _, p := range myers(x, y) {
		to[pre+p[0]] = pre + p[1]
	}
	return to
}

// intern numbers the lines of a and b, equal lines alike, which makes
// them quick to compare.
func intern(a, b []string) ([]int32, []int32) {
	ids := map[string]int32{}
	num := func(lines []string) []int32 {
		out := make([]int32, len(lines))
		for i, l := range lines {
			id, ok := ids[l]
			if !ok {
				id = int32(len(ids))
				ids[l] = id
			}
			out[i] = id
		}
		return out
	}
	return num(a), num(b)
}

// myers returns the pairs of indexes of the elements a and b have in
// common along a shortest edit script between them, or none when they
// differ by more than maxDiff.
func myers(a, b []int32) [][2]int {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return nil
	}
	limit := min(n+m, maxDiff)
	off := limit + 1
	v := make([]int, 2*off+1)
	var trace [][]int // trace[d][k+d]: the furthest x on diagonal k after d steps
	for d := 0; d <= limit; d++ {
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || k != d && v[off+k-1] < v[off+k+1] {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				return backtrack(trace, a, b, d)
			}
		}
		trace = append(trace, append([]int(nil), v[off-d:off+d+1]...))
	}
	return nil
}

// backtrack follows the steps myers took from the end of a and b to their
// start, gathering the elements its diagonal moves kept.
func backtrack(trace [][]int, a, b []int32, steps int) [][2]int {
	x, y := len(a), len(b)
	var pairs [][2]int
	snake := func(toX, toY int) {
		for x > toX && y > toY {
			x--
			y--
			pairs = append(pairs, [2]int{x, y})
		}
	}
	for d := steps; d > 0; d-- {
		prev := trace[d-1]
		at := func(k int) int { return prev[k+d-1] }
		k := x - y
		var pk int
		if k == -d || k != d && at(k-1) < at(k+1) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := at(pk)
		py := px - pk
		if pk == k+1 {
			snake(px, py+1)
		} else {
			snake(px+1, py)
		}
		x, y = px, py
	}
	snake(0, 0)
	for i, j := 0, len(pairs)-1; i < j; i, j = i+1, j-1 {
		pairs[i], pairs[j] = pairs[j], pairs[i]
	}
	return pairs
}
