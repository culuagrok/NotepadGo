package subscription

import (
	"strings"
	"testing"
	"time"
)

const testTableHead = "| Name | Price | Currency | Cycle | Next | Status |\n| :--- | ---: | --- | --- | --- | --- |"

func TestRewriteSortedDuplicateAndInvalidRows(t *testing.T) {
	src := testTableHead + "\n| A \\| B | 1 | USD | monthly | 2028-04-30 | active |\n| Bad | xx | USD | monthly | | active |\n| A \\| B | 0002.0 | usd | monthly |  2028-02-29  | active |\n"
	r := Parse(src, time.Now())
	if len(r.Items) != 2 || r.Items[0].Row != 3 {
		t.Fatal(r)
	}
	it := r.Items[0]
	next, err := Paid(it)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Rewrite(src, it, &next)
	if err != nil || out != strings.Replace(src, "2028-02-29", "2028-03-29", 1) {
		t.Fatalf("%v: %q", err, out)
	}
	out, err = Rewrite(src, it, nil)
	if err != nil || out != src[:strings.LastIndex(src, "| A")] {
		t.Fatalf("delete: %v: %q", err, out)
	}
}

func TestRewriteExtendAndClamp(t *testing.T) {
	src := testTableHead + "\n| A | 10 | USD | monthly | 2027-01-31 | active |\n| Z | 0 | VND | free | | active |"
	for _, date := range []string{"2027-02-28", "2027-03-31"} {
		it := Parse(src, time.Now()).Items[0]
		next, err := Paid(it)
		if err != nil {
			t.Fatal(err)
		}
		src, err = Rewrite(src, it, &next)
		if err != nil {
			t.Fatal(err)
		}
		report := Parse(src, time.Now())
		if len(report.Errors) != 0 || len(report.Items) != 2 || report.Items[0].Next != date || report.Items[1].Name != "Z" {
			t.Fatalf("%+v\n%s", report, src)
		}
	}
	if !strings.Contains(src, "| :--- | ---: |") || strings.Count(src, "Anchor") != 1 || strings.HasSuffix(src, "\n") {
		t.Fatal(src)
	}
}

func TestRewriteAddEditDelete(t *testing.T) {
	src := testTableHead + "\n"
	add := Item{Name: "Dữ liệu | 家", Price: "5", Currency: "USD", Cycle: "monthly", Next: "2027-01-01", Status: "trial"}
	out, err := Rewrite(src, Item{}, &add)
	if err != nil || strings.Contains(out, "URL") || !strings.Contains(out, "Dữ liệu \\| 家") {
		t.Fatalf("%v: %q", err, out)
	}
	orig := Parse(out, time.Now()).Items[0]
	if orig.Name != add.Name {
		t.Fatal(orig)
	}
	edit := orig
	edit.Name = "Hosting"
	edit.URL = "https://example.org/sub?ref=a&b=c"
	edit.AutoRenew = true
	out, err = Rewrite(out, orig, &edit)
	if err != nil {
		t.Fatal(err)
	}
	got := Parse(out, time.Now()).Items[0]
	if got.URL != edit.URL || !got.AutoRenew || got.Name != edit.Name {
		t.Fatalf("%+v\n%s", got, out)
	}
	out, err = Rewrite(out, got, nil)
	if err != nil || len(Parse(out, time.Now()).Items) != 0 || !strings.HasSuffix(out, "\n") {
		t.Fatalf("%v: %q", err, out)
	}
	for _, bad := range []Item{{}, {Name: "X\nY", Cycle: "free", Status: "active"}, {Name: "Invalid", Cycle: "free", Status: "active", URL: "file:///a"}} {
		if _, err := Rewrite(src, Item{}, &bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}
