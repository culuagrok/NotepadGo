package app

import (
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

const accountSrc = "top\n\n<!-- accounts -->\n\n" +
	"| Web / App | Account | Last access | Expired in: |\n" +
	"| --- | --- | --- | --- |\n" +
	"| https://filen.io | 3su3tuj35@mozmail.com | 2026/12/14 | 90 |\n" +
	"| https://www.4shared.com/ | 3su3tuj35@mozmail.com | 2026/09/05 | 179 |\n" +
	"| https://degoo.com | someone@gmail.com | 2026/12/14 | 90 |\n" +
	"| mega.nz | me@example.com | 2026-12-01 | 20 |\n\nend"

var accountNow = time.Date(2026, 12, 15, 7, 40, 0, 0, time.Local)

func TestAccountTrackerCompact(t *testing.T) {
	n, tt := newSubTestEditor(t, accountSrc, 340, 420, accountNow)
	n.code.Select(len(accountSrc), len(accountSrc))
	n.code.Refresh()
	tt.Frame()
	tt.Frame()
	if blocks := n.code.Blocks(); len(blocks) != 1 || blocks[0].Label != "Accounts" {
		t.Fatalf("blocks: %+v", blocks)
	}
	joined := strings.Join(tt.Texts(), " | ")
	for _, want := range []string{"Accounts", "1 expiring within 7 days · sign in to keep",
		"mega.nz", "6 days left", "until 2026-12-21",
		"4shared.com", "78 days left", "until 2027/03/03",
		"filen.io", "89 days left", "until 2027/03/14", "3su3tuj35@mozmail.com"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %q", want, joined)
		}
	}
	if strings.Index(joined, "mega.nz") > strings.Index(joined, "4shared.com") || strings.Index(joined, "4shared.com") > strings.Index(joined, "filen.io") {
		t.Errorf("not sorted by days left: %q", joined)
	}
	if path := os.Getenv("NOTEPAD_ACCOUNT_SNAPSHOT"); path != "" {
		f, _ := os.Create(path)
		png.Encode(f, tt.Image())
		f.Close()
	}

	if err := tt.Click("Actions for 4shared.com"); err != nil {
		t.Fatal(err)
	}
	want := []string{"Mark accessed today", "Open site", "Copy account", "-", "Edit", "Delete"}
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Fatalf("menu %q", got)
	}
	if err := tt.ChooseMenuItem("Mark accessed today"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	text := n.code.Buffer.String()
	if !strings.Contains(text, "| https://www.4shared.com/ | 3su3tuj35@mozmail.com | 2026/12/15 | 179 |") {
		t.Fatalf("not marked: %s", text)
	}
	if !tt.HasText("179 days left") {
		t.Errorf("card not refreshed: %q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if n.code.Buffer.String() != accountSrc {
		t.Fatal("undo did not restore the row")
	}

	tt.Frame()
	if err := tt.Click("Actions for mega.nz"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Delete"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if strings.Contains(n.code.Buffer.String(), "mega.nz") {
		t.Fatal("not deleted")
	}
}

func TestAccountTrackerAddAndWide(t *testing.T) {
	n, tt := newSubTestEditor(t, accountSrc, 900, 500, accountNow)
	n.code.Select(len(accountSrc), len(accountSrc))
	n.code.Refresh()
	tt.Frame()
	tt.Frame()
	for _, want := range []string{"Site", "Account", "Last access", "Expires", "Left", "2026/09/05", "2027/03/03"} {
		if !tt.HasText(want) {
			t.Errorf("wide view missing %q in %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Add account"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("pcloud.com")
	if err := tt.Focus("Account login"); err != nil {
		t.Fatal(err)
	}
	tt.Type("me@example.com")
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if text := n.code.Buffer.String(); !strings.Contains(text, "| pcloud.com | me@example.com | 2026-12-15 | 90 |\n\nend") {
		t.Fatalf("add: %q", text)
	}
}

func TestInsertAccountTracker(t *testing.T) {
	n := newNote("", untitledFile(), textfile.Stamp{})
	w := newGroup(nil).newWorkspace()
	w.add(n, false)
	tt := ui.NewTester(w.view, 900, 520)
	defer tt.Close()
	tt.Frame()
	runPalette(t, tt, "insert account tracker")
	tt.Frame()
	tt.Frame()
	if !n.liveOn() || !strings.Contains(n.code.Buffer.String(), "<!-- accounts -->") || !tt.HasText("filen.io") {
		t.Fatalf("insert failed: %q %q", n.code.Buffer.String(), tt.Texts())
	}
}
