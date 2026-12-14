package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui/editor"
)

func (n *note) canInsertSubscriptionTracker() bool {
	return n != nil && !n.paper && (n.path == "" || isMarkdown(n.path))
}

func subscriptionTrackerSample(now time.Time) string {
	next := now.AddDate(0, 0, 14).Format("2006-01-02")
	return subscriptionMarker + "\n" +
		"| Name | Price | Currency | Cycle | Next | Status |\n" +
		"| --- | --- | --- | --- | --- | --- |\n" +
		"| Cloud Storage | 9.99 | USD | monthly | " + next + " | active |"
}

// insertSubscriptionTracker inserts a standalone subscription tracker marker
// and sample Markdown table isolated by blank lines in one undoable edit,
// moves the caret after it, and turns on Markdown live preview.
func (n *note) insertSubscriptionTracker(now time.Time) {
	if !n.canInsertSubscriptionTracker() {
		return
	}
	text := n.code.Buffer.String()
	s := n.code.Selection()
	lo, hi := s.Start(), s.End()
	before, after := text[:lo], text[hi:]

	// Prepend a blank line at offset 0 so the marker starts on line 1; on
	// session restore the caret resets to line 0, which would otherwise
	// sit on the marker and hide the tracker preview.
	prefix := "\n\n"
	switch {
	case before == "\n", strings.HasSuffix(before, "\n\n"):
		prefix = ""
	case before == "", strings.HasSuffix(before, "\n"):
		prefix = "\n"
	}

	suffix := "\n\n"
	switch {
	case strings.HasPrefix(after, "\n\n"):
		suffix = ""
	case strings.HasPrefix(after, "\n"):
		suffix = "\n"
	}

	block := subscriptionTrackerSample(now)
	caret := lo + len(prefix) + len(block) + 2
	n.apply([]editor.Edit{{Start: lo, End: hi, Text: prefix + block + suffix}}, []editor.Selection{{Anchor: caret, Head: caret}})
	if !n.preview {
		n.togglePreview()
		n.syncPath()
	}
}
