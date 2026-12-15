// Package subscription parses Markdown subscription tables and computes
// renewal countdowns, sorted items, validation errors, and exact per-currency
// monthly and yearly cost totals.
//
// In a document, a subscription table is preceded by a standalone
// "<!-- subscriptions -->" marker (with optional blank lines); Parse receives
// only the raw Markdown table without that marker.
package subscription

import (
	"cmp"
	"fmt"
	"maps"
	"math/big"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// Report is the parsed result of a subscription Markdown table.
type Report struct {
	Items  []Item
	Totals []Total
	Errors []string
}

// Item is a validated subscription row.
type Item struct {
	Row       int
	Name      string
	Price     string
	Currency  string
	Cycle     string
	Next      string
	Status    string
	Countdown string
	Days      int
	URL       string
	AutoRenew bool
	Anchor    int
	// Timed is set when Next has a time, such as "2027-01-01 09:00"; At is
	// then the instant it falls due in now's zone.
	Timed bool
	At    time.Time
}

// Total is the aggregated cost of active subscriptions in a single currency.
type Total struct {
	Currency string
	Monthly  string
	Yearly   string
}

const (
	maxPriceLen = 32
	minColumns  = 6
)

var (
	expectedHeaders = [9]string{"Name", "Price", "Currency", "Cycle", "Next", "Status", "URL", "AutoRenew", "Anchor"}
	rat12           = big.NewRat(12, 1)
)

// Parse parses a raw Markdown subscription table (without its leading marker)
// and evaluates renewal countdowns relative to the local calendar date of now.
func Parse(table string, now time.Time) Report {
	d := parser.New(parser.ExtTables)
	d.Set(table)

	if d.Len() < 2 || d.Block(1).Kind != parser.Table || d.Block(1).Next != d.Len() {
		return Report{Errors: []string{"expected a single Markdown table"}}
	}
	return FromTable(d, 1, now)
}

// FromTable reuses the live preview's parsed table as the caret moves.
// The returned report holds no references to mutable parser blocks.
func FromTable(d *parser.Document, tableIdx int, now time.Time) Report {
	rows := slices.Collect(d.Children(tableIdx))
	if len(rows) == 0 || !d.Block(rows[0]).Header {
		return Report{Errors: []string{"missing table header"}}
	}

	headerCells := rowCells(d, rows[0])
	colCount := len(headerCells)
	if colCount < minColumns || colCount > len(expectedHeaders) {
		return Report{Errors: []string{fmt.Sprintf(
			"invalid header: expected %d-%d columns (%s), got %d",
			minColumns, len(expectedHeaders), strings.Join(expectedHeaders[:], " | "), colCount,
		)}}
	}
	for i := range colCount {
		if !strings.EqualFold(headerCells[i], expectedHeaders[i]) {
			return Report{Errors: []string{fmt.Sprintf(
				"invalid header column %d: expected %q, got %q", i+1, expectedHeaders[i], headerCells[i],
			)}}
		}
	}

	ny, nm, nd := now.Date()
	todayUTC := time.Date(ny, nm, nd, 0, 0, 0, 0, time.UTC)

	var report Report
	yearlyTotals := map[string]*big.Rat{}

	for idx, rowIdx := range rows[1:] {
		rowNum := idx + 1
		line := rawLineAt(d.Source(), d.Block(rowIdx).Start)
		if n := countRowCells(line); n < minColumns || n > colCount {
			if colCount == minColumns {
				report.Errors = append(report.Errors, fmt.Sprintf(
					"row %d: expected %d columns, got %d", rowNum, colCount, n,
				))
			} else {
				report.Errors = append(report.Errors, fmt.Sprintf(
					"row %d: expected %d-%d columns, got %d", rowNum, minColumns, colCount, n,
				))
			}
			continue
		}

		cells := rowCells(d, rowIdx)
		name := cells[0]
		priceRaw := cells[1]
		currencyRaw := cells[2]
		cycleRaw := cells[3]
		nextRaw := cells[4]
		statusRaw := cells[5]

		var rowErrs []string

		if name == "" {
			rowErrs = append(rowErrs, "missing name")
		}

		cycle := strings.ToLower(cycleRaw)
		factor := annualFactor(cycle)
		validCycle := factor > 0 || cycle == "free"
		if !validCycle {
			rowErrs = append(rowErrs, fmt.Sprintf("invalid cycle %q", cycleRaw))
		}

		status := strings.ToLower(statusRaw)
		validStatus := isValidStatus(status)
		if !validStatus {
			rowErrs = append(rowErrs, fmt.Sprintf("invalid status %q", statusRaw))
		}

		var priceRat *big.Rat
		var priceStr string
		if cycle == "free" && priceRaw == "" {
			priceRat = new(big.Rat)
			priceStr = "0.00"
		} else if r, s, ok := parsePrice(priceRaw); !ok {
			rowErrs = append(rowErrs, fmt.Sprintf("invalid price %.40q", priceRaw))
		} else if cycle == "free" && r.Sign() != 0 {
			rowErrs = append(rowErrs, fmt.Sprintf("free cycle must have zero price, got %q", priceRaw))
		} else {
			priceRat = r
			priceStr = s
		}

		currency := strings.ToUpper(currencyRaw)
		if !(cycle == "free" && currency == "") && !isValidCurrency(currency) {
			rowErrs = append(rowErrs, fmt.Sprintf("invalid currency %q", currencyRaw))
		}

		var nextStr string
		var days int
		var countdown string
		var at time.Time
		var timed bool
		dateOptional := cycle == "free" || status == "paused" || status == "cancelled"
		if nextRaw == "" {
			if validCycle && validStatus && !dateOptional {
				rowErrs = append(rowErrs, "missing next date")
			}
		} else if nextUTC, nextInstant, nextTimed, ok := nextAt(nextRaw, now.Location()); !ok {
			rowErrs = append(rowErrs, fmt.Sprintf("invalid next date %q, use YYYY-MM-DD or YYYY-MM-DD HH:MM", nextRaw))
		} else {
			nextStr = nextRaw
			days = int((nextUTC.Unix() - todayUTC.Unix()) / 86400)
			countdown = formatCountdown(days)
			if nextTimed {
				at, timed = nextInstant, true
				countdown = timedCountdown(at.Sub(now))
			}
		}

		var urlStr string
		if colCount >= 7 && cells[6] != "" {
			if !ValidURL(cells[6]) {
				rowErrs = append(rowErrs, fmt.Sprintf("invalid url %.40q", cells[6]))
			} else {
				urlStr = cells[6]
			}
		}

		var autoRenew bool
		if colCount >= 8 {
			var ok bool
			autoRenew, ok = parseAutoRenew(cells[7])
			if !ok {
				rowErrs = append(rowErrs, fmt.Sprintf("invalid auto-renew %q", cells[7]))
			}
		}

		var anchor int
		if colCount >= 9 {
			var ok bool
			anchor, ok = parseAnchor(cells[8])
			if !ok {
				rowErrs = append(rowErrs, fmt.Sprintf("invalid anchor %q", cells[8]))
			}
		}

		if len(rowErrs) > 0 {
			report.Errors = append(report.Errors, fmt.Sprintf("row %d: %s", rowNum, strings.Join(rowErrs, "; ")))
			continue
		}

		report.Items = append(report.Items, Item{
			Row:       rowNum,
			Name:      name,
			Price:     priceStr,
			Currency:  currency,
			Cycle:     cycle,
			Next:      nextStr,
			Status:    status,
			Countdown: countdown,
			Days:      days,
			URL:       urlStr,
			AutoRenew: autoRenew,
			Anchor:    anchor,
			Timed:     timed,
			At:        at,
		})

		if status == "active" {
			if factor > 0 {
				sum := yearlyTotals[currency]
				if sum == nil {
					sum = new(big.Rat)
					yearlyTotals[currency] = sum
				}
				sum.Add(sum, new(big.Rat).Mul(priceRat, big.NewRat(factor, 1)))
			}
		}
	}

	slices.SortStableFunc(report.Items, func(a, b Item) int {
		switch {
		case a.Next == "" && b.Next == "":
			return 0
		case a.Next == "":
			return 1
		case b.Next == "":
			return -1
		default:
			return cmp.Compare(a.Next, b.Next)
		}
	})

	for _, cur := range slices.Sorted(maps.Keys(yearlyTotals)) {
		yearly := yearlyTotals[cur]
		monthly := new(big.Rat).Quo(yearly, rat12)
		report.Totals = append(report.Totals, Total{
			Currency: cur,
			Monthly:  monthly.FloatString(2),
			Yearly:   yearly.FloatString(2),
		})
	}

	return report
}

func rowCells(d *parser.Document, rowIdx int) []string {
	var out []string
	for cellIdx := range d.Children(rowIdx) {
		if d.Block(cellIdx).Kind == parser.TableCell {
			raw := strings.TrimSuffix(d.Lines(cellIdx), "\n")
			out = append(out, strings.TrimSpace(strings.ReplaceAll(raw, `\|`, "|")))
		}
	}
	return out
}

func rawLineAt(src string, start int) string {
	end := start
	for end < len(src) && src[end] != '\n' && src[end] != '\r' {
		end++
	}
	return src[start:end]
}

// countRowCells matches the GFM row splitting rules of mygo's Markdown parser
// so rows with too few or too many columns are detected instead of truncated.
func countRowCells(line string) int {
	n := 0
	i := 0
	if i < len(line) && line[i] == '|' {
		i++
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
	}
	for i < len(line) {
		j := i
		for j < len(line) && line[j] != '|' {
			if line[j] == '\\' && j+1 < len(line) && line[j+1] == '|' {
				j++
			}
			j++
		}
		pipe := j < len(line)
		if j > i || pipe {
			n++
		}
		if !pipe {
			break
		}
		i = j + 1
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
	}
	return n
}

func isValidStatus(s string) bool {
	switch s {
	case "active", "paused", "cancelled", "trial":
		return true
	}
	return false
}

func isValidCurrency(s string) bool {
	if len(s) != 3 {
		return false
	}
	for i := range 3 {
		if s[i] < 'A' || s[i] > 'Z' {
			return false
		}
	}
	return true
}

func parsePrice(raw string) (*big.Rat, string, bool) {
	if raw == "" || len(raw) > maxPriceLen {
		return nil, "", false
	}
	dot := -1
	for i := range len(raw) {
		c := raw[i]
		if c == '.' {
			if dot >= 0 {
				return nil, "", false
			}
			dot = i
		} else if c < '0' || c > '9' {
			return nil, "", false
		}
	}
	if dot == 0 || dot == len(raw)-1 {
		return nil, "", false
	}
	formatted := formatPrice(raw)
	r, ok := new(big.Rat).SetString(formatted)
	if !ok {
		return nil, "", false
	}
	return r, formatted, true
}

func formatPrice(raw string) string {
	intPart, fracPart, hasDot := strings.Cut(raw, ".")
	intPart = strings.TrimLeft(intPart, "0")
	if intPart == "" {
		intPart = "0"
	}
	if !hasDot {
		return intPart + ".00"
	}
	for len(fracPart) > 2 && fracPart[len(fracPart)-1] == '0' {
		fracPart = fracPart[:len(fracPart)-1]
	}
	for len(fracPart) < 2 {
		fracPart += "0"
	}
	return intPart + "." + fracPart
}

// parseISODate reads the calendar date of YYYY-MM-DD, optionally followed by
// HH:MM, as a UTC midnight.
func parseISODate(raw string) (time.Time, bool) {
	raw, _, _, _, ok := SplitClock(raw)
	if !ok || len(raw) != 10 {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, false
	}
	return t.UTC(), true
}

func formatCountdown(days int) string {
	switch {
	case days < -1:
		return fmt.Sprintf("%d days overdue", -days)
	case days == -1:
		return "1 day overdue"
	case days == 0:
		return "Today"
	case days == 1:
		return "Tomorrow"
	default:
		return fmt.Sprintf("In %d days", days)
	}
}

// ValidURL reports whether raw is a non-blank safe absolute http/https URL
// with a host and no credentials or control/whitespace characters.
func ValidURL(raw string) bool {
	if raw == "" {
		return false
	}
	for _, r := range raw {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return false
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return u.Hostname() != ""
}

func parseAutoRenew(raw string) (bool, bool) {
	switch strings.ToLower(raw) {
	case "", "no":
		return false, true
	case "yes":
		return true, true
	default:
		return false, false
	}
}

func parseAnchor(raw string) (int, bool) {
	if raw == "" {
		return 0, true
	}
	if len(raw) > 2 {
		return 0, false
	}
	for i := range len(raw) {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 31 {
		return 0, false
	}
	return n, true
}

func annualFactor(cycle string) int64 {
	switch cycle {
	case "weekly":
		return 52
	case "monthly":
		return 12
	case "quarterly":
		return 4
	case "yearly":
		return 1
	default:
		return 0
	}
}
