package subscription

import (
	"cmp"
	"maps"
	"math/big"
	"slices"
	"strings"
)

// Budget summarizes active subscription spending for a single currency.
type Budget struct {
	Currency    string
	Monthly     string
	Yearly      string
	AutoMonthly string
	Services    []ServiceCost
}

// ServiceCost summarizes active monthly spending for one named service within a
// currency budget.
type ServiceCost struct {
	Name    string
	Monthly string
	Share   float64
}

type currencyBudget struct {
	yearly     *big.Rat
	autoYearly *big.Rat
	services   map[string]*big.Rat
}

// analyticsPrice parses an Item.Price for analytics, tolerating the ".00" or
// trailing "0" padding added by Parse/formatPrice when a valid maxPriceLen
// input is normalized past maxPriceLen while preserving normal size bounds.
func analyticsPrice(raw string) (*big.Rat, bool) {
	s := strings.TrimSpace(raw)
	if len(s) > maxPriceLen {
		if intPart, fracPart, ok := strings.Cut(s, "."); ok && len(fracPart) == 2 {
			fracPart = strings.TrimRight(fracPart, "0")
			if fracPart == "" {
				s = intPart
			} else {
				s = intPart + "." + fracPart
			}
		}
	}
	r, _, ok := parsePrice(s)
	return r, ok
}

// Spending aggregates active non-free subscription costs per currency using
// exact rational arithmetic, formatting amounts to two decimal places at the
// end. It does not mutate items.
func Spending(items []Item) []Budget {
	byCurrency := map[string]*currencyBudget{}

	for _, it := range items {
		if strings.ToLower(strings.TrimSpace(it.Status)) != "active" {
			continue
		}
		factor := annualFactor(strings.ToLower(strings.TrimSpace(it.Cycle)))
		if factor == 0 {
			continue
		}
		name := strings.TrimSpace(it.Name)
		cur := strings.ToUpper(strings.TrimSpace(it.Currency))
		if name == "" || !isValidCurrency(cur) {
			continue
		}
		price, ok := analyticsPrice(it.Price)
		if !ok {
			continue
		}

		annual := new(big.Rat).Mul(price, big.NewRat(factor, 1))
		cb := byCurrency[cur]
		if cb == nil {
			cb = &currencyBudget{
				yearly:     new(big.Rat),
				autoYearly: new(big.Rat),
				services:   map[string]*big.Rat{},
			}
			byCurrency[cur] = cb
		}
		cb.yearly.Add(cb.yearly, annual)
		if it.AutoRenew {
			cb.autoYearly.Add(cb.autoYearly, annual)
		}
		svc := cb.services[name]
		if svc == nil {
			svc = new(big.Rat)
			cb.services[name] = svc
		}
		svc.Add(svc, annual)
	}

	if len(byCurrency) == 0 {
		return nil
	}

	out := make([]Budget, 0, len(byCurrency))
	for _, cur := range slices.Sorted(maps.Keys(byCurrency)) {
		cb := byCurrency[cur]
		names := slices.Collect(maps.Keys(cb.services))
		slices.SortFunc(names, func(a, b string) int {
			if c := cb.services[b].Cmp(cb.services[a]); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		})

		services := make([]ServiceCost, 0, len(names))
		for _, name := range names {
			y := cb.services[name]
			var share float64
			if cb.yearly.Sign() != 0 {
				share, _ = new(big.Rat).Quo(y, cb.yearly).Float64()
			}
			services = append(services, ServiceCost{
				Name:    name,
				Monthly: new(big.Rat).Quo(y, rat12).FloatString(2),
				Share:   share,
			})
		}

		out = append(out, Budget{
			Currency:    cur,
			Monthly:     new(big.Rat).Quo(cb.yearly, rat12).FloatString(2),
			Yearly:      cb.yearly.FloatString(2),
			AutoMonthly: new(big.Rat).Quo(cb.autoYearly, rat12).FloatString(2),
			Services:    services,
		})
	}
	return out
}
