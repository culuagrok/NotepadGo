package subscription

import (
	"cmp"
	"maps"
	"math/big"
	"slices"
	"strings"
	"time"
)

// Projection is a 12-month cash-flow forecast for one currency.
type Projection struct {
	Currency string
	Next30   string
	Overdue  string
	Months   [12]BillingMonth
}

// BillingMonth summarizes projected charges within a single calendar month.
type BillingMonth struct {
	Month     time.Time
	Amount    string
	PeakRatio float64
	Charges   []Charge
}

// Charge is a single projected renewal occurrence.
type Charge struct {
	Date   string
	Name   string
	Amount string
}

type currencyBucket struct {
	next30  *big.Rat
	overdue *big.Rat
	amounts [12]*big.Rat
	charges [12][]Charge
}

// Forecast projects active, non-free subscriptions per currency from the local
// calendar date of now through the end of the 12th calendar month (including
// the current partial month). Past Next dates contribute once to Overdue, and
// recurrences on or after today are projected on the same schedule.
func Forecast(items []Item, now time.Time) []Projection {
	ny, nm, nd := now.Date()
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, time.UTC)
	next30End := today.AddDate(0, 0, 30)
	windowEnd := time.Date(ny, nm+12, 1, 0, 0, 0, 0, time.UTC)

	buckets := map[string]*currencyBucket{}
	bucketFor := func(cur string) *currencyBucket {
		b := buckets[cur]
		if b == nil {
			b = &currencyBucket{next30: new(big.Rat), overdue: new(big.Rat)}
			for i := range b.amounts {
				b.amounts[i] = new(big.Rat)
			}
			buckets[cur] = b
		}
		return b
	}

	for _, it := range items {
		if strings.ToLower(strings.TrimSpace(it.Status)) != "active" {
			continue
		}
		cycle := strings.ToLower(strings.TrimSpace(it.Cycle))
		if annualFactor(cycle) == 0 {
			continue
		}
		name := strings.TrimSpace(it.Name)
		currency := strings.ToUpper(strings.TrimSpace(it.Currency))
		if name == "" || !isValidCurrency(currency) {
			continue
		}
		price, ok := analyticsPrice(it.Price)
		if !ok {
			continue
		}
		if it.Anchor < 0 || it.Anchor > 31 {
			continue
		}
		nextDate, ok := parseISODate(strings.TrimSpace(it.Next))
		if !ok {
			continue
		}

		b := bucketFor(currency)
		if nextDate.Before(today) {
			b.overdue.Add(b.overdue, price)
		}

		amountStr := price.FloatString(2)
		projectRecurrences(nextDate, cycle, it.Anchor, today, windowEnd, func(d time.Time) {
			idx := (d.Year()-ny)*12 + int(d.Month()-nm)
			if idx < 0 || idx >= 12 {
				return
			}
			b.amounts[idx].Add(b.amounts[idx], price)
			b.charges[idx] = append(b.charges[idx], Charge{
				Date:   d.Format(time.DateOnly),
				Name:   name,
				Amount: amountStr,
			})
			if d.Before(next30End) {
				b.next30.Add(b.next30, price)
			}
		})
	}

	if len(buckets) == 0 {
		return nil
	}

	out := make([]Projection, 0, len(buckets))
	for _, cur := range slices.Sorted(maps.Keys(buckets)) {
		b := buckets[cur]
		peak := new(big.Rat)
		for i := range b.amounts {
			if b.amounts[i].Cmp(peak) > 0 {
				peak.Set(b.amounts[i])
			}
		}

		p := Projection{
			Currency: cur,
			Next30:   b.next30.FloatString(2),
			Overdue:  b.overdue.FloatString(2),
		}
		for i := range p.Months {
			charges := b.charges[i]
			slices.SortStableFunc(charges, func(a, b Charge) int {
				if c := cmp.Compare(a.Date, b.Date); c != 0 {
					return c
				}
				return cmp.Compare(a.Name, b.Name)
			})
			var ratio float64
			if peak.Sign() > 0 {
				ratio, _ = new(big.Rat).Quo(b.amounts[i], peak).Float64()
			}
			p.Months[i] = BillingMonth{
				Month:     time.Date(ny, nm+time.Month(i), 1, 0, 0, 0, 0, time.UTC),
				Amount:    b.amounts[i].FloatString(2),
				PeakRatio: ratio,
				Charges:   charges,
			}
		}
		out = append(out, p)
	}
	return out
}

func projectRecurrences(nextDate time.Time, cycle string, anchor int, today, windowEnd time.Time, emit func(time.Time)) {
	if cycle == "weekly" {
		d := nextDate
		if d.Before(today) {
			diffDays := (today.Unix() - d.Unix()) / 86400
			d = d.AddDate(0, 0, int(((diffDays+6)/7)*7))
		}
		for d.Year() <= maxISOYear && d.Before(windowEnd) {
			emit(d)
			d = d.AddDate(0, 0, 7)
		}
		return
	}

	var step int
	switch cycle {
	case "monthly":
		step = 1
	case "quarterly":
		step = 3
	case "yearly":
		step = 12
	default:
		return
	}

	wantDay := nextDate.Day()
	if anchor > 0 {
		wantDay = anchor
	}
	baseMonths := nextDate.Year()*12 + int(nextDate.Month()-1)

	k := 0
	if nextDate.Before(today) {
		todayMonths := today.Year()*12 + int(today.Month()-1)
		k = max(1, (todayMonths-baseMonths)/step)
	}

	for ; ; k++ {
		var d time.Time
		if k == 0 {
			d = nextDate
		} else {
			var ok bool
			d, ok = clampedMonthDate(baseMonths+k*step, wantDay)
			if !ok {
				return
			}
		}
		if d.Year() > maxISOYear || !d.Before(windowEnd) {
			return
		}
		if !d.Before(today) {
			emit(d)
		}
	}
}

func clampedMonthDate(totalMonths, wantDay int) (time.Time, bool) {
	y := totalMonths / 12
	if y > maxISOYear {
		return time.Time{}, false
	}
	m := time.Month(totalMonths%12 + 1)
	lastDay := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return time.Date(y, m, min(wantDay, lastDay), 0, 0, 0, 0, time.UTC), true
}
