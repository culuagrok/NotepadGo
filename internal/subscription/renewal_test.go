package subscription

import "testing"

func TestPaidCyclesAndTrialPromotion(t *testing.T) {
	cases := []struct {
		name       string
		in         Item
		wantNext   string
		wantStatus string
		wantAnchor int
	}{
		{
			name:       "weekly +7 clears stale anchor",
			in:         Item{Row: 1, Name: "News", Cycle: "weekly", Next: "2026-01-28", Status: "active", Anchor: 31, AutoRenew: true},
			wantNext:   "2026-02-04",
			wantStatus: "active",
			wantAnchor: 0,
		},
		{
			name:       "monthly regular no clamp",
			in:         Item{Row: 2, Name: "Music", Cycle: "monthly", Next: "2026-01-15", Status: "active"},
			wantNext:   "2026-02-15",
			wantStatus: "active",
			wantAnchor: 0,
		},
		{
			name:       "trial becomes active",
			in:         Item{Row: 3, Name: "Video", Cycle: "monthly", Next: "2026-05-10", Status: "trial", Countdown: "Today", Days: 0},
			wantNext:   "2026-06-10",
			wantStatus: "active",
			wantAnchor: 0,
		},
		{
			name:       "quarterly clamp Nov 30 to Feb 28",
			in:         Item{Row: 4, Name: "Box", Cycle: "quarterly", Next: "2026-11-30", Status: "active"},
			wantNext:   "2027-02-28",
			wantStatus: "active",
			wantAnchor: 30,
		},
		{
			name:       "quarterly restore from anchor Feb 28 to May 30",
			in:         Item{Row: 4, Name: "Box", Cycle: "quarterly", Next: "2027-02-28", Status: "active", Anchor: 30},
			wantNext:   "2027-05-30",
			wantStatus: "active",
			wantAnchor: 0,
		},
		{
			name:       "yearly non-leap regular",
			in:         Item{Row: 5, Name: "Domain", Cycle: "yearly", Next: "2026-06-15", Status: "active"},
			wantNext:   "2027-06-15",
			wantStatus: "active",
			wantAnchor: 0,
		},
		{
			name:       "year boundary monthly",
			in:         Item{Row: 6, Name: "Cloud", Cycle: "monthly", Next: "2026-12-31", Status: "active"},
			wantNext:   "2027-01-31",
			wantStatus: "active",
			wantAnchor: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Paid(tc.in)
			if err != nil {
				t.Fatalf("Paid(%+v) unexpected error: %v", tc.in, err)
			}
			if got.Next != tc.wantNext || got.Status != tc.wantStatus || got.Anchor != tc.wantAnchor {
				t.Fatalf("got (Next=%q, Status=%q, Anchor=%d), want (%q, %q, %d)",
					got.Next, got.Status, got.Anchor, tc.wantNext, tc.wantStatus, tc.wantAnchor)
			}
			if got.Countdown != "" || got.Days != 0 {
				t.Fatalf("expected stale countdown cleared, got (%q, %d)", got.Countdown, got.Days)
			}
			if got.Row != tc.in.Row || got.Name != tc.in.Name || got.AutoRenew != tc.in.AutoRenew {
				t.Fatalf("unexpected field mutation: got %+v from %+v", got, tc.in)
			}
		})
	}
}

func TestPaidMonthEndClampAndLeapYears(t *testing.T) {
	// Non-leap year: Jan 31 -> Feb 28 (Anchor 31) -> Mar 31 (Anchor 0) -> Apr 30 (Anchor 31) -> May 31 (Anchor 0).
	it := Item{Name: "Sub", Cycle: "monthly", Next: "2026-01-31", Status: "active"}
	steps := []struct {
		next   string
		anchor int
	}{
		{"2026-02-28", 31},
		{"2026-03-31", 0},
		{"2026-04-30", 31},
		{"2026-05-31", 0},
	}
	for i, want := range steps {
		var err error
		it, err = Paid(it)
		if err != nil {
			t.Fatalf("step %d unexpected error: %v", i, err)
		}
		if it.Next != want.next || it.Anchor != want.anchor {
			t.Fatalf("step %d got (%q, %d), want (%q, %d)", i, it.Next, it.Anchor, want.next, want.anchor)
		}
	}

	// Leap year monthly: 2024-01-31 -> 2024-02-29 (Anchor 31) -> 2024-03-31 (Anchor 0).
	leap := Item{Name: "LeapMo", Cycle: "monthly", Next: "2024-01-31", Status: "active"}
	leap, err := Paid(leap)
	if err != nil || leap.Next != "2024-02-29" || leap.Anchor != 31 {
		t.Fatalf("leap Feb got (%q, %d, %v), want (2024-02-29, 31, nil)", leap.Next, leap.Anchor, err)
	}
	leap, err = Paid(leap)
	if err != nil || leap.Next != "2024-03-31" || leap.Anchor != 0 {
		t.Fatalf("leap Mar got (%q, %d, %v), want (2024-03-31, 0, nil)", leap.Next, leap.Anchor, err)
	}

	// Leap day yearly across 4-year cycle:
	// 2024-02-29 -> 2025-02-28 (29) -> 2026-02-28 (29) -> 2027-02-28 (29) -> 2028-02-29 (0).
	yr := Item{Name: "LeapYr", Cycle: "yearly", Next: "2024-02-29", Status: "active"}
	yrSteps := []struct {
		next   string
		anchor int
	}{
		{"2025-02-28", 29},
		{"2026-02-28", 29},
		{"2027-02-28", 29},
		{"2028-02-29", 0},
	}
	for i, want := range yrSteps {
		yr, err = Paid(yr)
		if err != nil {
			t.Fatalf("yearly leap step %d unexpected error: %v", i, err)
		}
		if yr.Next != want.next || yr.Anchor != want.anchor {
			t.Fatalf("yearly leap step %d got (%q, %d), want (%q, %d)", i, yr.Next, yr.Anchor, want.next, want.anchor)
		}
	}
}

func TestPaidRejectionsAndOverflow(t *testing.T) {
	cases := []struct {
		name string
		in   Item
	}{
		{"paused", Item{Cycle: "monthly", Next: "2026-01-15", Status: "paused"}},
		{"cancelled", Item{Cycle: "monthly", Next: "2026-01-15", Status: "cancelled"}},
		{"free", Item{Cycle: "free", Next: "2026-01-15", Status: "active"}},
		{"unknown cycle", Item{Cycle: "daily", Next: "2026-01-15", Status: "active"}},
		{"blank next", Item{Cycle: "monthly", Next: "", Status: "active"}},
		{"invalid next", Item{Cycle: "monthly", Next: "2026-02-30", Status: "active"}},
		{"anchor negative", Item{Cycle: "monthly", Next: "2026-01-15", Status: "active", Anchor: -1}},
		{"anchor > 31", Item{Cycle: "monthly", Next: "2026-01-15", Status: "active", Anchor: 32}},
		{"weekly overflow", Item{Cycle: "weekly", Next: "9999-12-25", Status: "active"}},
		{"monthly overflow", Item{Cycle: "monthly", Next: "9999-12-01", Status: "active"}},
		{"quarterly overflow", Item{Cycle: "quarterly", Next: "9999-10-01", Status: "active"}},
		{"yearly overflow", Item{Cycle: "yearly", Next: "9999-01-01", Status: "active"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := Paid(tc.in); err == nil {
				t.Fatalf("Paid(%+v) = %+v, want error", tc.in, got)
			}
		})
	}
}
