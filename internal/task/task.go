// Package task parses Markdown to-do tables: a task name, an optional due
// date and time, an optional repeat rule and whether the task is done.
//
// In a document, the table follows a standalone "<!-- tasks -->" marker.
package task

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/markdown/parser"

	"notepad/internal/subscription"
)

// Marker starts a task tracker.
const Marker = "<!-- tasks -->"

const minColumns = 3

// Headers are the columns a new table gets.
var Headers = []string{"Task", "Due", "Repeat", "Done"}

// The first three headers may use these names, compared without case,
// spaces or a trailing colon. A later column named like doneNames records
// completion; other columns, such as a hand-written "Time left", are kept
// and ignored.
var headerNames = [minColumns][]string{
	{"task", "tasks", "name", "title", "todo", "to-do"},
	{"due", "deadline", "date", "duedate", "when"},
	{"repeat", "repeats", "recurrence", "recurring", "every", "frequency"},
}

var doneNames = []string{"done", "completed", "complete", "finished"}

func headerKey(h string) string {
	h = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), ":"))
	return strings.Join(strings.Fields(h), "")
}

// Rule is how a task repeats. Its zero value never repeats.
type Rule struct {
	Unit string // "day", "weekday", "week", "month" or "year"
	N    int
}

// Item is a valid task row.
type Item struct {
	Row    int       // 1-based row in source order
	Name   string    // what to do
	Due    string    // as written: YYYY-MM-DD, optionally followed by HH:MM
	Repeat string    // as written, such as "weekly" or "every 2 weeks"
	Done   string    // as written; empty while the task is open
	At     time.Time // the due date in now's zone, with the time when Timed
	Timed  bool
	Rule   Rule
	Cells  []string // every cell of the row, unescaped
}

// Completed reports whether the task is checked off.
func (it Item) Completed() bool { return it.Done != "" }

// Dated reports whether the task has a due date.
func (it Item) Dated() bool { return !it.At.IsZero() }

// Report is the parsed result of a task table.
type Report struct {
	Items  []Item
	Errors []string
}

// Open returns the tasks still to do, soonest first, undated last.
func (r Report) Open() []Item {
	return slices.DeleteFunc(slices.Clone(r.Items), Item.Completed)
}

// Finished returns the checked-off tasks in table order.
func (r Report) Finished() []Item {
	return slices.DeleteFunc(slices.Clone(r.Items), func(it Item) bool { return !it.Completed() })
}

// ParseMarker reports whether text is a task tracker marker.
func ParseMarker(text string) bool {
	inner, ok := strings.CutPrefix(strings.TrimSpace(text), "<!--")
	if inner, ok = strings.CutSuffix(inner, "-->"); !ok {
		return false
	}
	f := strings.Fields(inner)
	return len(f) == 1 && f[0] == "tasks"
}

// ParseDue reads YYYY-MM-DD or YYYY/MM/DD, optionally followed by a 24-hour
// HH:MM, in loc.
func ParseDue(raw string, loc *time.Location) (at time.Time, timed, ok bool) {
	raw = strings.TrimSpace(raw)
	if len(raw) < 10 || (raw[4] != '-' && raw[4] != '/') || raw[7] != raw[4] {
		return time.Time{}, false, false
	}
	sep := string(raw[4])
	day, err := time.ParseInLocation("2006"+sep+"01"+sep+"02", raw[:10], loc)
	if err != nil {
		return time.Time{}, false, false
	}
	rest := strings.TrimSpace(raw[10:])
	if rest == "" {
		return day, false, true
	}
	if raw[10] != ' ' {
		return time.Time{}, false, false
	}
	clock, err := time.Parse("15:04", rest)
	if err != nil {
		return time.Time{}, false, false
	}
	y, m, d := day.Date()
	return time.Date(y, m, d, clock.Hour(), clock.Minute(), 0, 0, loc), true, true
}

// FormatDue writes at like layout, a due value as written: same separator,
// and a time only when timed.
func FormatDue(at time.Time, timed bool, layout string) string {
	sep := "-"
	if len(layout) >= 5 && layout[4] == '/' {
		sep = "/"
	}
	out := at.Format("2006" + sep + "01" + sep + "02")
	if timed {
		out += " " + at.Format("15:04")
	}
	return out
}

var units = map[string]string{
	"day": "day", "days": "day", "d": "day",
	"week": "week", "weeks": "week", "w": "week",
	"month": "month", "months": "month", "m": "month",
	"year": "year", "years": "year", "y": "year",
}

// ParseRule reads a repeat value: empty, "none", "daily", "weekdays",
// "weekly", "biweekly", "monthly", "yearly", or "every N days|weeks|months|years".
func ParseRule(raw string) (Rule, bool) {
	v := strings.Join(strings.Fields(strings.ToLower(raw)), " ")
	switch v {
	case "", "-", "none", "never", "no", "once":
		return Rule{}, true
	case "daily", "every day":
		return Rule{"day", 1}, true
	case "weekdays", "every weekday", "workdays":
		return Rule{"weekday", 1}, true
	case "weekly", "every week":
		return Rule{"week", 1}, true
	case "biweekly", "fortnightly":
		return Rule{"week", 2}, true
	case "monthly", "every month":
		return Rule{"month", 1}, true
	case "yearly", "annually", "annual", "every year":
		return Rule{"year", 1}, true
	}
	v = strings.TrimPrefix(v, "every ")
	num := strings.TrimRight(v, "abcdefghijklmnopqrstuvwxyz ")
	unit, ok := units[strings.TrimSpace(v[len(num):])]
	n, err := strconv.Atoi(num)
	if !ok || err != nil || n < 1 || n > 999 || num != strconv.Itoa(n) {
		return Rule{}, false
	}
	return Rule{unit, n}, true
}

// Label names a rule, such as "Weekly" or "Every 2 weeks"; "" never repeats.
func (r Rule) Label() string {
	switch {
	case r.Unit == "":
		return ""
	case r.Unit == "weekday":
		return "Weekdays"
	case r.N == 1:
		return map[string]string{"day": "Daily", "week": "Weekly", "month": "Monthly", "year": "Yearly"}[r.Unit]
	}
	return fmt.Sprintf("Every %d %ss", r.N, r.Unit)
}

// addMonths keeps the day of month where it can and otherwise uses the
// month's last day, so Jan 31 is followed by Feb 28.
func addMonths(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(n), 1, t.Hour(), t.Minute(), 0, 0, t.Location())
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(d, last)-1)
}

func (r Rule) step(t time.Time) time.Time {
	switch r.Unit {
	case "day":
		return t.AddDate(0, 0, r.N)
	case "weekday":
		t = t.AddDate(0, 0, 1)
		for t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
			t = t.AddDate(0, 0, 1)
		}
		return t
	case "week":
		return t.AddDate(0, 0, 7*r.N)
	case "month":
		return addMonths(t, r.N)
	case "year":
		return addMonths(t, 12*r.N)
	}
	return t
}

// day is t's calendar date as a UTC midnight, for counting whole days.
func day(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// DaysUntil counts calendar days from now's date to the due date.
func DaysUntil(it Item, now time.Time) int {
	return int(day(it.At).Sub(day(now.In(it.At.Location()))).Hours() / 24)
}

// Complete checks a task off on now's date. A repeating task stays open and
// moves to its first occurrence after now (after today for a date).
func Complete(it Item, now time.Time) Item {
	if it.Rule.Unit == "" || !it.Dated() {
		it.Done = day(now).Format(time.DateOnly)
		return it
	}
	nowLocal := now.In(it.At.Location())
	nowDay := day(nowLocal)
	after := func(t time.Time) bool {
		if it.Timed {
			return t.After(now)
		}
		return day(t).After(nowDay)
	}
	var next time.Time
	switch it.Rule.Unit {
	case "day", "week":
		stepDays := it.Rule.N
		if it.Rule.Unit == "week" {
			stepDays *= 7
		}
		k := 1
		if diff := int(nowDay.Sub(day(it.At)).Hours() / 24); diff > 0 {
			k = max(1, diff/stepDays)
		}
		next = it.At.AddDate(0, 0, k*stepDays)
		for !after(next) {
			next = next.AddDate(0, 0, stepDays)
		}
	case "weekday":
		next = it.At
		if nowDay.After(day(next)) {
			// Jump to the day before nowLocal (keeping the time of day) so
			// stepping lands on the exact first weekday after now.
			y, m, d := nowLocal.Date()
			next = time.Date(y, m, d-1, it.At.Hour(), it.At.Minute(), 0, 0, it.At.Location())
		}
		next = it.Rule.step(next)
		for !after(next) {
			next = it.Rule.step(next)
		}
	case "month", "year":
		stepMonths := it.Rule.N
		if it.Rule.Unit == "year" {
			stepMonths *= 12
		}
		y0, m0, _ := it.At.Date()
		y1, m1, _ := nowLocal.Date()
		k := 1
		if diff := (y1-y0)*12 + int(m1-m0); diff > 0 {
			k = max(1, diff/stepMonths)
		}
		// Count months from the original date so Jan 31 stays the 31st
		// where a month has one.
		for {
			next = addMonths(it.At, k*stepMonths)
			if after(next) {
				break
			}
			k++
		}
	default:
		next = it.Rule.step(it.At)
	}
	it.At = next
	it.Due = FormatDue(next, it.Timed, it.Due)
	return it
}

// Reopen marks a finished task as still to do.
func Reopen(it Item) Item {
	it.Done = ""
	return it
}

// RemindAt is when a reminder is due: the due time, or 09:00 on a date.
func RemindAt(it Item) time.Time {
	if it.Timed || !it.Dated() {
		return it.At
	}
	y, m, d := it.At.Date()
	return time.Date(y, m, d, 9, 0, 0, 0, it.At.Location())
}

// Level grades how urgent an open task is.
type Level int

const (
	NoDate Level = iota
	Later
	Today
	Overdue
)

// Left is the time left before a task is due, such as "Tomorrow" or
// "Overdue 3 days", or "in 2d 20h" and "Overdue 3h 10m" for a task with a
// time, and how urgent it is.
func Left(it Item, now time.Time) (string, Level) {
	if !it.Dated() {
		return "", NoDate
	}
	days := DaysUntil(it, now)
	if it.Timed {
		d := it.At.Sub(now)
		switch {
		case d <= -time.Minute:
			return "Overdue " + subscription.Span(-d), Overdue
		case d < time.Minute:
			return "Due now", Today
		case days == 0:
			return "in " + subscription.Span(d), Today
		}
		return "in " + subscription.Span(d), Later
	}
	switch {
	case days < -1:
		return fmt.Sprintf("Overdue %d days", -days), Overdue
	case days == -1:
		return "Overdue 1 day", Overdue
	case days == 0:
		return "Today", Today
	case days == 1:
		return "Tomorrow", Later
	}
	return fmt.Sprintf("in %d days", days), Later
}

// When describes the due date, such as "Today 17:00", "Tomorrow" or
// "Mon, Dec 21", adding the year when it differs from now's.
func When(it Item, now time.Time) string {
	if !it.Dated() {
		return ""
	}
	var out string
	switch DaysUntil(it, now) {
	case -1:
		out = "Yesterday"
	case 0:
		out = "Today"
	case 1:
		out = "Tomorrow"
	default:
		out = it.At.Format("Mon, Jan 2")
		if it.At.Year() != now.Year() {
			out += ", " + strconv.Itoa(it.At.Year())
		}
	}
	if it.Timed {
		out += " " + it.At.Format("15:04")
	}
	return out
}

func notDone(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "-", "no", "[ ]", "☐", "open", "todo":
		return true
	}
	return false
}

// Parse parses a raw Markdown table without its marker.
func Parse(table string, now time.Time) Report {
	d := parser.New(parser.ExtTables)
	d.Set(table)
	if d.Len() < 2 || d.Block(1).Kind != parser.Table || d.Block(1).Next != d.Len() {
		return Report{Errors: []string{"expected a single Markdown table"}}
	}
	return FromTable(d, 1, now)
}

// doneColumn finds the Done column after the first three, or -1.
func doneColumn(head []string) int {
	for i := minColumns; i < len(head); i++ {
		if slices.Contains(doneNames, headerKey(head[i])) {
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

// FromTable reads the live preview's parsed table. Dates and times are in
// now's zone. Open tasks come first, soonest first, then undated and done
// tasks in table order.
func FromTable(d *parser.Document, tableIdx int, now time.Time) Report {
	rows := slices.Collect(d.Children(tableIdx))
	head, err := header(d, rows)
	if err != nil {
		return Report{Errors: []string{err.Error()}}
	}
	done := doneColumn(head)
	var report Report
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
		it := Item{Row: row, Name: cells[0], Due: cells[1], Repeat: cells[2], Cells: cells}
		if done >= 0 && !notDone(cells[done]) {
			it.Done = cells[done]
		}
		var errs []string
		if it.Name == "" {
			errs = append(errs, "missing task")
		}
		if it.Due != "" {
			var ok bool
			if it.At, it.Timed, ok = ParseDue(it.Due, now.Location()); !ok {
				errs = append(errs, fmt.Sprintf("invalid due %q, use YYYY-MM-DD or YYYY-MM-DD HH:MM", it.Due))
			}
		}
		var ok bool
		if it.Rule, ok = ParseRule(it.Repeat); !ok {
			errs = append(errs, fmt.Sprintf("invalid repeat %q, use daily, weekdays, weekly, monthly, yearly or every 2 weeks", it.Repeat))
		} else if it.Rule.Unit != "" && it.Due == "" {
			errs = append(errs, "a repeating task needs a due date")
		}
		if len(errs) > 0 {
			report.Errors = append(report.Errors, fmt.Sprintf("row %d: %s", row, strings.Join(errs, "; ")))
			continue
		}
		report.Items = append(report.Items, it)
	}
	rank := func(it Item) int {
		switch {
		case it.Completed():
			return 2
		case !it.Dated():
			return 1
		}
		return 0
	}
	slices.SortStableFunc(report.Items, func(a, b Item) int {
		if ra, rb := rank(a), rank(b); ra != rb || ra != 0 {
			return ra - rb
		}
		return a.At.Compare(b.At)
	})
	return report
}

func escape(v string) string {
	return strings.ReplaceAll(strings.TrimSpace(v), "|", "\\|")
}

// cellsFor lays out it's cells over width columns with Done at done.
func cellsFor(it Item, base []string, width, done int) []string {
	out := make([]string, width)
	copy(out, base)
	out[0], out[1], out[2] = it.Name, it.Due, it.Repeat
	if done >= 0 {
		out[done] = it.Done
	}
	for i, v := range out {
		out[i] = escape(v)
	}
	return out
}

// Rewrite returns table with one row changed. A zero original adds a row,
// a nil replacement deletes it. Checking off a task in a table without a
// Done column adds one at the end. Other cells are kept.
func Rewrite(table string, original Item, replacement *Item) (string, error) {
	body := strings.TrimRight(table, "\n")
	suffix := table[len(body):]
	lines := strings.Split(body, "\n")
	if len(lines) < 2 {
		return "", errors.New("Missing task table")
	}
	now := time.Now()
	before := Parse(table, now)
	row := original.Row
	if row != 0 && (row > len(lines)-2 || !slices.ContainsFunc(before.Items, func(it Item) bool {
		return it.Row == row && it.Name == original.Name && it.Due == original.Due
	})) {
		return "", errors.New("Task no longer exists")
	}
	if replacement == nil {
		if row == 0 {
			return "", errors.New("Select a task to delete")
		}
		return strings.Join(slices.Delete(lines, row+1, row+2), "\n") + suffix, nil
	}
	for _, v := range []string{replacement.Name, replacement.Due, replacement.Repeat, replacement.Done} {
		if strings.ContainsAny(v, "\r\n") {
			return "", errors.New("Each field must fit on one line")
		}
	}
	d := parser.New(parser.ExtTables)
	d.Set(body)
	head, err := header(d, slices.Collect(d.Children(1)))
	if err != nil {
		return "", err
	}
	done := doneColumn(head)
	width := minColumns
	if replacement.Done != "" && done < 0 {
		// Pad short rows so the new column lines up under its header.
		done = len(head)
		lines[0] = subscription.AppendCells(lines[0], []string{"Done"})
		lines[1] = subscription.AppendCells(lines[1], []string{"---"})
		for i := 2; i < len(lines); i++ {
			pad := max(len(head)-subscription.CountRowCells(lines[i]), 0)
			lines[i] = subscription.AppendCells(lines[i], make([]string, pad+1))
		}
	}
	if done >= 0 {
		width = done + 1
	}
	if row == 0 {
		lines = append(lines, "| "+strings.Join(cellsFor(*replacement, nil, width, done), " | ")+" |")
		row = len(lines) - 2
	} else {
		line := lines[row+1]
		if n := subscription.CountRowCells(line); n < width {
			line = subscription.AppendCells(line, make([]string, width-n))
		}
		old := cellsFor(original, original.Cells, width, -1)
		for i := minColumns; i < width; i++ {
			if i < len(original.Cells) {
				old[i] = escape(original.Cells[i])
			} else {
				old[i] = ""
			}
		}
		next := cellsFor(*replacement, original.Cells, width, done)
		if slices.Equal(old, next) && line == lines[row+1] {
			return table, nil
		}
		lines[row+1] = subscription.ChangeCells(line, old, next)
	}
	out := strings.Join(lines, "\n") + suffix
	// Check with the preview's parser; never write a row it would reject.
	after := Parse(out, now)
	if slices.ContainsFunc(after.Items, func(it Item) bool { return it.Row == row }) && len(after.Errors) <= len(before.Errors) {
		return out, nil
	}
	for _, msg := range after.Errors {
		if strings.HasPrefix(msg, fmt.Sprintf("row %d:", row)) {
			return "", errors.New(msg)
		}
	}
	return "", errors.New("Check the table headers and field values")
}
