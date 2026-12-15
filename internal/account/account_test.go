package account

import (
	"strings"
	"testing"
	"time"
)

// The user's table, with the computed columns left out.
const sample = "| Web / App | Account | Last access | Expired in: |\n" +
	"| --- | --- | --- | --- |\n" +
	"| https://filen.io | a@mozmail.com | 2026/12/14 | 90 |\n" +
	"| https://www.4shared.com/ | a@mozmail.com | 2026/09/05 | 179 |\n" +
	"| degoo.com | b@gmail.com | 2026-12-14 | 90 days |\n"

var now = time.Date(2026, 12, 15, 7, 30, 0, 0, time.Local)

func TestParse(t *testing.T) {
	rep := Parse(sample, now)
	if len(rep.Errors) != 0 || len(rep.Items) != 3 {
		t.Fatalf("report: %+v", rep)
	}
	got := []string{}
	for _, it := range rep.Items {
		got = append(got, Name(it.Site)+" "+it.Expires+" "+Status(it.Left))
	}
	want := "4shared.com 2027/03/03 78 days left|filen.io 2027/03/14 89 days left|degoo.com 2027-03-14 89 days left"
	if strings.Join(got, "|") != want {
		t.Fatalf("got  %s\nwant %s", strings.Join(got, "|"), want)
	}
}

func TestParseErrorsAndExtraColumns(t *testing.T) {
	table := "| Site | Account | Last access | Expires after | Note |\n| --- | --- | --- | --- | --- |\n" +
		"| x.com | me | 2026-13-01 | 90 | |\n" +
		"| | me | 2026-12-01 | 0 | |\n" +
		"| y.com | me | 2026-12-01 | 30 | kept |\n" +
		"| z.com | me | 2026-12-01 |\n"
	rep := Parse(table, now)
	if len(rep.Items) != 1 || rep.Items[0].Left != 16 || len(rep.Errors) != 3 {
		t.Fatalf("report: %+v", rep)
	}
	if rep := Parse("| Name | Price |\n| --- | --- |\n", now); len(rep.Errors) != 1 {
		t.Fatalf("wrong header accepted: %+v", rep)
	}
}

func TestTimed(t *testing.T) {
	table := "| Site | Account | Last access | Expires after |\n| --- | --- | --- | --- |\n" +
		"| a.com | me | 2026-09-19 11:00 | 90 |\n" +
		"| b.com | me | 2026/09/19 | 90 |\n" +
		"| c.com | me | 2026-09-14 06:30 | 90 |\n" +
		"| d.com | me | 2026-09-19 25:00 | 90 |\n"
	now := time.Date(2026, 12, 15, 15, 0, 0, 0, time.Local)
	rep := Parse(table, now)
	if len(rep.Errors) != 1 || len(rep.Items) != 3 {
		t.Fatalf("report: %+v", rep)
	}
	var got []string
	for _, it := range rep.Items {
		got = append(got, it.Site+" "+it.Expires+" "+it.Countdown)
	}
	want := "c.com 2026-12-13 06:30 Expired 2d 8h ago|b.com 2026/12/18 3 days left|a.com 2026-12-18 11:00 2d 20h left"
	if strings.Join(got, "|") != want {
		t.Fatalf("got  %s\nwant %s", strings.Join(got, "|"), want)
	}
	a := rep.Items[2]
	if a.Left != 3 || !a.Timed || RemindDays(a, time.Date(2026, 12, 18, 10, 0, 0, 0, time.Local)) != 1 ||
		RemindDays(a, time.Date(2026, 12, 18, 11, 0, 0, 0, time.Local)) != 0 {
		t.Fatalf("timed: %+v", a)
	}
	next := Accessed(a, now)
	if next.LastAccess != "2026-12-15 15:00" || next.Expires != "2027-03-15 15:00" || next.Countdown != "90d 0h left" {
		t.Fatalf("accessed: %+v", next)
	}
	if b := Accessed(rep.Items[1], now); b.LastAccess != "2026/12/15" || b.Countdown != "90 days left" {
		t.Fatalf("accessed date: %+v", b)
	}
}

func TestStatus(t *testing.T) {
	for left, want := range map[int]string{-5: "Expired 5 days ago", -1: "Expired yesterday", 0: "Expires today", 1: "1 day left", 9: "9 days left"} {
		if got := Status(left); got != want {
			t.Errorf("%d: %q", left, got)
		}
	}
}

func TestMarker(t *testing.T) {
	for text, want := range map[string]int{"<!-- accounts -->": 7, "<!--accounts warn=14-->": 14, "  <!-- accounts warn=0 -->  ": 0} {
		if warn, ok := ParseMarker(text); !ok || warn != want {
			t.Errorf("%q: %d %v", text, warn, ok)
		}
	}
	for _, text := range []string{"<!-- subscriptions -->", "<!-- accounts warn=x -->", "<!-- accounts warn=-1 -->", "<!-- accounts more -->", "accounts"} {
		if _, ok := ParseMarker(text); ok {
			t.Errorf("accepted %q", text)
		}
	}
}

func TestSiteURL(t *testing.T) {
	for site, want := range map[string]string{
		"https://filen.io": "https://filen.io", "degoo.com": "https://degoo.com",
		"Degoo": "", "my drive": "", "user@degoo.com": "", "ftp://x.com": "",
	} {
		if got := SiteURL(site); got != want {
			t.Errorf("%q: %q", site, got)
		}
	}
	if Name("https://www.4shared.com/") != "4shared.com" || Name("Degoo") != "Degoo" {
		t.Error("names")
	}
}

func TestRewrite(t *testing.T) {
	rep := Parse(sample, now)
	shared := rep.Items[0]
	out, err := Rewrite(sample, shared, new(Accessed(shared, now)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "| https://www.4shared.com/ | a@mozmail.com | 2026/12/15 | 179 |") {
		t.Fatalf("accessed: %s", out)
	}
	// Unchanged cells keep their spelling, such as "90 days".
	degoo := rep.Items[2]
	edited := degoo
	edited.Account = "c@gmail.com"
	out, err = Rewrite(sample, degoo, &edited)
	if err != nil || !strings.Contains(out, "| degoo.com | c@gmail.com | 2026-12-14 | 90 days |") {
		t.Fatalf("edit: %v %s", err, out)
	}
	out, err = Rewrite(sample, Item{}, &Item{Site: "mega.nz", Account: "a|b", LastAccess: "2026-12-15", Days: 30})
	if err != nil || !strings.HasSuffix(out, "| mega.nz | a\\|b | 2026-12-15 | 30 |\n") {
		t.Fatalf("add: %v %q", err, out)
	}
	out, err = Rewrite(sample, rep.Items[1], nil)
	if err != nil || strings.Contains(out, "filen.io") || !strings.Contains(out, "4shared") {
		t.Fatalf("delete: %v %s", err, out)
	}
	if _, err := Rewrite(sample, Item{}, &Item{Site: "x.com", LastAccess: "soon", Days: 30}); err == nil {
		t.Fatal("wrote an invalid row")
	}
	stale := shared
	stale.Row = 1 // filen.io's row
	if _, err := Rewrite(sample, stale, nil); err == nil {
		t.Fatal("deleted the wrong row")
	}
}
