package subscription

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseValidTableCyclesStatusesSortingAndTotals(t *testing.T) {
	now := time.Date(2026, 12, 14, 15, 30, 0, 0, time.UTC)
	table := strings.Join([]string{
		"| Name | Price | Currency | Cycle | Next | Status |",
		"| :--- | ---: | :---: | --- | --- | --- |",
		"| Cloud Drive | 120 | usd | yearly | 2027-01-10 | active |",
		"| Free Notes | 0 | USD | free | | active |",
		"| Old Music | 9.99 | USD | monthly | | cancelled |",
		"| Gym | 45.00 | eur | quarterly | 2026-12-14 | active |",
		"| News | 2.5 | USD | weekly | 2026-12-15 | active |",
		"| Video Trial | 15.99 | USD | monthly | 2026-12-10 | trial |",
		"| Paused App | 5.00 | EUR | monthly | | paused |",
		"| Free Bare | | | free | | active |",
	}, "\n")

	got := Parse(table, now)
	if len(got.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", got.Errors)
	}

	wantItems := []Item{
		{Row: 6, Name: "Video Trial", Price: "15.99", Currency: "USD", Cycle: "monthly", Next: "2026-12-10", Status: "trial", Countdown: "4 days overdue", Days: -4},
		{Row: 4, Name: "Gym", Price: "45.00", Currency: "EUR", Cycle: "quarterly", Next: "2026-12-14", Status: "active", Countdown: "Today", Days: 0},
		{Row: 5, Name: "News", Price: "2.50", Currency: "USD", Cycle: "weekly", Next: "2026-12-15", Status: "active", Countdown: "Tomorrow", Days: 1},
		{Row: 1, Name: "Cloud Drive", Price: "120.00", Currency: "USD", Cycle: "yearly", Next: "2027-01-10", Status: "active", Countdown: "In 27 days", Days: 27},
		{Row: 2, Name: "Free Notes", Price: "0.00", Currency: "USD", Cycle: "free", Next: "", Status: "active", Countdown: "", Days: 0},
		{Row: 3, Name: "Old Music", Price: "9.99", Currency: "USD", Cycle: "monthly", Next: "", Status: "cancelled", Countdown: "", Days: 0},
		{Row: 7, Name: "Paused App", Price: "5.00", Currency: "EUR", Cycle: "monthly", Next: "", Status: "paused", Countdown: "", Days: 0},
		{Row: 8, Name: "Free Bare", Price: "0.00", Currency: "", Cycle: "free", Next: "", Status: "active", Countdown: "", Days: 0},
	}
	if !slices.Equal(got.Items, wantItems) {
		t.Fatalf("items mismatch:\n got: %+v\nwant: %+v", got.Items, wantItems)
	}

	// EUR: active quarterly 45 => monthly 15.00, yearly 180.00 (paused excluded).
	// USD: active yearly 120 (monthly 10) + active weekly 2.50 (yearly 130, monthly 130/12 = 10.8333...)
	//      => monthly 20.8333... -> 20.83, yearly 250.00 (trial, cancelled, free excluded).
	wantTotals := []Total{
		{Currency: "EUR", Monthly: "15.00", Yearly: "180.00"},
		{Currency: "USD", Monthly: "20.83", Yearly: "250.00"},
	}
	if !slices.Equal(got.Totals, wantTotals) {
		t.Fatalf("totals mismatch:\n got: %+v\nwant: %+v", got.Totals, wantTotals)
	}
}

func TestExactTotalsRoundAfterSumming(t *testing.T) {
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	// Three weekly $1 subs: each monthly is 52/12 = 4.333...; summed exact = 13.00 (not 12.99).
	// Three quarterly €10 subs: each monthly is 10/3 = 3.333...; summed exact = 10.00 (not 9.99).
	// Two yearly £10 subs: each monthly is 10/12 = 0.833...; summed exact = 20/12 = 1.666... -> 1.67 (not 1.66).
	// Half-up check: CAD yearly 0.06 => monthly 0.005 -> 0.01.
	// Float precision check: AUD monthly 0.10 + 0.20 => 0.30, yearly 3.60.
	table := strings.Join([]string{
		"| Name | Price | Currency | Cycle | Next | Status |",
		"| --- | --- | --- | --- | --- | --- |",
		"| W1 | 1.00 | USD | weekly | 2026-06-08 | active |",
		"| W2 | 1.00 | USD | weekly | 2026-06-08 | active |",
		"| W3 | 1.00 | USD | weekly | 2026-06-08 | active |",
		"| Q1 | 10.00 | EUR | quarterly | 2026-09-01 | active |",
		"| Q2 | 10.00 | EUR | quarterly | 2026-09-01 | active |",
		"| Q3 | 10.00 | EUR | quarterly | 2026-09-01 | active |",
		"| Y1 | 10.00 | GBP | yearly | 2027-06-01 | active |",
		"| Y2 | 10.00 | GBP | yearly | 2027-06-01 | active |",
		"| H1 | 0.06 | CAD | yearly | 2027-06-01 | active |",
		"| F1 | 0.10 | AUD | monthly | 2026-07-01 | active |",
		"| F2 | 0.20 | AUD | monthly | 2026-07-01 | active |",
	}, "\n")

	got := Parse(table, now)
	if len(got.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", got.Errors)
	}

	wantTotals := []Total{
		{Currency: "AUD", Monthly: "0.30", Yearly: "3.60"},
		{Currency: "CAD", Monthly: "0.01", Yearly: "0.06"},
		{Currency: "EUR", Monthly: "10.00", Yearly: "120.00"},
		{Currency: "GBP", Monthly: "1.67", Yearly: "20.00"},
		{Currency: "USD", Monthly: "13.00", Yearly: "156.00"},
	}
	if !slices.Equal(got.Totals, wantTotals) {
		t.Fatalf("totals mismatch:\n got: %+v\nwant: %+v", got.Totals, wantTotals)
	}
}

func TestLocalCalendarDayCountdownAndTimezone(t *testing.T) {
	table := strings.Join([]string{
		"| Name | Price | Currency | Cycle | Next | Status |",
		"| --- | --- | --- | --- | --- | --- |",
		"| Yesterday | 10 | USD | monthly | 2026-12-14 | active |",
		"| Today | 10 | USD | monthly | 2026-12-15 | active |",
		"| Tomorrow | 10 | USD | monthly | 2026-12-16 | active |",
	}, "\n")

	// 2026-12-15 01:00 +07:00 is still 2026-12-14 18:00 in UTC.
	// Countdown must use the local calendar date 2026-12-15.
	plus7 := time.FixedZone("UTC+7", 7*3600)
	nowPlus7 := time.Date(2026, 12, 15, 1, 0, 0, 0, plus7)

	got := Parse(table, nowPlus7)
	if len(got.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", got.Errors)
	}
	want := []struct {
		name      string
		days      int
		countdown string
	}{
		{"Yesterday", -1, "1 day overdue"},
		{"Today", 0, "Today"},
		{"Tomorrow", 1, "Tomorrow"},
	}
	for i, w := range want {
		if got.Items[i].Name != w.name || got.Items[i].Days != w.days || got.Items[i].Countdown != w.countdown {
			t.Errorf("item %d = (%s, %d, %q), want (%s, %d, %q)",
				i, got.Items[i].Name, got.Items[i].Days, got.Items[i].Countdown, w.name, w.days, w.countdown)
		}
	}

	// 2026-12-14 22:00 -05:00 is already 2026-12-15 03:00 in UTC.
	// Countdown must use the local calendar date 2026-12-14.
	minus5 := time.FixedZone("UTC-5", -5*3600)
	nowMinus5 := time.Date(2026, 12, 14, 22, 0, 0, 0, minus5)

	got2 := Parse(table, nowMinus5)
	if len(got2.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", got2.Errors)
	}
	if got2.Items[0].Days != 0 || got2.Items[0].Countdown != "Today" {
		t.Errorf("UTC-5 2026-12-14 got (%d, %q), want (0, Today)", got2.Items[0].Days, got2.Items[0].Countdown)
	}
	if got2.Items[1].Days != 1 || got2.Items[1].Countdown != "Tomorrow" {
		t.Errorf("UTC-5 2026-12-15 got (%d, %q), want (1, Tomorrow)", got2.Items[1].Days, got2.Items[1].Countdown)
	}
	if got2.Items[2].Days != 2 || got2.Items[2].Countdown != "In 2 days" {
		t.Errorf("UTC-5 2026-12-16 got (%d, %q), want (2, In 2 days)", got2.Items[2].Days, got2.Items[2].Countdown)
	}
}

func TestCountdownAcrossDST(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		// Fall back to fixed zone if tzdata is unavailable on Windows.
		t.Skipf("tzdata unavailable: %v", err)
	}
	// 2026-03-08 is US spring-forward (23-hour day).
	now := time.Date(2026, 3, 8, 0, 30, 0, 0, ny)
	table := strings.Join([]string{
		"| Name | Price | Currency | Cycle | Next | Status |",
		"| --- | --- | --- | --- | --- | --- |",
		"| NextDay | 10 | USD | monthly | 2026-03-09 | active |",
	}, "\n")

	got := Parse(table, now)
	if len(got.Errors) != 0 || len(got.Items) != 1 {
		t.Fatalf("unexpected result: %+v", got)
	}
	if got.Items[0].Days != 1 || got.Items[0].Countdown != "Tomorrow" {
		t.Fatalf("DST spring-forward got (%d, %q), want (1, Tomorrow)", got.Items[0].Days, got.Items[0].Countdown)
	}
}

func TestEscapedPipesAndFormattingVariations(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	// No outer pipes, CRLF endings, leading/trailing blank lines, escaped pipes.
	table := "\r\n" + strings.Join([]string{
		"name | price | currency | cycle | next | status",
		"---|---|---|---|---|---",
		`TV \| Movies \| Live | 0019.99 | USD | monthly | 2026-12-20 | active`,
		`\|Leading | 00.5 | USD | monthly | 2026-12-20 | active`,
		`ZeroInt | 008 | USD | monthly | 2026-12-20 | active`,
		`Trailing\| | 000.00 | USD | free | | active`,
	}, "\r\n") + "\r\n\r\n"

	got := Parse(table, now)
	if len(got.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", got.Errors)
	}
	if len(got.Items) != 4 {
		t.Fatalf("got %d items, want 4", len(got.Items))
	}
	// Ties on Next preserve input order (stable sort); no-date item last.
	want := []struct {
		name  string
		price string
	}{
		{"TV | Movies | Live", "19.99"},
		{"|Leading", "0.50"},
		{"ZeroInt", "8.00"},
		{"Trailing|", "0.00"},
	}
	for i, w := range want {
		if got.Items[i].Name != w.name || got.Items[i].Price != w.price {
			t.Errorf("item %d = (%q, %q), want (%q, %q)", i, got.Items[i].Name, got.Items[i].Price, w.name, w.price)
		}
	}
	wantTotals := []Total{{Currency: "USD", Monthly: "28.49", Yearly: "341.88"}}
	if !slices.Equal(got.Totals, wantTotals) {
		t.Fatalf("totals mismatch:\n got: %+v\nwant: %+v", got.Totals, wantTotals)
	}
}

func TestHeaderOnlyEmptyTable(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	table := "| Name | Price | Currency | Cycle | Next | Status |\n| --- | --- | --- | --- | --- | --- |"
	got := Parse(table, now)
	if len(got.Errors) != 0 || len(got.Items) != 0 || len(got.Totals) != 0 {
		t.Fatalf("expected empty clean report, got %+v", got)
	}
}

func TestMalformedInputs(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		input string
	}{
		{"empty", ""},
		{"whitespace", "   \n\t\n"},
		{"plain text", "not a table"},
		{"no delimiter", "| Name | Price | Currency | Cycle | Next | Status |"},
		{"mismatched delimiter", "| Name | Price | Currency | Cycle | Next | Status |\n| --- | --- |"},
		{"wrong column name", "| Service | Price | Currency | Cycle | Next | Status |\n| --- | --- | --- | --- | --- | --- |"},
		{"wrong column order", "| Price | Name | Currency | Cycle | Next | Status |\n| --- | --- | --- | --- | --- | --- |"},
		{"too few header columns", "| Name | Price | Currency | Cycle | Status |\n| --- | --- | --- | --- | --- |"},
		{"extra trailing block", "| Name | Price | Currency | Cycle | Next | Status |\n| --- | --- | --- | --- | --- | --- |\n| A | 5 | USD | monthly | 2026-12-20 | active |\n\nextra paragraph"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Parse(tc.input, now)
			if len(got.Errors) == 0 {
				t.Fatalf("expected errors for %s, got none (%+v)", tc.name, got)
			}
			if len(got.Items) != 0 || len(got.Totals) != 0 {
				t.Fatalf("expected no items/totals for malformed table %s, got %+v", tc.name, got)
			}
		})
	}
}

func TestRowValidationErrorsAndPartialRecovery(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	table := strings.Join([]string{
		"| Name | Price | Currency | Cycle | Next | Status |",
		"| --- | --- | --- | --- | --- | --- |",
		"| Valid | 10.00 | USD | monthly | 2026-12-20 | active |",
		"| | 10.00 | USD | monthly | 2026-12-20 | active |",
		"| CurrencySymbol | $10.00 | USD | monthly | 2026-12-20 | active |",
		"| Negative | -5.00 | USD | monthly | 2026-12-20 | active |",
		"| Oversized | " + strings.Repeat("9", 64) + " | USD | monthly | 2026-12-20 | active |",
		"| BadCurrency | 10.00 | US | monthly | 2026-12-20 | active |",
		"| BadCycle | 10.00 | USD | daily | 2026-12-20 | active |",
		"| BadStatus | 10.00 | USD | monthly | 2026-12-20 | canceled |",
		"| MissingDateActive | 10.00 | USD | monthly | | active |",
		"| MissingDateTrial | 10.00 | USD | monthly | | trial |",
		"| InvalidDate | 10.00 | USD | monthly | 2026-02-29 | active |",
		"| InvalidDatePaused | 10.00 | USD | monthly | 2026/12/20 | paused |",
		"| FreeNonZero | 5.00 | USD | free | | active |",
		"| TooFew | 10.00 | USD |",
		"| TooMany | 10.00 | USD | monthly | 2026-12-20 | active | extra |",
		"| OptionalWithValidDate | 10.00 | USD | monthly | 2026-12-18 | paused |",
	}, "\n")

	got := Parse(table, now)
	if len(got.Items) != 2 {
		t.Fatalf("got %d valid items, want 2: %+v", len(got.Items), got.Items)
	}
	if got.Items[0].Name != "OptionalWithValidDate" || got.Items[1].Name != "Valid" {
		t.Fatalf("unexpected valid items order: %+v", got.Items)
	}
	if len(got.Totals) != 1 || got.Totals[0] != (Total{Currency: "USD", Monthly: "10.00", Yearly: "120.00"}) {
		t.Fatalf("unexpected totals: %+v", got.Totals)
	}
	if len(got.Errors) != 14 {
		t.Fatalf("got %d errors, want 14:\n%s", len(got.Errors), strings.Join(got.Errors, "\n"))
	}
}

func TestOptionalColumnsAndRowIdentity(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)

	// 9-column table with duplicate names, invalid rows interleaved, and short optional tails.
	table := strings.Join([]string{
		"| Name | Price | Currency | Cycle | Next | Status | URL | AutoRenew | Anchor |",
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- |",
		"| Cloud | 10.00 | USD | monthly | 2027-02-28 | active | https://billing.example.com/1 | yes | 31 |",
		"| Broken | bad | USD | monthly | 2026-12-15 | active | https://example.com | yes | 15 |",
		"| Cloud | 20.00 | USD | monthly | 2026-12-16 | active | http://example.com:8080/b?x=1#top | NO | |",
		"| BadURL | 5.00 | USD | monthly | 2026-12-17 | active | javascript:alert(1) | no | |",
		"| BadAuto | 5.00 | USD | monthly | 2026-12-17 | active | | true | |",
		"| BadAnchor | 5.00 | USD | monthly | 2026-12-17 | active | | | 32 |",
		"| ZeroAnchor | 5.00 | USD | monthly | 2026-12-17 | active | | | 0 |",
		"| Cloud | 0.00 | USD | free | | active | | | |",
		"| ShortTail | 8.00 | USD | monthly | 2026-12-15 | active |",
		"| TooMany | 8.00 | USD | monthly | 2026-12-15 | active | | | | extra |",
	}, "\n")

	got := Parse(table, now)
	if len(got.Errors) != 6 {
		t.Fatalf("got %d errors, want 6:\n%s", len(got.Errors), strings.Join(got.Errors, "\n"))
	}

	wantItems := []Item{
		{Row: 9, Name: "ShortTail", Price: "8.00", Currency: "USD", Cycle: "monthly", Next: "2026-12-15", Status: "active", Countdown: "Tomorrow", Days: 1},
		{Row: 3, Name: "Cloud", Price: "20.00", Currency: "USD", Cycle: "monthly", Next: "2026-12-16", Status: "active", Countdown: "In 2 days", Days: 2, URL: "http://example.com:8080/b?x=1#top", AutoRenew: false, Anchor: 0},
		{Row: 1, Name: "Cloud", Price: "10.00", Currency: "USD", Cycle: "monthly", Next: "2027-02-28", Status: "active", Countdown: "In 76 days", Days: 76, URL: "https://billing.example.com/1", AutoRenew: true, Anchor: 31},
		{Row: 8, Name: "Cloud", Price: "0.00", Currency: "USD", Cycle: "free", Next: "", Status: "active", Countdown: "", Days: 0},
	}
	if !slices.Equal(got.Items, wantItems) {
		t.Fatalf("items mismatch:\n got: %+v\nwant: %+v", got.Items, wantItems)
	}
}

func TestOptionalColumnHeaders(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	validHeaders := []string{
		"| Name | Price | Currency | Cycle | Next | Status | URL |\n| --- | --- | --- | --- | --- | --- | --- |\n| A | 5 | USD | monthly | 2026-12-20 | active | https://example.com |",
		"| Name | Price | Currency | Cycle | Next | Status | URL | AutoRenew |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n| A | 5 | USD | monthly | 2026-12-20 | active | | Yes |",
	}
	for i, tbl := range validHeaders {
		got := Parse(tbl, now)
		if len(got.Errors) != 0 || len(got.Items) != 1 {
			t.Fatalf("valid header case %d failed: %+v", i, got)
		}
	}

	invalidHeaders := []string{
		// Skipped URL
		"| Name | Price | Currency | Cycle | Next | Status | AutoRenew |\n| --- | --- | --- | --- | --- | --- | --- |",
		// Out of order optional columns
		"| Name | Price | Currency | Cycle | Next | Status | URL | Anchor | AutoRenew |\n| --- | --- | --- | --- | --- | --- | --- | --- | --- |",
		// Too many columns (10)
		"| Name | Price | Currency | Cycle | Next | Status | URL | AutoRenew | Anchor | Extra |\n| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |",
	}
	for i, tbl := range invalidHeaders {
		got := Parse(tbl, now)
		if len(got.Errors) == 0 {
			t.Fatalf("invalid header case %d expected error, got none", i)
		}
	}
}

func TestValidURL(t *testing.T) {
	valid := []string{
		"https://example.com",
		"https://billing.example.com/account?plan=pro#renew",
		"http://localhost:8080/subs",
		"HTTPS://EXAMPLE.COM/Path",
		"http://[::1]:8080/billing",
	}
	for _, u := range valid {
		if !ValidURL(u) {
			t.Errorf("ValidURL(%q) = false, want true", u)
		}
	}

	invalid := []string{
		"",
		"   ",
		"example.com/billing",
		"//example.com/billing",
		"/billing",
		"https:example.com",
		"https://",
		"https:///path",
		"https://:8080/path",
		"javascript:alert(1)",
		"file:///etc/passwd",
		"ftp://example.com/file",
		"mailto:test@example.com",
		"https://user:pass@example.com",
		"https://user@example.com",
		"https://@example.com",
		"https://example.com/a\nb",
		"https://example.com/a\rb",
		"https://example.com/a\tb",
		"https://example.com/a\x00b",
		"https://example.com/a\x7fb",
		"https://example.com/a\u0085b",
		"https://example.com/a b",
		" https://example.com",
	}
	for _, u := range invalid {
		if ValidURL(u) {
			t.Errorf("ValidURL(%q) = true, want false", u)
		}
	}
}
