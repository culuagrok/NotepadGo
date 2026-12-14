package subscription

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Rewrite returns one replacement for a table from the editor (LF endings).
// A zero original adds a row, a nil replacement removes it. Row numbers refer
// to source order, independent of sorting, invalid rows or duplicate names.
func Rewrite(table string, original Item, replacement *Item) (string, error) {
	body := strings.TrimRight(table, "\n")
	suffix := table[len(body):]
	lines := strings.Split(body, "\n")
	if len(lines) < 2 {
		return "", errors.New("Missing subscription table")
	}
	cols := countRowCells(strings.TrimSpace(lines[0]))
	if cols < minColumns || cols > len(expectedHeaders) {
		return "", errors.New("Check the subscription headers")
	}
	now := time.Now()
	before := Parse(table, now)
	row := original.Row
	if row != 0 {
		if row < 1 || row > len(lines)-2 || !slices.ContainsFunc(before.Items, func(it Item) bool {
			return it.Row == row && it.Name == original.Name
		}) {
			return "", errors.New("Subscription no longer exists")
		}
	}
	if replacement == nil {
		if row == 0 {
			return "", errors.New("Select a subscription to delete")
		}
		return strings.Join(slices.Delete(lines, row+1, row+2), "\n") + suffix, nil
	}
	fields := itemFields(*replacement)
	if row != 0 && slices.Equal(itemFields(original), fields) {
		return table, nil
	}
	for _, v := range fields {
		if strings.ContainsAny(v, "\r\n") {
			return "", errors.New("Each field must fit on one line")
		}
	}
	// Extend only when a new option actually needs storage. Keep the existing
	// column alignment, hand-written cells and all unrelated spelling intact.
	need := cols
	for i := cols; i < len(fields); i++ {
		if fields[i] != "" {
			need = i + 1
		}
	}
	if need > cols {
		if len(before.Errors) > 0 {
			return "", errors.New("Fix the table errors before adding columns")
		}
		lines[0] = appendCells(lines[0], expectedHeaders[cols:need])
		lines[1] = appendCells(lines[1], []string{"---", "---", "---"}[:need-cols])
	}
	if row == 0 {
		lines = append(lines, "| "+strings.Join(fields[:need], " | ")+" |")
		row = len(lines) - 2
	} else {
		line := lines[row+1]
		// MyGo permits omitted optional cells. Pad only the edited row.
		if missing := need - countRowCells(strings.TrimSpace(line)); missing > 0 {
			line = appendCells(line, make([]string, missing))
		}
		lines[row+1] = changeCells(line, itemFields(original), fields[:need])
	}
	out := strings.Join(lines, "\n") + suffix
	// Validate with the same parser as the preview. Never overwrite the note
	// if the edit would introduce an invalid row or break table boundaries.
	after := Parse(out, now)
	for _, it := range after.Items {
		if it.Row == row && len(after.Errors) <= len(before.Errors) {
			return out, nil
		}
	}
	for _, msg := range after.Errors {
		if strings.HasPrefix(msg, fmt.Sprintf("row %d:", row)) {
			return "", errors.New(msg)
		}
	}
	return "", errors.New("Check the table headers and field values")
}

func itemFields(it Item) []string {
	fields := []string{it.Name, it.Price, it.Currency, it.Cycle, it.Next, it.Status, it.URL, "", ""}
	if it.AutoRenew {
		fields[7] = "yes"
	}
	if it.Anchor != 0 {
		fields[8] = strconv.Itoa(it.Anchor)
	}
	for i, v := range fields {
		fields[i] = strings.ReplaceAll(strings.TrimSpace(v), "|", "\\|")
	}
	return fields
}

// changeCells preserves delimiters, padding and untouched values, including
// noncanonical prices like 0019.9. A backslash-escaped pipe belongs to a cell.
func changeCells(line string, old, fields []string) string {
	var out strings.Builder
	start := len(line) - len(strings.TrimLeft(line, " \t"))
	if start < len(line) && line[start] == '|' {
		start++
	}
	out.WriteString(line[:start])
	for i, v := range fields {
		end := start
		for end < len(line) && line[end] != '|' {
			if line[end] == '\\' && end+1 < len(line) && line[end+1] == '|' {
				end++
			}
			end++
		}
		cell := line[start:end]
		if v != old[i] {
			content := strings.TrimSpace(cell)
			if content == "" {
				cell = " " + v + " "
			} else {
				cell = strings.Replace(cell, content, v, 1)
			}
		}
		out.WriteString(cell)
		if end == len(line) {
			return out.String()
		}
		out.WriteByte('|')
		start = end + 1
	}
	out.WriteString(line[start:])
	return out.String()
}

func appendCells(line string, extra []string) string {
	line = strings.TrimRight(line, " \t")
	if !strings.HasSuffix(line, "|") || strings.HasSuffix(line, "\\|") {
		line += " |"
	}
	return line + " " + strings.Join(extra, " | ") + " |"
}
