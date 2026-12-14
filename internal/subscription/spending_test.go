package subscription

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSpendingGroupingCurrenciesAndExclusions(t *testing.T) {
	items := []Item{
		{Name: " Cloud ", Price: "10.00", Currency: "usd", Cycle: "monthly", Status: "active", AutoRenew: true},
		{Name: "Cloud", Price: "60.00", Currency: "USD", Cycle: "yearly", Status: "active", AutoRenew: false},
		{Name: "Beta", Price: "15.00", Currency: "USD", Cycle: "monthly", Status: "active", AutoRenew: true},
		{Name: "Alpha", Price: "15.00", Currency: "USD", Cycle: "monthly", Status: "active", AutoRenew: false},
		{Name: "Gym", Price: "45.00", Currency: "eur", Cycle: "quarterly", Status: "active", AutoRenew: true},
		// Excluded rows:
		{Name: "FreeActive", Price: "0.00", Currency: "USD", Cycle: "free", Status: "active", AutoRenew: true},
		{Name: "TrialSub", Price: "99.00", Currency: "USD", Cycle: "monthly", Status: "trial", AutoRenew: true},
		{Name: "PausedSub", Price: "50.00", Currency: "USD", Cycle: "monthly", Status: "paused", AutoRenew: true},
		{Name: "CancelledSub", Price: "50.00", Currency: "EUR", Cycle: "monthly", Status: "cancelled", AutoRenew: true},
		{Name: "BadPrice", Price: "nope", Currency: "USD", Cycle: "monthly", Status: "active"},
	}
	snapshot := slices.Clone(items)

	got := Spending(items)
	if !slices.Equal(items, snapshot) {
		t.Fatal("Spending mutated input slice")
	}
	if len(got) != 2 {
		t.Fatalf("got %d budgets, want 2: %+v", len(got), got)
	}

	// EUR sorted before USD.
	eur := got[0]
	if eur.Currency != "EUR" || eur.Monthly != "15.00" || eur.Yearly != "180.00" || eur.AutoMonthly != "15.00" {
		t.Fatalf("EUR budget = %+v", eur)
	}
	if len(eur.Services) != 1 || eur.Services[0].Name != "Gym" || eur.Services[0].Monthly != "15.00" || eur.Services[0].Share != 1 {
		t.Fatalf("EUR services = %+v", eur.Services)
	}

	// USD: Alpha=15, Beta=15, Cloud=10+5=15 => all tie at 15.00 -> Alpha, Beta, Cloud.
	// Total monthly = 45.00, yearly = 540.00; auto = Cloud(10) + Beta(15) = 25.00.
	usd := got[1]
	if usd.Currency != "USD" || usd.Monthly != "45.00" || usd.Yearly != "540.00" || usd.AutoMonthly != "25.00" {
		t.Fatalf("USD budget = %+v", usd)
	}
	wantNames := []string{"Alpha", "Beta", "Cloud"}
	if len(usd.Services) != 3 {
		t.Fatalf("USD services len = %d, want 3", len(usd.Services))
	}
	for i, name := range wantNames {
		svc := usd.Services[i]
		if svc.Name != name || svc.Monthly != "15.00" || math.Abs(svc.Share-1.0/3.0) > 1e-12 {
			t.Errorf("USD service %d = %+v, want (%s, 15.00, 1/3)", i, svc, name)
		}
	}
}

func TestSpendingFractionalExactTieBreakAndRounding(t *testing.T) {
	// Three weekly $1 subs grouped under "News" -> exact monthly 13.00 (not 12.99).
	// Two services with same formatted 2-dec monthly (0.01) but different exact costs:
	// "Higher": yearly 0.14 -> monthly 0.01166... > "Lower": yearly 0.13 -> monthly 0.01083...
	items := []Item{
		{Name: "News", Price: "1.00", Currency: "USD", Cycle: "weekly", Status: "active", AutoRenew: true},
		{Name: "News", Price: "1.00", Currency: "USD", Cycle: "weekly", Status: "active", AutoRenew: true},
		{Name: "News", Price: "1.00", Currency: "USD", Cycle: "weekly", Status: "active", AutoRenew: true},
		{Name: "Lower", Price: "0.13", Currency: "USD", Cycle: "yearly", Status: "active"},
		{Name: "Higher", Price: "0.14", Currency: "USD", Cycle: "yearly", Status: "active"},
	}

	got := Spending(items)
	if len(got) != 1 {
		t.Fatalf("got %d budgets, want 1", len(got))
	}
	b := got[0]
	// Yearly = 156 + 0.13 + 0.14 = 156.27; Monthly = 156.27/12 = 13.0225 -> 13.02.
	// AutoMonthly = 156/12 = 13.00.
	if b.Monthly != "13.02" || b.Yearly != "156.27" || b.AutoMonthly != "13.00" {
		t.Fatalf("budget = %+v, want Monthly=13.02 Yearly=156.27 AutoMonthly=13.00", b)
	}
	wantOrder := []string{"News", "Higher", "Lower"}
	for i, name := range wantOrder {
		if b.Services[i].Name != name {
			t.Errorf("service %d = %q, want %q", i, b.Services[i].Name, name)
		}
	}
	if b.Services[0].Monthly != "13.00" || b.Services[1].Monthly != "0.01" || b.Services[2].Monthly != "0.01" {
		t.Fatalf("unexpected service monthly amounts: %+v", b.Services)
	}
}

func TestSpendingZeroAndEmpty(t *testing.T) {
	if got := Spending(nil); len(got) != 0 {
		t.Fatalf("Spending(nil) = %+v, want empty", got)
	}
	if got := Spending([]Item{{Name: "Free", Price: "0.00", Currency: "USD", Cycle: "free", Status: "active"}}); len(got) != 0 {
		t.Fatalf("Spending(free only) = %+v, want empty", got)
	}

	// Active paid cycle with zero price yields 0.00 totals and 0 share (no NaN/Inf).
	got := Spending([]Item{
		{Name: "PromoB", Price: "0.00", Currency: "USD", Cycle: "monthly", Status: "active"},
		{Name: "PromoA", Price: "0", Currency: "USD", Cycle: "yearly", Status: "active"},
	})
	if len(got) != 1 {
		t.Fatalf("got %d budgets, want 1", len(got))
	}
	b := got[0]
	if b.Monthly != "0.00" || b.Yearly != "0.00" || b.AutoMonthly != "0.00" {
		t.Fatalf("zero budget = %+v", b)
	}
	if len(b.Services) != 2 || b.Services[0].Name != "PromoA" || b.Services[1].Name != "PromoB" {
		t.Fatalf("zero services order = %+v", b.Services)
	}
	for _, s := range b.Services {
		if s.Monthly != "0.00" || s.Share != 0 || math.IsNaN(s.Share) {
			t.Fatalf("zero service = %+v, want Monthly=0.00 Share=0", s)
		}
	}
}

func TestSpendingLargeExactAmounts(t *testing.T) {
	// Exceeds float64's 53-bit integer precision (2^53 ≈ 9e15).
	items := []Item{
		{Name: "Enterprise", Price: "10000000000000000.01", Currency: "USD", Cycle: "monthly", Status: "active", AutoRenew: true},
		{Name: "Enterprise", Price: "10000000000000000.02", Currency: "USD", Cycle: "monthly", Status: "active"},
	}

	got := Spending(items)
	if len(got) != 1 {
		t.Fatalf("got %d budgets, want 1", len(got))
	}
	b := got[0]
	if b.Monthly != "20000000000000000.03" || b.Yearly != "240000000000000000.36" || b.AutoMonthly != "10000000000000000.01" {
		t.Fatalf("large budget = %+v", b)
	}
	if len(b.Services) != 1 || b.Services[0].Monthly != "20000000000000000.03" || b.Services[0].Share != 1 {
		t.Fatalf("large service = %+v", b.Services)
	}
}

func TestSpendingParseMaxPriceLenRegression(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	maxInt := strings.Repeat("1", 32)           // normalized to 35 chars ending ".00"
	maxOneDec := strings.Repeat("2", 30) + ".1" // normalized to 33 chars ending ".10"
	table := strings.Join([]string{
		"| Name | Price | Currency | Cycle | Next | Status |",
		"| --- | --- | --- | --- | --- | --- |",
		"| MaxInt | " + maxInt + " | USD | monthly | 2026-12-20 | active |",
		"| MaxDec | " + maxOneDec + " | EUR | monthly | 2026-12-20 | active |",
	}, "\n")

	rep := Parse(table, now)
	if len(rep.Errors) != 0 || len(rep.Items) != 2 || len(rep.Totals) != 2 {
		t.Fatalf("unexpected parse result: %+v", rep)
	}
	got := Spending(rep.Items)
	if len(got) != len(rep.Totals) {
		t.Fatalf("Spending returned %d budgets, want %d matching Report.Totals", len(got), len(rep.Totals))
	}
	for i, tot := range rep.Totals {
		if got[i].Currency != tot.Currency || got[i].Monthly != tot.Monthly || got[i].Yearly != tot.Yearly {
			t.Errorf("budget %d = (%s, %s, %s), want Report.Totals (%s, %s, %s)",
				i, got[i].Currency, got[i].Monthly, got[i].Yearly, tot.Currency, tot.Monthly, tot.Yearly)
		}
	}

	// Truly oversized prices must still be rejected.
	if _, ok := analyticsPrice(strings.Repeat("9", 33) + ".00"); ok {
		t.Fatal("expected 33-digit integer + .00 to be rejected")
	}
	if _, ok := analyticsPrice(strings.Repeat("9", 30) + ".12"); ok {
		t.Fatal("expected 33-char non-padded decimal to be rejected")
	}
	if _, ok := analyticsPrice("1." + strings.Repeat("0", 40)); ok {
		t.Fatal("expected oversized zero-padded decimal to be rejected")
	}
}
