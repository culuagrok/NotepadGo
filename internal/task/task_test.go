package task

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var plus7 = time.FixedZone("UTC+7", 7*3600)

func at(y int, m time.Month, d, h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, plus7) }

const sample = `| Task | Due | Repeat | Done |
| --- | --- | --- | --- |
| Pay rent | 2026-12-20 | monthly | |
| Call mom | 2026-12-15 19:30 | weekly | |
| Buy milk | | | |
| Submit report | 2026/12/14 | | |
| Old thing | 2026-12-01 | | 2026-12-02 |
`

func TestParse(t *testing.T) {
	now := at(2026, 12, 15, 9, 0)
	rep := Parse(sample, now)
	if len(rep.Errors) != 0 {
		t.Fatal(rep.Errors)
	}
	var names []string
	for _, it := range rep.Items {
		names = append(names, it.Name)
	}
	if want := []string{"Submit report", "Call mom", "Pay rent", "Buy milk", "Old thing"}; !slices.Equal(names, want) {
		t.Fatalf("order %q, want %q", names, want)
	}
	if len(rep.Open()) != 4 || len(rep.Finished()) != 1 || !rep.Finished()[0].Completed() {
		t.Fatal("open and finished split")
	}
	cases := []struct {
		name, left, when string
		level            Level
	}{
		{"Submit report", "Overdue 1 day", "Yesterday", Overdue},
		{"Call mom", "in 10h 30m", "Today 19:30", Today},
		{"Pay rent", "in 5 days", "Sun, Dec 20", Later},
		{"Buy milk", "", "", NoDate},
	}
	for i, c := range cases {
		it := rep.Items[i]
		left, level := Left(it, now)
		if it.Name != c.name || left != c.left || level != c.level || When(it, now) != c.when {
			t.Errorf("%s: %q %v %q", it.Name, left, level, When(it, now))
		}
	}
	if got := rep.Items[2].Rule.Label(); got != "Monthly" {
		t.Fatal(got)
	}
	call := rep.Items[1]
	if l, lv := Left(call, at(2026, 12, 15, 19, 30)); l != "Due now" || lv != Today {
		t.Fatal(l)
	}
	if l, _ := Left(call, at(2026, 12, 16, 20, 45)); l != "Overdue 1d 1h" {
		t.Fatal(l)
	}
	if l, _ := Left(call, at(2026, 12, 17, 8, 0)); l != "Overdue 1d 12h" {
		t.Fatal(l)
	}
	if l, _ := Left(call, at(2026, 12, 14, 20, 0)); l != "in 23h 30m" {
		t.Fatal(l)
	}
	if l, _ := Left(call, at(2026, 12, 14, 9, 0)); l != "in 1d 10h" {
		t.Fatal(l)
	}
	if l, _ := Left(call, at(2026, 12, 13, 20, 0)); l != "in 1d 23h" {
		t.Fatal(l)
	}
	trip := Item{At: at(2026, 12, 18, 11, 0), Timed: true}
	if l, lv := Left(trip, at(2026, 12, 15, 15, 0)); l != "in 2d 20h" || lv != Later {
		t.Fatal(l)
	}
	if !RemindAt(rep.Items[2]).Equal(at(2026, 12, 20, 9, 0)) || !RemindAt(call).Equal(at(2026, 12, 15, 19, 30)) {
		t.Fatal("remind at")
	}
	if w := When(rep.Items[2], at(2025, 12, 15, 9, 0)); w != "Sun, Dec 20, 2026" {
		t.Fatal(w)
	}
}

func TestParseErrors(t *testing.T) {
	now := at(2026, 12, 15, 9, 0)
	rep := Parse(`| Name | Deadline | Repeat | Time left |
| --- | --- | --- | --- |
| A | 2026-13-01 | | |
| B | | weekly | |
| | 2026-12-01 | | |
| C | 2026-12-01 25:00 | | |
| D | 2026-12-01 | every fortnight | |
| E | 2026-12-01 9:30 | every 3 days | 2 days |
`, now)
	if len(rep.Items) != 1 || rep.Items[0].Name != "E" || rep.Items[0].Rule != (Rule{"day", 3}) || !rep.Items[0].Timed {
		t.Fatalf("items %+v", rep.Items)
	}
	if len(rep.Errors) != 5 || !strings.Contains(rep.Errors[1], "needs a due date") {
		t.Fatalf("errors %q", rep.Errors)
	}
	if rep.Items[0].Completed() {
		t.Fatal("time left column is not Done")
	}
	if r := Parse("| Task | When |\n| --- | --- |\n", now); len(r.Errors) != 1 {
		t.Fatal(r.Errors)
	}
}

func TestRules(t *testing.T) {
	for raw, want := range map[string]Rule{
		"": {}, "none": {}, "Daily": {"day", 1}, "every weekday": {"weekday", 1}, "biweekly": {"week", 2},
		"every 2 weeks": {"week", 2}, "Every 3 Months": {"month", 3}, "yearly": {"year", 1}, "every 10d": {"day", 10},
	} {
		if got, ok := ParseRule(raw); !ok || got != want {
			t.Errorf("%q = %+v %v", raw, got, ok)
		}
	}
	for _, raw := range []string{"sometimes", "every 0 days", "every -1 weeks", "every 2", "every 1000 days"} {
		if _, ok := ParseRule(raw); ok {
			t.Errorf("%q accepted", raw)
		}
	}
	if (Rule{"week", 2}).Label() != "Every 2 weeks" || (Rule{"weekday", 1}).Label() != "Weekdays" {
		t.Fatal("labels")
	}
}

func TestComplete(t *testing.T) {
	now := at(2026, 12, 15, 9, 0)
	item := func(due, repeat string) Item {
		r := Parse("| Task | Due | Repeat |\n| --- | --- | --- |\n| X | "+due+" | "+repeat+" |\n", now)
		if len(r.Items) != 1 {
			t.Fatal(r.Errors)
		}
		return r.Items[0]
	}
	cases := []struct{ due, repeat, want string }{
		{"2026-12-15", "daily", "2026-12-16"},
		{"2026-12-10", "daily", "2026-12-16"},
		{"2026-12-15 08:00", "daily", "2026-12-16 08:00"},
		{"2026-12-15 10:00", "daily", "2026-12-16 10:00"},
		{"2026-12-11", "weekdays", "2026-12-16"},
		{"2026/12/18", "weekdays", "2026/12/21"},
		{"2026-01-31", "monthly", "2026-12-31"},
		{"2026-11-30", "monthly", "2026-12-30"},
		{"2027-01-31", "monthly", "2027-02-28"},
		{"2024-02-29", "yearly", "2027-02-28"},
		{"2026-12-20", "every 2 weeks", "2027-01-03"},
	}
	for _, c := range cases {
		got := Complete(item(c.due, c.repeat), now)
		if got.Due != c.want || got.Completed() {
			t.Errorf("%s %s: %q", c.due, c.repeat, got.Due)
		}
	}
	once := Complete(item("2026-12-15", ""), now)
	if once.Done != "2026-12-15" || once.Due != "2026-12-15" || Reopen(once).Completed() {
		t.Fatal("one-off", once)
	}
}

func TestRewrite(t *testing.T) {
	now := time.Now()
	table := "| Task | Due | Repeat | Time left |\n| :-- | --- | --- | --- |\n| Pay rent | 2026-12-20 | monthly | 5 days |\n| Buy  milk |\n"
	rep := Parse(table, now)
	if len(rep.Items) != 2 {
		t.Fatal(rep.Errors)
	}
	var milk Item
	for _, it := range rep.Items {
		if it.Row == 2 {
			milk = it
		}
	}
	done := milk
	done.Done = "2026-12-15"
	out, err := Rewrite(table, milk, &done)
	if err != nil {
		t.Fatal(err)
	}
	want := "| Task | Due | Repeat | Time left | Done |\n| :-- | --- | --- | --- | --- |\n| Pay rent | 2026-12-20 | monthly | 5 days |  |\n| Buy  milk |  |  |  | 2026-12-15 |\n"
	if out != want {
		t.Fatalf("got\n%s\nwant\n%s", out, want)
	}
	rep = Parse(out, now)
	milk = rep.Finished()[0]
	open := Reopen(milk)
	if out2, err := Rewrite(out, milk, &open); err != nil || !strings.HasSuffix(out2, "| Buy  milk |  |  |  |  |\n") {
		t.Fatalf("%q %v", out2, err)
	}
	rent := rep.Open()[0]
	next := rent
	next.Due, next.Name = "2027-01-20", "Pay | rent"
	if out3, err := Rewrite(out, rent, &next); err != nil || !strings.Contains(out3, "| Pay \\| rent | 2027-01-20 | monthly | 5 days |  |") {
		t.Fatalf("%q %v", out3, err)
	}
	add := Item{Name: "New", Due: "2026-12-31 18:00", Repeat: "yearly"}
	if out4, err := Rewrite(out, Item{}, &add); err != nil || !strings.HasSuffix(out4, "| New | 2026-12-31 18:00 | yearly |  |  |\n") {
		t.Fatalf("%q %v", out4, err)
	}
	bad := Item{Name: "Bad", Due: "tomorrow"}
	if _, err := Rewrite(out, Item{}, &bad); err == nil || !strings.Contains(err.Error(), "invalid due") {
		t.Fatal(err)
	}
	if out5, err := Rewrite(out, rent, nil); err != nil || strings.Contains(out5, "Pay rent") {
		t.Fatal(out5, err)
	}
	stale := rent
	stale.Name = "Gone"
	if _, err := Rewrite(out, stale, &next); err == nil {
		t.Fatal("stale row accepted")
	}
}

func TestMarker(t *testing.T) {
	for text, want := range map[string]bool{"<!-- tasks -->": true, " <!--tasks--> ": true, "<!-- tasks x -->": false, "<!-- task -->": false} {
		if ParseMarker(text) != want {
			t.Errorf("%q", text)
		}
	}
}
