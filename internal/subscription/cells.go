package subscription

import "github.com/egoist/mygo/ui/markdown/parser"

// These helpers let other Markdown trackers read and edit table rows the
// same way subscription tables are read and edited.

// RowCells returns the trimmed, unescaped cells of a parsed table row.
func RowCells(d *parser.Document, rowIdx int) []string { return rowCells(d, rowIdx) }

// RawLineAt returns the source line that starts at start.
func RawLineAt(src string, start int) string { return rawLineAt(src, start) }

// CountRowCells counts a table row's cells as the Markdown parser splits them.
func CountRowCells(line string) int { return countRowCells(line) }

// ChangeCells rewrites the leading cells of line whose values changed from
// old to fields, keeping padding, delimiters and the cells after them.
func ChangeCells(line string, old, fields []string) string { return changeCells(line, old, fields) }

// AppendCells adds cells to the end of a table row.
func AppendCells(line string, extra []string) string { return appendCells(line, extra) }
