package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// watchSubscriptionDay belongs to the current preview effect. A short bound on
// the wait also catches a changed clock or a computer waking up after midnight.
func watchSubscriptionDay(now time.Time, refresh func()) {
	year, month, day := now.Date()
	midnight := time.Date(year, month, day+1, 0, 0, 0, 0, now.Location())
	var cancel func()
	var schedule func(time.Time)
	schedule = func(at time.Time) {
		cancel = ui.Current().After(min(time.Minute, midnight.Sub(at)), func() {
			next := ui.Current().Now().Local()
			y, m, d := next.Date()
			if y != year || m != month || d != day {
				refresh()
				return
			}
			schedule(next)
		})
	}
	schedule(now)
	ui.OnCleanup(func() { cancel() })
}
