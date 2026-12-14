package subscription

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestForecastMultiCurrencyFilteringAndSorting(t *testing.T) {
	now := time.Date(2026, 3, 15, 18, 30, 0, 0, time.FixedZone("EDT", -4*3600))
	items := []Item{
		{Name: "  Zeta  ", Price: "10", Currency: "USD", Cycle: "monthly", Next: "2026-03-15", Status: "active"},
		{Name: "Alpha", Price: "5.50", Currency: "USD", Cycle: "monthly", Next: "2026-03-15", Status: "active"},
		{Name: "   ", Price: "99.00", Currency: "USD", Cycle: "monthly", Next: "2026-03-15", Status: "active"},
		{Name: "EuroPass", Price: "120", Currency: "eur", Cycle: "yearly", Next: "2026-04-13", Status: "active"},
		{Name: "Outside30", Price: "40", Currency: "EUR", Cycle: "yearly", Next: "2026-04-14", Status: "active"},
		{Name: "TrialItem", Price: "9.99", Currency: "USD", Cycle: "monthly", Next: "2026-03-16", Status: "trial"},
		{Name: "PausedItem", Price: "9.99", Currency: "USD", Cycle: "monthly", Next: "2026-03-16", Status: "paused"},
		{Name: "CancelledItem", Price: "9.99", Currency: "USD", Cycle: "monthly", Next: "2026-03-16", Status: "cancelled"},
		{Name: "FreeItem", Price: "0.00", Currency: "USD", Cycle: "free", Next: "2026-03-16", Status: "active"},
	}
	orig := slices.Clone(items)

	got := Forecast(items, now)
	if !slices.Equal(items, orig) {
		t.Fatal("Forecast mutated input items")
	}
	if len(got) != 2 || got[0].Currency != "EUR" || got[1].Currency != "USD" {
		t.Fatalf("currencies = %+v", got)
	}

	// EUR: 2026-04-13 is +29d (in Next30), 2026-04-14 is +30d (excluded from Next30).
	eur := got[0]
	if eur.Next30 != "120.00" || eur.Overdue != "0.00" {
		t.Fatalf("EUR totals: next30=%s overdue=%s", eur.Next30, eur.Overdue)
	}
	if eur.Months[0].Month != time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC) ||
		eur.Months[1].Amount != "160.00" || eur.Months[1].PeakRatio != 1 || eur.Months[0].PeakRatio != 0 {
		t.Fatalf("EUR months: m0=%+v m1=%+v", eur.Months[0], eur.Months[1])
	}

	// USD: blank name skipped, Zeta trimmed, ordered by date then name.
	usd := got[1]
	if usd.Next30 != "15.50" || usd.Overdue != "0.00" {
		t.Fatalf("USD totals: next30=%s overdue=%s", usd.Next30, usd.Overdue)
	}
	wantCharges := []Charge{
		{Date: "2026-03-15", Name: "Alpha", Amount: "5.50"},
		{Date: "2026-03-15", Name: "Zeta", Amount: "10.00"},
	}
	if !slices.Equal(usd.Months[0].Charges, wantCharges) {
		t.Fatalf("USD month 0 charges = %+v, want %+v", usd.Months[0].Charges, wantCharges)
	}
	if usd.Months[11].Month != time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC) || usd.Months[11].Amount != "15.50" {
		t.Fatalf("USD month 11 = %+v", usd.Months[11])
	}
}

func TestForecastPrecisionAndNormalizedMaxPrice(t *testing.T) {
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)

	// 32-digit integer normalized by Parse to 35 chars with ".00".
	maxInt := strings.Repeat("9", maxPriceLen)
	maxNorm := maxInt + ".00"
	got := Forecast([]Item{
		{Name: "Huge", Price: maxNorm, Currency: "USD", Cycle: "yearly", Next: "2026-05-10", Status: "active"},
	}, now)
	if len(got) != 1 || got[0].Next30 != maxNorm || got[0].Months[0].Amount != maxNorm || got[0].Months[0].Charges[0].Amount != maxNorm {
		t.Fatalf("normalized max price = %+v, want %s", got, maxNorm)
	}

	// Extra-precision fractional prices sum exactly before rounding to 2 decimals:
	// 3 * 1.004 = 3.012 -> "3.01" (rounding each first would give 3.00).
	got = Forecast([]Item{
		{Name: "A", Price: "1.004", Currency: "USD", Cycle: "monthly", Next: "2026-05-02", Status: "active"},
		{Name: "B", Price: "1.004", Currency: "USD", Cycle: "monthly", Next: "2026-05-03", Status: "active"},
		{Name: "C", Price: "1.004", Currency: "USD", Cycle: "monthly", Next: "2026-05-04", Status: "active"},
	}, now)
	if len(got) != 1 || got[0].Next30 != "3.01" || got[0].Months[0].Amount != "3.01" {
		t.Fatalf("exact fractional sum = %+v, want 3.01", got)
	}
}

func TestForecastAnchorClampingLeapAndCycles(t *testing.T) {
	t.Run("monthly anchor clamping", func(t *testing.T) {
		now := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
		got := Forecast([]Item{
			{Name: "Plan", Price: "10.00", Currency: "USD", Cycle: "monthly", Next: "2026-02-28", Status: "active", Anchor: 31},
		}, now)
		wantDates := []string{
			"2026-02-28", "2026-03-31", "2026-04-30", "2026-05-31",
			"2026-06-30", "2026-07-31", "2026-08-31", "2026-09-30",
			"2026-10-31", "2026-11-30", "2026-12-31", "2027-01-31",
		}
		for i, want := range wantDates {
			if len(got[0].Months[i].Charges) != 1 || got[0].Months[i].Charges[0].Date != want {
				t.Fatalf("month %d charges = %+v, want %s", i, got[0].Months[i].Charges, want)
			}
		}
	})

	t.Run("yearly Feb 29 leap restoration", func(t *testing.T) {
		now := time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC)
		got := Forecast([]Item{
			{Name: "Leap", Price: "24.00", Currency: "USD", Cycle: "yearly", Next: "2024-02-29", Status: "active"},
		}, now)
		if got[0].Overdue != "24.00" {
			t.Fatalf("overdue = %s, want 24.00", got[0].Overdue)
		}
		m := got[0].Months[8]
		if len(m.Charges) != 1 || m.Charges[0].Date != "2028-02-29" {
			t.Fatalf("2028-02 charges = %+v, want 2028-02-29", m.Charges)
		}
	})

	t.Run("weekly and quarterly peak ratio", func(t *testing.T) {
		now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		got := Forecast([]Item{
			{Name: "Weekly", Price: "10.00", Currency: "USD", Cycle: "weekly", Next: "2026-01-01", Status: "active"},
			{Name: "Quarter", Price: "50.00", Currency: "USD", Cycle: "quarterly", Next: "2026-01-31", Status: "active"},
		}, now)
		p := got[0]
		if p.Months[0].Amount != "100.00" || p.Months[0].PeakRatio != 1 {
			t.Fatalf("Jan = %+v", p.Months[0])
		}
		if p.Months[1].Amount != "40.00" || math.Abs(p.Months[1].PeakRatio-0.4) > 1e-9 {
			t.Fatalf("Feb = %+v", p.Months[1])
		}
		if p.Months[3].Amount != "100.00" || p.Months[3].Charges[len(p.Months[3].Charges)-1].Date != "2026-04-30" {
			t.Fatalf("Apr = %+v", p.Months[3])
		}
		if p.Next30 != "50.00" {
			t.Fatalf("Next30 = %s, want 50.00", p.Next30)
		}
	})
}

func TestForecastOverdueAncientAndYear9999(t *testing.T) {
	t.Run("very old dates fast-forward without looping", func(t *testing.T) {
		now := time.Date(2026, 12, 14, 23, 59, 0, 0, time.UTC)
		got := Forecast([]Item{
			{Name: "AncientWeekly", Price: "1.00", Currency: "USD", Cycle: "weekly", Next: "0001-01-01", Status: "active"},
			{Name: "AncientMonthly", Price: "2.00", Currency: "USD", Cycle: "monthly", Next: "0001-01-31", Status: "active"},
			{Name: "AncientYearly", Price: "3.00", Currency: "USD", Cycle: "yearly", Next: "1600-02-29", Status: "active"},
		}, now)
		p := got[0]
		if p.Overdue != "6.00" {
			t.Fatalf("overdue = %s, want 6.00", p.Overdue)
		}
		hasDate := func(monthIdx int, date, name string) bool {
			return slices.ContainsFunc(p.Months[monthIdx].Charges, func(c Charge) bool {
				return c.Date == date && c.Name == name
			})
		}
		if !hasDate(0, "2026-12-31", "AncientMonthly") || !hasDate(0, "2026-12-14", "AncientWeekly") {
			t.Fatalf("Dec 2026 charges = %+v", p.Months[0].Charges)
		}
		if !hasDate(2, "2027-02-28", "AncientMonthly") || !hasDate(2, "2027-02-28", "AncientYearly") {
			t.Fatalf("Feb 2027 charges = %+v", p.Months[2].Charges)
		}
	})

	t.Run("year 9999 boundary does not overflow", func(t *testing.T) {
		now := time.Date(9999, 11, 15, 0, 0, 0, 0, time.UTC)
		got := Forecast([]Item{
			{Name: "EndMonth", Price: "10.00", Currency: "USD", Cycle: "monthly", Next: "9999-11-20", Status: "active"},
			{Name: "EndWeek", Price: "5.00", Currency: "USD", Cycle: "weekly", Next: "9999-12-28", Status: "active"},
			{Name: "EndOverdue", Price: "7.00", Currency: "USD", Cycle: "yearly", Next: "9999-01-10", Status: "active"},
		}, now)
		p := got[0]
		if p.Overdue != "7.00" || p.Next30 != "10.00" || p.Months[0].Amount != "10.00" || p.Months[1].Amount != "15.00" {
			t.Fatalf("9999 projection = %+v", p)
		}
		for i := 2; i < 12; i++ {
			if p.Months[i].Amount != "0.00" || len(p.Months[i].Charges) != 0 {
				t.Fatalf("month %d beyond 9999 had charges: %+v", i, p.Months[i])
			}
		}
	})

	t.Run("DST transition uses UTC calendar days", func(t *testing.T) {
		loc, err := time.LoadLocation("America/New_York")
		if err != nil {
			t.Skip(err)
		}
		now := time.Date(2026, 3, 7, 12, 0, 0, 0, loc)
		got := Forecast([]Item{
			{Name: "Weekly", Price: "10.00", Currency: "USD", Cycle: "weekly", Next: "2026-03-01", Status: "active"},
		}, now)
		if got[0].Overdue != "10.00" || len(got[0].Months[0].Charges) == 0 || got[0].Months[0].Charges[0].Date != "2026-03-08" {
			t.Fatalf("DST weekly = %+v", got[0])
		}
	})

	t.Run("empty returns nil", func(t *testing.T) {
		if got := Forecast(nil, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); got != nil {
			t.Fatalf("expected nil, got %+v", got)
		}
	})
}
