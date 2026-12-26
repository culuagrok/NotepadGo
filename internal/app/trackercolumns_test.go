package app

import (
	"fmt"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/account"
	"notepad/internal/subscription"
)

// The columns grow with the text, so that zooming in cuts none of it off.
func TestTrackerColumnsFollowTextSize(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)
	subs := subscription.Parse("| Name | Price | Currency | Cycle | Next | Status |\n| --- | --- | --- | --- | --- | --- |\n"+
		"| Cloud | 9.99 | USD | monthly | 2026-12-28 | active |\n| Old | 5 | USD | monthly | 2026-12-30 | cancelled |\n", now)
	accounts := account.Parse("| Site | Account | Last access | Expires after |\n| --- | --- | --- | --- |\n| pcloud.com | me | 2026-12-01 | 90 |\n", now)
	if len(subs.Items) != 2 || len(accounts.Items) != 1 {
		t.Fatalf("items: %+v %+v", subs, accounts)
	}
	for _, size := range []float32{10, 13, 18, 26} {
		for _, wide := range []bool{true, false} {
			width := subscriptionCompactWidth * trackerScale(size)
			if !wide {
				width--
			}
			tt := ui.NewTester(func() {
				ui.Column().Style(s.Width(width), s.Gap(8)).Children(func() {
					subscriptionView(subs, size, width, func(string, subscription.Item) {}, subscriptionReminders{}, nil)
					accountView(accounts, 7, size, width, 0, func(string, account.Item) {}, nil)
				})
			}, width, 700)
			tt.Frame()
			paperSnapshot(t, tt, fmt.Sprintf("trackers-%v-%v", size, wide))
			if tt.HasText("Countdown") != wide || tt.HasText("Last access") != wide {
				t.Errorf("size %v, width %v: columns, want %v: %q", size, width, wide, tt.Texts())
			}
			for _, row := range [][2]string{{"Cancelled", "Actions for Old"}, {"Active", "Actions for Cloud"}, {accounts.Items[0].Countdown, "Actions for " + account.Name(accounts.Items[0].Site)}} {
				a, ok := tt.Find(row[0])
				b, ok2 := tt.Find(row[1])
				if wide && (!ok || !ok2 || a.X+a.W > b.X) {
					t.Errorf("size %v: %q at %v runs into %q at %v", size, row[0], a, row[1], b)
				}
			}
			tt.Close()
		}
	}
}
