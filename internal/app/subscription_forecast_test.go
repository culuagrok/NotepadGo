package app

import (
	"math"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/subscription"
)

func sampleProjection(currency string) subscription.Projection {
	p := subscription.Projection{Currency: currency}
	for i := range p.Months {
		p.Months[i] = subscription.BillingMonth{
			Month:  time.Date(2027, time.Month(i+1), 1, 0, 0, 0, 0, time.UTC),
			Amount: "0.00",
		}
	}
	p.Months[0].Amount = "129.99"
	p.Months[0].PeakRatio = 1
	p.Months[0].Charges = []subscription.Charge{
		{Date: "2027-01-01", Name: "Music", Amount: "9.99"},
		{Date: "2027-01-15", Name: "Storage", Amount: "120.00"},
	}
	p.Months[2].Amount = "9.99"
	p.Months[2].PeakRatio = 0.08
	p.Months[2].Charges = []subscription.Charge{
		{Date: "2027-03-01", Name: "Music", Amount: "9.99"},
	}
	return p
}

func TestSubscriptionForecastInteractionAndEmptyState(t *testing.T) {
	p := sampleProjection("USD")
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(420), s.Padding(8)).Children(func() {
			subscriptionForecast(p, ui.NewSignal(0))
		})
	}, 440, 360)
	defer tt.Close()
	tt.Frame()

	// Month 0 is selected initially with its total and chronological charges.
	joined := strings.Join(tt.Texts(), " ")
	for _, want := range []string{"January 2027", "129.99 USD", "2027-01-01", "Music", "9.99 USD", "2027-01-15", "Storage", "120.00 USD"} {
		if !strings.Contains(joined, want) {
			t.Errorf("initial month missing %q in %q", want, joined)
		}
	}
	if strings.Index(joined, "2027-01-01") > strings.Index(joined, "2027-01-15") {
		t.Errorf("charges out of chronological order in %q", joined)
	}

	// Clicking an empty month shows the empty state.
	if err := tt.Click("Forecast Feb 2027"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	joined = strings.Join(tt.Texts(), " ")
	for _, want := range []string{"February 2027", "0.00 USD", "No scheduled renewals this month."} {
		if !strings.Contains(joined, want) {
			t.Errorf("empty month missing %q in %q", want, joined)
		}
	}

	// Clicking another populated month switches the itemized breakdown.
	if err := tt.Click("Forecast Mar 2027"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	joined = strings.Join(tt.Texts(), " ")
	for _, want := range []string{"March 2027", "9.99 USD", "2027-03-01", "Music"} {
		if !strings.Contains(joined, want) {
			t.Errorf("selected month Mar missing %q in %q", want, joined)
		}
	}
	if strings.Contains(joined, "Storage") {
		t.Errorf("previous month charge leaked into Mar: %q", joined)
	}
}

func TestSubscriptionForecastEqualBarsAndCompactWidths(t *testing.T) {
	p := sampleProjection("VND")
	p.Months[0].Amount = "150000.00"
	p.Months[0].Charges = []subscription.Charge{
		{Date: "2027-01-14", Name: "Very Long Cloud Hosting Service Name", Amount: "150000.00"},
	}

	for _, width := range []float32{250, 480} {
		tt := ui.NewTester(func() {
			ui.Box().Style(s.Width(width)).Children(func() {
				subscriptionForecast(p, ui.NewSignal(0))
			})
		}, width, 340)
		tt.Frame()

		// All 12 month bars exist, fit within width, and share equal width.
		var firstW float32
		for i, bm := range p.Months {
			label := "Forecast " + bm.Month.UTC().Format("Jan 2006")
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("width=%g missing bar %q", width, label)
			}
			if r.X+r.W > width+0.5 {
				t.Errorf("width=%g bar %q overflowed: %+v", width, label, r)
			}
			if i == 0 {
				firstW = r.W
			} else if math.Abs(float64(r.W-firstW)) > 1.5 {
				t.Errorf("width=%g bar %d width=%g != bar 0 width=%g", width, i, r.W, firstW)
			}
		}

		// VND amounts use subscriptionAmount grouping without .00.
		joined := strings.Join(tt.Texts(), " ")
		if !strings.Contains(joined, "150,000 VND") {
			t.Errorf("width=%g missing grouped VND amount in %q", width, joined)
		}
		if r, ok := tt.Find("150,000 VND"); !ok || r.X+r.W > width+0.5 {
			t.Errorf("width=%g VND amount overflowed: rect=%+v ok=%v", width, r, ok)
		}

		// Selecting another month works even at narrow 250px width.
		if err := tt.Click("Forecast Mar 2027"); err != nil {
			t.Fatalf("width=%g click Forecast Mar 2027: %v", width, err)
		}
		tt.Frame()
		if !strings.Contains(strings.Join(tt.Texts(), " "), "March 2027") {
			t.Errorf("width=%g clicking Mar did not update selection: %q", width, tt.Texts())
		}
		tt.Close()
	}
}

func TestSubscriptionForecastLongAmountsAndZeroBar(t *testing.T) {
	huge := "12345678901234567890123456789012.00"
	p := sampleProjection("USD")
	p.Months[0].Amount = huge
	p.Months[0].PeakRatio = 1
	p.Months[0].Charges = []subscription.Charge{
		{Date: "2027-01-14", Name: "Very Long Cloud Hosting Service Name", Amount: huge},
	}
	// Month 1 has a zero-amount charge: PeakRatio is 0 so bar must stay baseline.
	p.Months[1].Amount = "0.00"
	p.Months[1].PeakRatio = 0
	p.Months[1].Charges = []subscription.Charge{
		{Date: "2027-02-01", Name: "Free Trial", Amount: "0.00"},
	}

	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(250)).Children(func() {
			subscriptionForecast(p, ui.NewSignal(0))
		})
	}, 250, 340)
	defer tt.Close()
	tt.Frame()

	// At 250px with a 32-digit amount, month header, date, service name and amount all remain visible without overflowing.
	for _, label := range []string{"January 2027", "2027-01-14", "Very Long Cloud Hosting Service Name", formatForecastAmount(huge, "USD")} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("250px huge-amount view missing %q in %q", label, tt.Texts())
		}
		if r.W <= 0 || r.X+r.W > 250.5 {
			t.Errorf("250px huge-amount %q bad rect: %+v", label, r)
		}
	}
	rMonth, _ := tt.Find("January 2027")
	rName, _ := tt.Find("Very Long Cloud Hosting Service Name")
	if rMonth.W < 70 {
		t.Errorf("250px month header squeezed too narrow: %+v", rMonth)
	}
	if rName.W < 40 {
		t.Errorf("250px service name squeezed too narrow: %+v", rName)
	}

	// Clicking the zero-amount month with a charge still selects and displays it, while PeakRatio==0 keeps a baseline bar.
	if err := tt.Click("Forecast Feb 2027"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), " "), "Free Trial") {
		t.Errorf("zero-amount month charge missing: %q", tt.Texts())
	}
	// PeakRatio == 0 bar must not paint accent color above the 2px baseline.
	rFeb, ok := tt.Find("Forecast Feb 2027")
	if !ok {
		t.Fatal("missing Forecast Feb 2027")
	}
	midX := int(rFeb.X + rFeb.W/2)
	midY := int(rFeb.Y + forecastCompactBarHeight/2)
	img := tt.Image()
	c := img.RGBAAt(midX, midY)
	rJan, _ := tt.Find("Forecast Jan 2027")
	cJan := img.RGBAAt(int(rJan.X+rJan.W/2), int(rJan.Y+forecastCompactBarHeight/2))
	if c == cJan {
		t.Errorf("zero-amount month with charge painted nonzero bar like peak month: feb=%v jan=%v", c, cJan)
	}

	// Short window (<=380px) uses shorter bars than desktop height so the month header fits above the fold.
	ttTall := ui.NewTester(func() {
		ui.Box().Style(s.Width(420)).Children(func() {
			subscriptionForecast(p, ui.NewSignal(0))
		})
	}, 440, 600)
	defer ttTall.Close()
	ttTall.Frame()
	rTallJan, okTall := ttTall.Find("Forecast Jan 2027")
	if !okTall || rJan.H >= rTallJan.H-30 {
		t.Errorf("sticky bar height %g not shorter than desktop %g", rJan.H, rTallJan.H)
	}
}
