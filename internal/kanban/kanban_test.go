package kanban

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local)

const table = "| Card | Status | Due | Notes |\n" +
	"| --- | --- | --- | --- |\n" +
	"| Write spec | Doing | 2026-12-20 | draft |\n" +
	"| Fix login | to do | | |\n" +
	"| Ship 1.0 | Done | 2026-12-14 | |\n" +
	"| Plan sprint | | 2026-12-15 10:00 | |\n" +
	"| Review PR | Review | | |\n"

func names(items []Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Name)
	}
	return out
}

func TestParseMarker(t *testing.T) {
	for _, tc := range []struct {
		in    string
		lanes []string
		ok    bool
	}{
		{"<!-- kanban -->", nil, true},
		{"<!--kanban-->", nil, true},
		{"<!-- kanban: Backlog, In progress ,  Done -->", []string{"Backlog", "In progress", "Done"}, true},
		{"<!-- kanban: A, a, , B -->", []string{"A", "B"}, true},
		{"<!-- kanbans -->", nil, false},
		{"<!-- kanban A, B -->", nil, false},
		{"<!-- tasks -->", nil, false},
		{"kanban", nil, false},
	} {
		lanes, ok := ParseMarker(tc.in)
		if ok != tc.ok || !slices.Equal(lanes, tc.lanes) {
			t.Errorf("%q: got %q %v", tc.in, lanes, ok)
		}
	}
}

func TestParse(t *testing.T) {
	rep := Parse(table, nil, now)
	if len(rep.Errors) != 0 {
		t.Fatal(rep.Errors)
	}
	var lanes []string
	for _, l := range rep.Lanes {
		lanes = append(lanes, l.Name)
	}
	if want := []string{"To do", "Doing", "Done", "Review"}; !slices.Equal(lanes, want) {
		t.Fatalf("lanes %q", lanes)
	}
	if got := names(rep.Lanes[0].Items); !slices.Equal(got, []string{"Fix login", "Plan sprint"}) {
		t.Errorf("to do: %q", got)
	}
	if got := names(rep.Lanes[1].Items); !slices.Equal(got, []string{"Write spec"}) {
		t.Errorf("doing: %q", got)
	}
	if it := rep.Lanes[0].Items[1]; !it.Timed || it.At.Hour() != 10 {
		t.Errorf("timed due: %+v", it)
	}
	if !rep.Done(2) || rep.Done(3) {
		t.Error("the last lane named is the done lane, not one of another status after it")
	}

	rep = Parse(table, []string{"Backlog", "Doing", "Done"}, now)
	lanes = lanes[:0]
	for _, l := range rep.Lanes {
		lanes = append(lanes, l.Name)
	}
	if want := []string{"Backlog", "Doing", "Done", "to do", "Review"}; !slices.Equal(lanes, want) {
		t.Fatalf("declared lanes %q", lanes)
	}
	if got := names(rep.Lanes[0].Items); !slices.Equal(got, []string{"Plan sprint"}) {
		t.Errorf("blank status goes to the first lane: %q", got)
	}
}

func TestParseErrors(t *testing.T) {
	rep := Parse("| Card | Status |\n| --- | --- |\n| | Doing |\n| A | Doing |\n", nil, now)
	if len(rep.Items) != 1 || len(rep.Errors) != 1 || !strings.Contains(rep.Errors[0], "row 1: missing card") {
		t.Fatalf("%+v", rep)
	}
	rep = Parse("| Card | Status | Due |\n| --- | --- | --- |\n| A | | tomorrow |\n", nil, now)
	if len(rep.Errors) != 1 || !strings.Contains(rep.Errors[0], "invalid due") {
		t.Fatalf("%+v", rep.Errors)
	}
	rep = Parse("| Name | Price |\n| --- | --- |\n", nil, now)
	if len(rep.Errors) != 1 || !strings.Contains(rep.Errors[0], "invalid header column 2") {
		t.Fatalf("%+v", rep.Errors)
	}
}

func item(t *testing.T, tbl, name string) Item {
	t.Helper()
	for _, it := range Parse(tbl, nil, now).Items {
		if it.Name == name {
			return it
		}
	}
	t.Fatalf("no card %q", name)
	return Item{}
}

func TestMove(t *testing.T) {
	// To another lane, at its end: the row moves to the end of the table.
	out, err := Move(table, item(t, table, "Fix login"), "Doing", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out, "| Review PR | Review | | |\n| Fix login | Doing | | |\n") {
		t.Fatalf("to end:\n%s", out)
	}
	// Before another card, keeping its other cells.
	out, err = Move(table, item(t, table, "Review PR"), "Doing", 1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "| --- | --- | --- | --- |\n| Review PR | Doing | | |\n| Write spec | Doing | 2026-12-20 | draft |\n") {
		t.Fatalf("before:\n%s", out)
	}
	// Down within its lane, before a later row.
	out, err = Move(table, item(t, table, "Write spec"), "Doing", 4)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "| Ship 1.0 | Done | 2026-12-14 | |\n| Write spec | Doing | 2026-12-20 | draft |\n| Plan sprint |") {
		t.Fatalf("down:\n%s", out)
	}
	// Nothing to do.
	if out, err = Move(table, item(t, table, "Review PR"), "Review", 0); err != nil || out != table {
		t.Fatalf("no-op: %v\n%s", err, out)
	}
	stale := item(t, table, "Fix login")
	stale.Name = "Gone"
	if _, err := Move(table, stale, "Done", 0); err == nil {
		t.Fatal("moved a card that is gone")
	}
}

func TestRewriteTrailingBackslash(t *testing.T) {
	tight := "|Card|Status|Due|\n|---|---|---|\n|A|Doing||\n"
	it := item(t, tight, "A")
	next := it
	next.Name = "Clean C:\\"
	out, err := Rewrite(tight, it, &next)
	if err != nil {
		t.Fatal(err)
	}
	if got := item(t, out, next.Name); got.Status != "Doing" {
		t.Fatalf("status lost: %q\n%s", got.Status, out)
	}
}

func TestRewrite(t *testing.T) {
	// Add, with a due date in a table without a Due column.
	small := "| Card | Status |\n| --- | --- |\n| A | To do |\n"
	out, err := Rewrite(small, Item{}, &Item{Name: "B | C", Status: "Doing", Due: "2026-12-24"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "| Card | Status | Due |\n| --- | --- | --- |\n| A | To do |  |\n| B \\| C | Doing | 2026-12-24 |\n"; out != want {
		t.Fatalf("add:\n%q\nwant\n%q", out, want)
	}
	// Edit keeps the other cells.
	it := item(t, table, "Write spec")
	next := it
	next.Name, next.Due = "Write the spec", ""
	out, err = Rewrite(table, it, &next)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "| Write the spec | Doing |  | draft |\n") {
		t.Fatalf("edit:\n%s", out)
	}
	next.Due = "soon"
	if _, err := Rewrite(table, it, &next); err == nil || !strings.Contains(err.Error(), "invalid due") {
		t.Fatalf("bad due: %v", err)
	}
	out, err = Rewrite(table, item(t, table, "Ship 1.0"), nil)
	if err != nil || strings.Contains(out, "Ship 1.0") || !strings.Contains(out, "| Plan sprint |") {
		t.Fatalf("delete: %v\n%s", err, out)
	}
}
