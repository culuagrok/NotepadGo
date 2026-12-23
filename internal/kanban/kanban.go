// Package kanban parses Markdown kanban boards: a table with one row per
// card, the lane it is in and an optional due date and time.
//
// In a document, the table follows a standalone "<!-- kanban -->" marker,
// which may name the lanes in order: "<!-- kanban: To do, Doing, Done -->".
package kanban

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/markdown/parser"

	"notepad/internal/subscription"
	"notepad/internal/task"
)

// Marker starts a board with the default lanes.
const Marker = "<!-- kanban -->"

// DefaultLanes are a board's lanes when its marker names none.
var DefaultLanes = []string{"To do", "Doing", "Done"}

// Headers are the columns a new table gets.
var Headers = []string{"Card", "Status", "Due"}

const minColumns = 2

// The first two headers may use these names, compared without case, spaces
// or a trailing colon. A later column named like dueNames holds the due
// date; other columns, such as notes, are kept and ignored.
var headerNames = [minColumns][]string{
	{"card", "cards", "task", "tasks", "item", "title", "name", "todo", "to-do"},
	{"status", "lane", "column", "stage", "state", "list"},
}

var dueNames = []string{"due", "deadline", "date", "duedate", "when"}

func headerKey(h string) string {
	h = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), ":"))
	return strings.Join(strings.Fields(h), "")
}

// laneKey compares lane names without case or extra spaces.
func laneKey(name string) string {
	return strings.Join(strings.Fields(strings.ToLower(name)), " ")
}

// Item is a valid card row.
type Item struct {
	Row    int       // 1-based row in source order
	Name   string    // what the card says
	Status string    // as written; empty puts the card in the first lane
	Due    string    // as written: YYYY-MM-DD, optionally followed by HH:MM
	Lane   int       // index into Report.Lanes
	At     time.Time // the due date in now's zone, with the time when Timed
	Timed  bool
	Cells  []string // every cell of the row, unescaped
}

// Dated reports whether the card has a due date.
func (it Item) Dated() bool { return !it.At.IsZero() }

// Task is the card as a one-time task, for due-date labels.
func (it Item) Task() task.Item {
	return task.Item{Row: it.Row, Name: it.Name, Due: it.Due, At: it.At, Timed: it.Timed}
}

// Lane is a column of the board and its cards in table order.
type Lane struct {
	Name  string
	Items []Item
}

// Report is the parsed result of a board.
type Report struct {
	Lanes  []Lane
	Items  []Item // every valid card in table order
	Errors []string
	// DoneLane is the last of two or more lanes the marker names, or of
	// DefaultLanes, -1 for none: lanes of other statuses come after it.
	DoneLane int
}

// Done reports whether lane holds finished cards.
func (r Report) Done(lane int) bool { return r.DoneLane >= 0 && lane == r.DoneLane }

// ParseMarker reports whether text is a board marker, and the lanes it
// names; nil names none, for DefaultLanes.
func ParseMarker(text string) (lanes []string, ok bool) {
	inner, ok := strings.CutPrefix(strings.TrimSpace(text), "<!--")
	if inner, ok = strings.CutSuffix(inner, "-->"); !ok {
		return nil, false
	}
	rest, ok := strings.CutPrefix(strings.TrimSpace(inner), "kanban")
	if !ok {
		return nil, false
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return nil, true
	}
	rest, ok = strings.CutPrefix(rest, ":")
	if !ok {
		return nil, false
	}
	seen := map[string]bool{}
	for _, name := range strings.Split(rest, ",") {
		name = strings.Join(strings.Fields(name), " ")
		if key := laneKey(name); key != "" && !seen[key] {
			seen[key] = true
			lanes = append(lanes, name)
		}
	}
	return lanes, true
}

// Parse parses a raw Markdown table without its marker.
func Parse(table string, lanes []string, now time.Time) Report {
	d := parser.New(parser.ExtTables)
	d.Set(table)
	if d.Len() < 2 || d.Block(1).Kind != parser.Table || d.Block(1).Next != d.Len() {
		return Report{Errors: []string{"expected a single Markdown table"}}
	}
	return FromTable(d, 1, lanes, now)
}

// dueColumn finds the Due column after the first two, or -1.
func dueColumn(head []string) int {
	for i := minColumns; i < len(head); i++ {
		if slices.Contains(dueNames, headerKey(head[i])) {
			return i
		}
	}
	return -1
}

func header(d *parser.Document, rows []int) ([]string, error) {
	if len(rows) == 0 || !d.Block(rows[0]).Header {
		return nil, errors.New("missing table header")
	}
	head := subscription.RowCells(d, rows[0])
	if len(head) < minColumns {
		return nil, fmt.Errorf("invalid header: expected %s", strings.Join(Headers, " | "))
	}
	for i := range minColumns {
		if !slices.Contains(headerNames[i], headerKey(head[i])) {
			return nil, fmt.Errorf("invalid header column %d: expected %q, got %q", i+1, Headers[i], head[i])
		}
	}
	return head, nil
}

// FromTable reads the live preview's parsed table. The board has lanes,
// or DefaultLanes when nil, and then a lane for each other status in the
// order the table first uses it. Dates and times are in now's zone.
func FromTable(d *parser.Document, tableIdx int, lanes []string, now time.Time) Report {
	if lanes == nil {
		lanes = DefaultLanes
	}
	report := Report{DoneLane: -1}
	index := map[string]int{}
	for _, name := range lanes {
		if key := laneKey(name); key != "" {
			if _, dup := index[key]; !dup {
				index[key] = len(report.Lanes)
				report.Lanes = append(report.Lanes, Lane{Name: name})
			}
		}
	}
	if len(report.Lanes) > 1 {
		report.DoneLane = len(report.Lanes) - 1
	}
	rows := slices.Collect(d.Children(tableIdx))
	head, err := header(d, rows)
	if err != nil {
		report.Errors = []string{err.Error()}
		return report
	}
	due := dueColumn(head)
	for idx, rowIdx := range rows[1:] {
		row := idx + 1
		line := subscription.RawLineAt(d.Source(), d.Block(rowIdx).Start)
		if n := subscription.CountRowCells(line); n > len(head) {
			report.Errors = append(report.Errors, fmt.Sprintf("row %d: expected at most %d columns, got %d", row, len(head), n))
			continue
		}
		cells := subscription.RowCells(d, rowIdx)
		for len(cells) < len(head) {
			cells = append(cells, "")
		}
		it := Item{Row: row, Name: cells[0], Status: cells[1], Cells: cells}
		if due >= 0 {
			it.Due = cells[due]
		}
		var errs []string
		if it.Name == "" {
			errs = append(errs, "missing card")
		}
		if it.Due != "" {
			var ok bool
			if it.At, it.Timed, ok = task.ParseDue(it.Due, now.Location()); !ok {
				errs = append(errs, fmt.Sprintf("invalid due %q, use YYYY-MM-DD or YYYY-MM-DD HH:MM", it.Due))
			}
		}
		if len(errs) > 0 {
			report.Errors = append(report.Errors, fmt.Sprintf("row %d: %s", row, strings.Join(errs, "; ")))
			continue
		}
		if key := laneKey(it.Status); key != "" {
			lane, ok := index[key]
			if !ok {
				lane = len(report.Lanes)
				index[key] = lane
				report.Lanes = append(report.Lanes, Lane{Name: strings.Join(strings.Fields(it.Status), " ")})
			}
			it.Lane = lane
		}
		if len(report.Lanes) == 0 {
			report.Lanes = append(report.Lanes, Lane{Name: DefaultLanes[0]})
		}
		report.Items = append(report.Items, it)
		report.Lanes[it.Lane].Items = append(report.Lanes[it.Lane].Items, it)
	}
	return report
}

// escape writes v as a cell. A space after a last backslash keeps it from
// escaping the delimiter in a table without padding.
func escape(v string) string {
	v = strings.ReplaceAll(strings.TrimSpace(v), "|", "\\|")
	if strings.HasSuffix(v, "\\") {
		v += " "
	}
	return v
}

// cellsFor lays out it's cells over width columns with Due at due.
func cellsFor(it Item, base []string, width, due int) []string {
	out := make([]string, width)
	copy(out, base)
	out[0], out[1] = it.Name, it.Status
	if due >= 0 {
		out[due] = it.Due
	}
	for i, v := range out {
		out[i] = escape(v)
	}
	return out
}

// board is a table split into lines, with what its rows need to change.
type board struct {
	lines  []string
	suffix string
	head   []string
	due    int
	before Report
}

func load(table string) (*board, error) {
	body := strings.TrimRight(table, "\n")
	b := &board{suffix: table[len(body):], lines: strings.Split(body, "\n")}
	if len(b.lines) < 2 {
		return nil, errors.New("Missing card table")
	}
	d := parser.New(parser.ExtTables)
	d.Set(body)
	if d.Len() < 2 || d.Block(1).Kind != parser.Table {
		return nil, errors.New("Missing card table")
	}
	head, err := header(d, slices.Collect(d.Children(1)))
	if err != nil {
		return nil, err
	}
	b.head, b.due = head, dueColumn(head)
	b.before = Parse(table, nil, time.Now())
	return b, nil
}

// has reports whether the card it is still at its row.
func (b *board) has(it Item) bool {
	return it.Row > 0 && it.Row <= len(b.lines)-2 && slices.ContainsFunc(b.before.Items, func(c Item) bool {
		return c.Row == it.Row && c.Name == it.Name && c.Status == it.Status && c.Due == it.Due
	})
}

// width is how many cells a row needs for the columns the board writes.
func (b *board) width() int { return max(minColumns, b.due+1) }

// addDue adds a Due column at the end, padding short rows so it lines up
// under its header.
func (b *board) addDue() {
	b.due = len(b.head)
	b.lines[0] = subscription.AppendCells(b.lines[0], []string{"Due"})
	b.lines[1] = subscription.AppendCells(b.lines[1], []string{"---"})
	for i := 2; i < len(b.lines); i++ {
		pad := max(len(b.head)-subscription.CountRowCells(b.lines[i]), 0)
		b.lines[i] = subscription.AppendCells(b.lines[i], make([]string, pad+1))
	}
	b.head = append(b.head, "Due")
}

// change rewrites the row of original to say next, keeping other cells.
func (b *board) change(original, next Item) {
	width := b.width()
	line := b.lines[original.Row+1]
	if n := subscription.CountRowCells(line); n < width {
		line = subscription.AppendCells(line, make([]string, width-n))
	}
	old := make([]string, width)
	for i := range old {
		if i < len(original.Cells) {
			old[i] = escape(original.Cells[i])
		}
	}
	b.lines[original.Row+1] = subscription.ChangeCells(line, old, cellsFor(next, original.Cells, width, b.due))
}

// result checks the board with the preview's parser: row must be a card,
// and no row may fail that did not before.
func (b *board) result(row int) (string, error) {
	out := strings.Join(b.lines, "\n") + b.suffix
	after := Parse(out, nil, time.Now())
	if slices.ContainsFunc(after.Items, func(it Item) bool { return it.Row == row }) && len(after.Errors) <= len(b.before.Errors) {
		return out, nil
	}
	for _, msg := range after.Errors {
		if strings.HasPrefix(msg, fmt.Sprintf("row %d:", row)) {
			return "", errors.New(msg)
		}
	}
	return "", errors.New("Check the table headers and field values")
}

// Rewrite returns table with one card changed. A zero original adds a card
// at the end, a nil replacement deletes it. A due date in a table without
// a Due column adds one at the end. Other cells are kept.
func Rewrite(table string, original Item, replacement *Item) (string, error) {
	b, err := load(table)
	if err != nil {
		return "", err
	}
	row := original.Row
	if row != 0 && !b.has(original) {
		return "", errors.New("Card no longer exists")
	}
	if replacement == nil {
		if row == 0 {
			return "", errors.New("Select a card to delete")
		}
		return strings.Join(slices.Delete(b.lines, row+1, row+2), "\n") + b.suffix, nil
	}
	for _, v := range []string{replacement.Name, replacement.Status, replacement.Due} {
		if strings.ContainsAny(v, "\r\n") {
			return "", errors.New("Each field must fit on one line")
		}
	}
	if replacement.Due != "" && b.due < 0 {
		b.addDue()
	}
	if row == 0 {
		b.lines = append(b.lines, "| "+strings.Join(cellsFor(*replacement, nil, b.width(), b.due), " | ")+" |")
		row = len(b.lines) - 2
	} else {
		b.change(original, *replacement)
	}
	return b.result(row)
}

// Move puts a card in lane status, written as given, before the card at
// row before, or at the end of the table, and so of its lane, for 0.
func Move(table string, it Item, status string, before int) (string, error) {
	b, err := load(table)
	if err != nil {
		return "", err
	}
	if !b.has(it) {
		return "", errors.New("Card no longer exists")
	}
	rows := len(b.lines) - 2
	if before < 0 || before > rows {
		return "", errors.New("Card no longer exists")
	}
	if strings.ContainsAny(status, "\r\n") {
		return "", errors.New("Each field must fit on one line")
	}
	next := it
	next.Status = status
	b.change(it, next)
	row := it.Row
	if before != row && !(before == 0 && row == rows) {
		line := b.lines[row+1]
		b.lines = slices.Delete(b.lines, row+1, row+2)
		at := len(b.lines)
		if before > 0 {
			if before > row {
				before--
			}
			at = before + 1
		}
		b.lines = slices.Insert(b.lines, at, line)
		row = at - 1
	}
	out, err := b.result(row)
	if err == nil && out == table {
		return table, nil
	}
	return out, err
}
