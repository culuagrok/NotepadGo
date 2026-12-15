package app

import "time"

func subscriptionTrackerSample(now time.Time) string {
	next := now.AddDate(0, 0, 14).Format("2006-01-02")
	return subscriptionMarker + "\n" +
		"| Name | Price | Currency | Cycle | Next | Status |\n" +
		"| --- | --- | --- | --- | --- | --- |\n" +
		"| Cloud Storage | 9.99 | USD | monthly | " + next + " | active |"
}

func (n *note) insertSubscriptionTracker(now time.Time) {
	n.insertMarkdownBlock(subscriptionTrackerSample(now))
}
