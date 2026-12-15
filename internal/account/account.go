// Package account parses Markdown tables of online accounts that a provider
// closes after a number of days without a sign-in, and computes when each
// one expires.
//
// In a document, the table follows a standalone "<!-- accounts -->" marker,
// optionally "<!-- accounts warn=14 -->" to change how many days ahead an
// account counts as expiring soon.
package account

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/markdown/parser"

	"notepad/internal/subscription"
)

// DefaultWarn is how many days before expiry an account needs attention.
const DefaultWarn = 7

const (
	columns = 4
	maxDays = 36500
)

// Report is the parsed result of an account table.
type Report struct {
	Items  []Item
	Errors []string
}

// Item is a valid account row.
type Item struct {
	Row        int    // 1-based row in source order
	Site       string // a web address, a domain or a name
	Account    string // the login, often an email address
	LastAccess string // the last sign-in, YYYY-MM-DD or YYYY/MM/DD as written, optionally with HH:MM
	Days       int    // days without a sign-in before the provider closes it
	Expires    string // LastAccess plus Days, written like LastAccess
	Left       int    // calendar days from today until Expires, negative once expired
	Timed      bool   // LastAccess has a time
	At         time.Time
	// Countdown describes the time left, such as "82 days left", or
	// "2d 20h left" when LastAccess has a time.
	Countdown string
}

// Headers are the columns a new table gets.
var Headers = [columns]string{"Site", "Account", "Last access", "Expires after"}

// The first four headers may use these names, compared without case,
// spaces or a trailing colon. Later columns are kept and ignored.
var headerNames = [columns][]string{
	{"site", "web/app", "app", "website", "service", "name"},
	{"account", "login", "email", "user", "username"},
	{"lastaccess", "lastlogin", "lastsignin", "lastused", "lastactive"},
	{"expiresafter", "expiredin", "expiresin", "expireafter", "inactivedays", "days"},
}

func headerKey(h string) string {
	h = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), ":"))
	return strings.Join(strings.Fields(h), "")
}

// ParseMarker reports whether text is an account tracker marker and how
// many days ahead it warns.
func ParseMarker(text string) (warn int, ok bool) {
	inner, ok := strings.CutPrefix(strings.TrimSpace(text), "<!--")
	if inner, ok = strings.CutSuffix(inner, "-->"); !ok {
		return 0, false
	}
	fields := strings.Fields(inner)
	if len(fields) == 0 || fields[0] != "accounts" || len(fields) > 2 {
		return 0, false
	}
	if len(fields) == 1 {
		return DefaultWarn, true
	}
	value, ok := strings.CutPrefix(fields[1], "warn=")
	n, err := strconv.Atoi(value)
	if !ok || err != nil || n < 0 || n > 365 || !digits(value) {
		return 0, false
	}
	return n, true
}

func digits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// ParseDate reads YYYY-MM-DD or YYYY/MM/DD and returns the separator used.
func ParseDate(raw string) (time.Time, byte, bool) {
	if len(raw) != 10 || (raw[4] != '-' && raw[4] != '/') || raw[7] != raw[4] {
		return time.Time{}, 0, false
	}
	sep := raw[4]
	t, err := time.Parse("2006"+string(sep)+"01"+string(sep)+"02", raw)
	if err != nil {
		return time.Time{}, 0, false
	}
	return t, sep, true
}

// ParseAccess reads a last access date, optionally followed by a 24-hour
// HH:MM, such as "2026-12-18 11:00". at is that instant in loc.
func ParseAccess(raw string, loc *time.Location) (at time.Time, sep byte, timed, ok bool) {
	date, hour, minute, timed, ok := subscription.SplitClock(raw)
	if !ok {
		return time.Time{}, 0, false, false
	}
	day, sep, ok := ParseDate(date)
	if !ok {
		return time.Time{}, 0, false, false
	}
	y, m, d := day.Date()
	return time.Date(y, m, d, hour, minute, 0, 0, loc), sep, timed, true
}

// fill computes Expires, Left, At and Countdown from last, the last access
// in now's zone.
func fill(it *Item, last time.Time, sep byte, timed bool, now time.Time) {
	it.Timed = timed
	it.At = last.AddDate(0, 0, it.Days)
	it.Expires = formatDate(it.At, sep) + subscription.FormatClock(it.At.Hour(), it.At.Minute(), timed)
	it.Left = int(today(it.At).Sub(today(now)).Hours() / 24)
	it.Countdown = Countdown(*it, now)
}

// Countdown describes the time left before it expires: days, as Status,
// or "2d 20h left" and "Expired 3h 10m ago" when it has a time.
func Countdown(it Item, now time.Time) string {
	if !it.Timed {
		return Status(it.Left)
	}
	switch left := it.At.Sub(now); {
	case left >= time.Minute:
		return subscription.Span(left) + " left"
	case left > -time.Minute:
		return "Expires now"
	default:
		return "Expired " + subscription.Span(-left) + " ago"
	}
}

// RemindDays is the days left for reminders. An account with a time counts
// as expiring tomorrow until that time on its last day.
func RemindDays(it Item, now time.Time) int {
	left := int(today(it.At).Sub(today(now)).Hours() / 24)
	return subscription.DaysAt(left, it.At, it.Timed, now)
}

func formatDate(t time.Time, sep byte) string {
	s := string(sep)
	return t.Format("2006" + s + "01" + s + "02")
}

// today is now's local calendar date, as a UTC midnight.
func today(now time.Time) time.Time {
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// parseDays reads "90", "90d" or "90 days".
func parseDays(raw string) (int, bool) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	for _, suffix := range []string{"days", "day", "d"} {
		if v, ok := strings.CutSuffix(raw, suffix); ok {
			raw = strings.TrimSpace(v)
			break
		}
	}
	n, err := strconv.Atoi(raw)
	if !digits(raw) || err != nil || n < 1 || n > maxDays {
		return 0, false
	}
	return n, true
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

// FromTable reads the live preview's parsed table. Days left count from the
// local calendar date of now.
func FromTable(d *parser.Document, tableIdx int, now time.Time) Report {
	rows := slices.Collect(d.Children(tableIdx))
	if len(rows) == 0 || !d.Block(rows[0]).Header {
		return Report{Errors: []string{"missing table header"}}
	}
	head := subscription.RowCells(d, rows[0])
	if len(head) < columns {
		return Report{Errors: []string{fmt.Sprintf("invalid header: expected %s", strings.Join(Headers[:], " | "))}}
	}
	for i := range columns {
		if !slices.Contains(headerNames[i], headerKey(head[i])) {
			return Report{Errors: []string{fmt.Sprintf("invalid header column %d: expected %q, got %q", i+1, Headers[i], head[i])}}
		}
	}
	var report Report
	for idx, rowIdx := range rows[1:] {
		row := idx + 1
		line := subscription.RawLineAt(d.Source(), d.Block(rowIdx).Start)
		if n := subscription.CountRowCells(line); n < columns || n > len(head) {
			report.Errors = append(report.Errors, fmt.Sprintf("row %d: expected %d-%d columns, got %d", row, columns, len(head), n))
			continue
		}
		cells := subscription.RowCells(d, rowIdx)
		var errs []string
		if cells[0] == "" {
			errs = append(errs, "missing site")
		}
		last, sep, timed, ok := ParseAccess(cells[2], now.Location())
		if !ok {
			errs = append(errs, fmt.Sprintf("invalid last access %q, use YYYY-MM-DD or YYYY-MM-DD HH:MM", cells[2]))
		}
		days, ok := parseDays(cells[3])
		if !ok {
			errs = append(errs, fmt.Sprintf("invalid days %q", cells[3]))
		}
		if len(errs) > 0 {
			report.Errors = append(report.Errors, fmt.Sprintf("row %d: %s", row, strings.Join(errs, "; ")))
			continue
		}
		it := Item{
			Row:        row,
			Site:       cells[0],
			Account:    cells[1],
			LastAccess: cells[2],
			Days:       days,
		}
		fill(&it, last, sep, timed, now)
		report.Items = append(report.Items, it)
	}
	slices.SortStableFunc(report.Items, func(a, b Item) int {
		if a.Left != b.Left {
			return a.Left - b.Left
		}
		return a.At.Compare(b.At)
	})
	return report
}

// Accessed returns it signed in on now's local date, in the same date style.
// A last access with a time gets now's time.
func Accessed(it Item, now time.Time) Item {
	sep, timed := byte('-'), false
	if _, s, t, ok := ParseAccess(it.LastAccess, now.Location()); ok {
		sep, timed = s, t
	}
	y, m, d := now.Date()
	last := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	if timed {
		last = time.Date(y, m, d, now.Hour(), now.Minute(), 0, 0, now.Location())
	}
	it.LastAccess = formatDate(last, sep) + subscription.FormatClock(last.Hour(), last.Minute(), timed)
	fill(&it, last, sep, timed, now)
	return it
}

// Name is how the site shows: the host of a web address without "www.",
// otherwise the site as written.
func Name(site string) string {
	if u := SiteURL(site); u != "" {
		if parsed, err := url.Parse(u); err == nil {
			return strings.TrimPrefix(parsed.Hostname(), "www.")
		}
	}
	return site
}

// SiteURL is the address to open for site: a web address as written, or
// https:// before a bare domain such as degoo.com. It is "" for a name.
func SiteURL(site string) string {
	if subscription.ValidURL(site) {
		return site
	}
	if strings.ContainsAny(site, " /\\:@") || !strings.Contains(strings.Trim(site, "."), ".") {
		return ""
	}
	if u := "https://" + site; subscription.ValidURL(u) {
		return u
	}
	return ""
}

// Status describes the days left, e.g. "82 days left" or "Expired 3 days ago".
func Status(left int) string {
	switch {
	case left < -1:
		return fmt.Sprintf("Expired %d days ago", -left)
	case left == -1:
		return "Expired yesterday"
	case left == 0:
		return "Expires today"
	case left == 1:
		return "1 day left"
	default:
		return fmt.Sprintf("%d days left", left)
	}
}

func fields(it Item) []string {
	out := []string{it.Site, it.Account, it.LastAccess, strconv.Itoa(it.Days)}
	for i, v := range out {
		out[i] = strings.ReplaceAll(strings.TrimSpace(v), "|", "\\|")
	}
	return out
}

// Rewrite returns table with one row changed. A zero original adds a row,
// a nil replacement deletes it. Cells after the fourth are kept.
func Rewrite(table string, original Item, replacement *Item) (string, error) {
	body := strings.TrimRight(table, "\n")
	suffix := table[len(body):]
	lines := strings.Split(body, "\n")
	if len(lines) < 2 {
		return "", errors.New("Missing account table")
	}
	now := time.Now()
	before := Parse(table, now)
	row := original.Row
	if row != 0 && (row > len(lines)-2 || !slices.ContainsFunc(before.Items, func(it Item) bool {
		return it.Row == row && it.Site == original.Site && it.Account == original.Account
	})) {
		return "", errors.New("Account no longer exists")
	}
	if replacement == nil {
		if row == 0 {
			return "", errors.New("Select an account to delete")
		}
		return strings.Join(slices.Delete(lines, row+1, row+2), "\n") + suffix, nil
	}
	next := fields(*replacement)
	for _, v := range next {
		if strings.ContainsAny(v, "\r\n") {
			return "", errors.New("Each field must fit on one line")
		}
	}
	if row == 0 {
		lines = append(lines, "| "+strings.Join(next, " | ")+" |")
		row = len(lines) - 2
	} else {
		if slices.Equal(fields(original), next) {
			return table, nil
		}
		lines[row+1] = subscription.ChangeCells(lines[row+1], fields(original), next)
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
