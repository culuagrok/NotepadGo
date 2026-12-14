package app

import (
	"errors"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/subscription"
)

func newSubscriptionDialogHost(w, h float32) (*subscriptionDialog, *ui.Tester) {
	var d subscriptionDialog
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			d.mount()
		})
	}, w, h)
	tt.Frame()
	return &d, tt
}

func TestSubscriptionDialogAddAndSave(t *testing.T) {
	d, tt := newSubscriptionDialogHost(900, 600)
	defer tt.Close()

	var saved subscription.Item
	d.show(subscription.Item{}, func(it subscription.Item) error {
		saved = it
		return nil
	})
	tt.Frame()

	if !tt.HasText("Add Subscription") {
		t.Fatalf("missing Add title: %q", tt.Texts())
	}
	for _, label := range []string{"Name", "Price", "Currency", "Cycle", "Next", "Status", "URL", "Auto-renew", "Save", "Cancel"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("missing label %q", label)
		}
	}

	tt.Type("Music")
	for _, step := range []struct{ target, text string }{
		{"Price", "9.99"},
		{"Currency", "USD"},
		{"Cycle", ""},
		{"yearly", ""},
		{"Next", "2027-01-15"},
		{"Status", ""},
		{"trial", ""},
		{"URL", "https://music.example"},
		{"Auto-renew", ""},
		{"Save", ""},
	} {
		if err := tt.Click(step.target); err != nil {
			t.Fatalf("click %q: %v", step.target, err)
		}
		if step.text != "" {
			tt.Type(step.text)
		}
	}
	tt.Frame()

	want := subscription.Item{
		Name:      "Music",
		Price:     "9.99",
		Currency:  "USD",
		Cycle:     "yearly",
		Next:      "2027-01-15",
		Status:    "trial",
		URL:       "https://music.example",
		AutoRenew: true,
	}
	if saved != want {
		t.Fatalf("saved = %+v, want %+v", saved, want)
	}
	if d.open.Peek() || d.save != nil || d.name.Peek() != "" || d.url.Peek() != "" || d.autoRenew.Peek() {
		t.Fatalf("dialog retained state after close")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites())+len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactivity: untracked=%v owned=%v static=%v", tt.Untracked(), tt.OwnedWrites(), tt.StaticEffects())
	}
}

func TestSubscriptionDialogEditValidationAndCancel(t *testing.T) {
	d, tt := newSubscriptionDialogHost(900, 600)
	defer tt.Close()

	initial := subscription.Item{
		Row:       3,
		Name:      "Storage",
		Price:     "19.99",
		Currency:  "USD",
		Cycle:     "monthly",
		Next:      "2027-02-01",
		Status:    "active",
		URL:       "https://cloud.example/billing",
		AutoRenew: true,
		Anchor:    15,
	}

	var saved subscription.Item
	fail := true
	d.show(initial, func(it subscription.Item) error {
		if fail {
			return errors.New("invalid price")
		}
		saved = it
		return nil
	})
	tt.Frame()

	if !tt.HasText("Edit Subscription") {
		t.Fatalf("missing Edit title: %q", tt.Texts())
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !d.open.Peek() || !tt.HasText("invalid price") {
		t.Fatalf("expected validation error while open: open=%v texts=%q", d.open.Peek(), tt.Texts())
	}

	if err := tt.Click("Auto-renew"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("invalid price") {
		t.Fatal("validation error did not clear on edit")
	}

	fail = false
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.open.Peek() || saved.Row != 3 || saved.Anchor != 15 || saved.AutoRenew {
		t.Fatalf("save result: open=%v saved=%+v", d.open.Peek(), saved)
	}

	// Cancel and Escape both dismiss without saving and release state.
	for _, dismiss := range []func(){
		func() {
			if err := tt.Click("Cancel"); err != nil {
				t.Fatal(err)
			}
		},
		func() { tt.Key(0, ui.KeyEscape) },
	} {
		called := false
		d.show(initial, func(subscription.Item) error {
			called = true
			return nil
		})
		tt.Frame()
		dismiss()
		tt.Frame()
		if d.open.Peek() || called || d.save != nil || d.row != 0 || d.anchor != 0 || d.name.Peek() != "" {
			t.Fatalf("dismiss leaked state: open=%v called=%v save=%v row=%d anchor=%d name=%q",
				d.open.Peek(), called, d.save != nil, d.row, d.anchor, d.name.Peek())
		}
	}
}

func TestSubscriptionDialogSticky340x340(t *testing.T) {
	d, tt := newSubscriptionDialogHost(340, 340)
	defer tt.Close()

	longErr := "validation failed: " +
		"line 1: next date must be YYYY-MM-DD; " +
		"line 2: price must be a non-negative decimal; " +
		"line 3: currency must be a 3-letter ISO code; " +
		"line 4: URL must start with http:// or https://; " +
		"line 5: extra detail that would overflow an uncapped error box"

	var saved subscription.Item
	fail := true
	d.show(subscription.Item{
		Row:      2,
		Name:     "Hosting",
		Price:    "150000",
		Currency: "VND",
		Cycle:    "monthly",
		Next:     "2027-01-14",
		Status:   "active",
		Anchor:   14,
	}, func(it subscription.Item) error {
		if fail {
			return errors.New(longErr)
		}
		saved = it
		return nil
	})
	tt.Frame()

	within := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %q in 340x340 sticky: %q", label, tt.Texts())
		}
		if r.X < 0 || r.Y < 0 || r.X+r.W > 340 || r.Y+r.H > 340 {
			t.Fatalf("%q overflows 340x340: %+v", label, r)
		}
		return r
	}

	panelBox := within("Subscription")
	within("Edit Subscription")
	within("Cancel")
	saveBox := within("Save")

	// Next input should be cleanly visible above Save without clipping, and
	// right padding should keep inputs clear of the scrollbar gutter.
	if err := tt.Click("Next"); err != nil {
		t.Fatalf("Next input not cleanly reachable in 340x340: %v", err)
	}
	nextBox := within("Next")
	if nextBox.Y+nextBox.H > saveBox.Y {
		t.Fatalf("Next field overlaps actions: next=%+v save=%+v", nextBox, saveBox)
	}
	nameBox := within("Name")
	if panelBox.X+panelBox.W-(nameBox.X+nameBox.W) < 18 {
		t.Fatalf("expected right scrollbar clearance: panel=%+v name=%+v", panelBox, nameBox)
	}

	// Trigger an oversized validation error and verify actions stay visible & clickable.
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("Save click in 340x340: %v", err)
	}
	tt.Frame()

	if !tt.HasText(longErr) {
		t.Fatalf("missing oversized error text in %q", tt.Texts())
	}
	cancelBox := within("Cancel")
	saveBox = within("Save")
	if cancelBox.X+cancelBox.W > saveBox.X {
		t.Fatalf("overlapping buttons in 340x340: cancel=%+v save=%+v", cancelBox, saveBox)
	}

	fail = false
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("Save retry after oversized error in 340x340: %v", err)
	}
	tt.Frame()
	if d.open.Peek() || saved.Row != 2 || saved.Anchor != 14 {
		t.Fatalf("340x340 save failed: open=%v saved=%+v", d.open.Peek(), saved)
	}
	if len(tt.Untracked())+len(tt.OwnedWrites())+len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactivity: untracked=%v owned=%v static=%v", tt.Untracked(), tt.OwnedWrites(), tt.StaticEffects())
	}
}
