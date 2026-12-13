package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"notepad/internal/textfile"
)

func applyFormatStep(t *testing.T, st *editor.State, kind mobileFormatKind) {
	t.Helper()
	edits, sels := computeMobileFormat(st.Buffer, st.Selections(), kind)
	if len(edits) == 0 {
		return
	}
	st.Buffer.Edit(edits...)
	if len(sels) > 0 {
		st.SetSelections(sels...)
	}
	st.Refresh()
}

func TestMobileFormatInlineLogic(t *testing.T) {
	t.Run("selection wrap unwrap and undo", func(t *testing.T) {
		st := newEditor("Chào Hội An 朝の散歩 🚀")
		lo := strings.Index(st.Buffer.String(), "Hội An")
		hi := lo + len("Hội An")
		st.Select(lo, hi)

		applyFormatStep(t, st, formatBold)
		if got, want := st.Buffer.String(), "Chào **Hội An** 朝の散歩 🚀"; got != want {
			t.Fatalf("bold = %q, want %q", got, want)
		}
		if got := st.SelectedText(); got != "Hội An" {
			t.Fatalf("bold selection = %q, want %q", got, "Hội An")
		}
		if !mobileFormatActive(st.Buffer, st.Selections(), formatBold) {
			t.Fatal("bold active false")
		}

		// Nest italic inside bold.
		applyFormatStep(t, st, formatItalic)
		if got, want := st.Buffer.String(), "Chào ***Hội An*** 朝の散歩 🚀"; got != want {
			t.Fatalf("bold+italic = %q, want %q", got, want)
		}
		if !mobileFormatActive(st.Buffer, st.Selections(), formatBold) || !mobileFormatActive(st.Buffer, st.Selections(), formatItalic) {
			t.Fatal("bold+italic active flags missing")
		}

		// Unwrap italic while preserving bold.
		applyFormatStep(t, st, formatItalic)
		if got, want := st.Buffer.String(), "Chào **Hội An** 朝の散歩 🚀"; got != want {
			t.Fatalf("unwrap italic = %q, want %q", got, want)
		}

		// Unwrap bold.
		applyFormatStep(t, st, formatBold)
		if got, want := st.Buffer.String(), "Chào Hội An 朝の散歩 🚀"; got != want {
			t.Fatalf("unwrap bold = %q, want %q", got, want)
		}

		// Single-step undo returns to bold.
		st.Run(editor.Undo)
		if got, want := st.Buffer.String(), "Chào **Hội An** 朝の散歩 🚀"; got != want {
			t.Fatalf("undo unwrap = %q, want %q", got, want)
		}
		st.Run(editor.Redo)
		if got, want := st.Buffer.String(), "Chào Hội An 朝の散歩 🚀"; got != want {
			t.Fatalf("redo unwrap = %q, want %q", got, want)
		}
	})

	t.Run("reversed selection and outer spaces", func(t *testing.T) {
		st := newEditor("hello 朝の散歩 world")
		lo := strings.Index(st.Buffer.String(), " 朝の散歩 ")
		hi := lo + len(" 朝の散歩 ")
		st.Select(hi, lo) // reversed selection including outer spaces

		applyFormatStep(t, st, formatStrike)
		if got, want := st.Buffer.String(), "hello ~~朝の散歩~~ world"; got != want {
			t.Fatalf("strike = %q, want %q", got, want)
		}
		sel := st.Selection()
		if sel.Anchor <= sel.Head {
			t.Fatalf("lost reversed direction: %+v", sel)
		}
		if got := st.SelectedText(); got != "朝の散歩" {
			t.Fatalf("selected = %q", got)
		}
	})

	t.Run("empty selection word and blank", func(t *testing.T) {
		st := newEditor("Phở bò")
		st.Select(len("Phở"), len("Phở")) // caret at end of Unicode word
		applyFormatStep(t, st, formatBold)
		if got, want := st.Buffer.String(), "**Phở** bò"; got != want {
			t.Fatalf("word bold = %q, want %q", got, want)
		}
		// Caret stays inside word; second Bold unwraps.
		applyFormatStep(t, st, formatBold)
		if got, want := st.Buffer.String(), "Phở bò"; got != want {
			t.Fatalf("word unbold = %q, want %q", got, want)
		}

		// Empty buffer inserts delimiters with centered caret and second tap removes them.
		empty := newEditor("")
		empty.Select(0, 0)
		applyFormatStep(t, empty, formatCode)
		if got, want := empty.Buffer.String(), "``"; got != want || empty.Cursor() != 1 {
			t.Fatalf("empty code = %q caret=%d", got, empty.Cursor())
		}
		applyFormatStep(t, empty, formatCode)
		if got := empty.Buffer.String(); got != "" || empty.Cursor() != 0 {
			t.Fatalf("remove empty code = %q caret=%d", got, empty.Cursor())
		}
	})

	t.Run("multiline code fence and link", func(t *testing.T) {
		st := newEditor("line1\nline2")
		st.Select(0, st.Buffer.Len())
		applyFormatStep(t, st, formatCode)
		if got, want := st.Buffer.String(), "```\nline1\nline2\n```"; got != want {
			t.Fatalf("fence = %q, want %q", got, want)
		}
		applyFormatStep(t, st, formatCode)
		if got, want := st.Buffer.String(), "line1\nline2"; got != want {
			t.Fatalf("unfence = %q, want %q", got, want)
		}

		link := newEditor("Hội An")
		link.Select(0, link.Buffer.Len())
		applyFormatStep(t, link, formatLink)
		if got, want := link.Buffer.String(), "[Hội An](url)"; got != want || link.SelectedText() != "url" {
			t.Fatalf("link = %q sel=%q", got, link.SelectedText())
		}

		url := newEditor("https://example.com")
		url.Select(0, url.Buffer.Len())
		applyFormatStep(t, url, formatLink)
		if got, want := url.Buffer.String(), "[](https://example.com)"; got != want || url.Cursor() != 1 {
			t.Fatalf("url link = %q caret=%d", got, url.Cursor())
		}
	})
}

func TestMobileFormatChecklistAndLineLogic(t *testing.T) {
	t.Run("create and toggle single task including unicode", func(t *testing.T) {
		st := newEditor("  Mua cà phê 朝の散歩")
		st.Select(len("  Mua"), len("  Mua"))

		applyFormatStep(t, st, formatChecklist)
		if got, want := st.Buffer.String(), "  - [ ] Mua cà phê 朝の散歩"; got != want {
			t.Fatalf("create task = %q, want %q", got, want)
		}
		if !mobileFormatActive(st.Buffer, st.Selections(), formatChecklist) {
			t.Fatal("checklist active false")
		}

		applyFormatStep(t, st, formatChecklist)
		if got, want := st.Buffer.String(), "  - [x] Mua cà phê 朝の散歩"; got != want {
			t.Fatalf("check task = %q, want %q", got, want)
		}

		applyFormatStep(t, st, formatChecklist)
		if got, want := st.Buffer.String(), "  - [ ] Mua cà phê 朝の散歩"; got != want {
			t.Fatalf("uncheck task = %q, want %q", got, want)
		}

		// Convert task to bullet, then back to plain.
		applyFormatStep(t, st, formatBullet)
		if got, want := st.Buffer.String(), "  - Mua cà phê 朝の散歩"; got != want {
			t.Fatalf("task to bullet = %q, want %q", got, want)
		}
		applyFormatStep(t, st, formatBullet)
		if got, want := st.Buffer.String(), "  Mua cà phê 朝の散歩"; got != want {
			t.Fatalf("bullet to plain = %q, want %q", got, want)
		}
	})

	t.Run("multiline checklist create mixed toggle and blank preservation", func(t *testing.T) {
		src := "Hội An\n\n* Bánh mì\n1. 朝の散歩\n- [x] Xong"
		st := newEditor(src)
		st.Select(0, len(src))

		// First tap converts all non-blank non-task lines to unchecked tasks.
		applyFormatStep(t, st, formatChecklist)
		want1 := "- [ ] Hội An\n\n* [ ] Bánh mì\n- [ ] 朝の散歩\n- [x] Xong"
		if got := st.Buffer.String(); got != want1 {
			t.Fatalf("step1:\ngot:  %q\nwant: %q", got, want1)
		}

		// Second tap checks all unchecked tasks.
		applyFormatStep(t, st, formatChecklist)
		want2 := "- [x] Hội An\n\n* [x] Bánh mì\n- [x] 朝の散歩\n- [x] Xong"
		if got := st.Buffer.String(); got != want2 {
			t.Fatalf("step2:\ngot:  %q\nwant: %q", got, want2)
		}

		// Third tap unchecks all tasks.
		applyFormatStep(t, st, formatChecklist)
		want3 := "- [ ] Hội An\n\n* [ ] Bánh mì\n- [ ] 朝の散歩\n- [ ] Xong"
		if got := st.Buffer.String(); got != want3 {
			t.Fatalf("step3:\ngot:  %q\nwant: %q", got, want3)
		}

		// Undo steps back atomically.
		st.Run(editor.Undo)
		if got := st.Buffer.String(); got != want2 {
			t.Fatalf("undo to step2: %q", got)
		}
		st.Run(editor.Undo)
		if got := st.Buffer.String(); got != want1 {
			t.Fatalf("undo to step1: %q", got)
		}
		st.Run(editor.Undo)
		if got := st.Buffer.String(); got != src {
			t.Fatalf("undo to original: %q", got)
		}
	})

	t.Run("heading quote indent outdent", func(t *testing.T) {
		st := newEditor("Tiêu đề\nDòng hai")
		st.Select(0, len("Tiêu đề\n")) // trailing newline should affect only line 0
		applyFormatStep(t, st, formatHeading)
		if got, want := st.Buffer.String(), "# Tiêu đề\nDòng hai"; got != want {
			t.Fatalf("h1 = %q, want %q", got, want)
		}
		applyFormatStep(t, st, formatHeading)
		if got, want := st.Buffer.String(), "## Tiêu đề\nDòng hai"; got != want {
			t.Fatalf("h2 = %q, want %q", got, want)
		}
		applyFormatStep(t, st, formatHeading)
		if got, want := st.Buffer.String(), "### Tiêu đề\nDòng hai"; got != want {
			t.Fatalf("h3 = %q, want %q", got, want)
		}
		applyFormatStep(t, st, formatHeading)
		if got, want := st.Buffer.String(), "Tiêu đề\nDòng hai"; got != want {
			t.Fatalf("plain = %q, want %q", got, want)
		}

		st.Select(0, st.Buffer.Len())
		applyFormatStep(t, st, formatQuote)
		if got, want := st.Buffer.String(), "> Tiêu đề\n> Dòng hai"; got != want {
			t.Fatalf("quote = %q, want %q", got, want)
		}
		applyFormatStep(t, st, formatQuote)
		if got, want := st.Buffer.String(), "Tiêu đề\nDòng hai"; got != want {
			t.Fatalf("unquote = %q, want %q", got, want)
		}

		applyFormatStep(t, st, formatIndent)
		if got, want := st.Buffer.String(), "  Tiêu đề\n  Dòng hai"; got != want {
			t.Fatalf("indent = %q, want %q", got, want)
		}
		applyFormatStep(t, st, formatOutdent)
		if got, want := st.Buffer.String(), "Tiêu đề\nDòng hai"; got != want {
			t.Fatalf("outdent = %q, want %q", got, want)
		}
	})

	t.Run("findMarkdownTasks ignores code fences and links", func(t *testing.T) {
		src := "- [ ] First\n```md\n- [ ] Not a task\n```\n  * [X] Nested 朝の散歩\n- [x](https://example.com)\n+ [ ] "
		tasks := findMarkdownTasks(src)
		if len(tasks) != 3 {
			t.Fatalf("found %d tasks: %+v", len(tasks), tasks)
		}
		if tasks[0].line != 0 || tasks[0].checked || tasks[0].text != "First" {
			t.Fatalf("task0: %+v", tasks[0])
		}
		if tasks[1].line != 4 || !tasks[1].checked || tasks[1].text != "Nested 朝の散歩" {
			t.Fatalf("task1: %+v", tasks[1])
		}
		if tasks[2].line != 6 || tasks[2].checked || tasks[2].text != "" {
			t.Fatalf("task2: %+v", tasks[2])
		}
	})
}

func TestMobileMarkdownToolbarAndChecklistsUI(t *testing.T) {
	a := newMobileApp()
	tt, click := mobileTest(t, a, 390, 740)

	click("New note")
	d := a.active.Peek()
	if d == nil || !tt.Focused("Note text") {
		t.Fatalf("editor not focused on new note")
	}

	// Formatting toolbar appears above keyboard while editing.
	if _, ok := tt.Find("Markdown formatting"); !ok {
		t.Fatalf("missing Markdown formatting toolbar: %q", tt.Texts())
	}

	// Create checklist item, type Unicode text, press Enter to continue, exit on empty Enter.
	click("Checklist")
	if !tt.Focused("Note text") {
		t.Fatal("Checklist stole focus from editor")
	}
	tt.Type("Cà phê Hội An")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Type("朝の散歩")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Key(0, ui.KeyEnter) // exits empty checklist item
	tt.Frame()
	wantTasks := "- [ ] Cà phê Hội An\n- [ ] 朝の散歩\n"
	if d.Text != wantTasks {
		t.Fatalf("checklist typing = %q, want %q", d.Text, wantTasks)
	}

	// Tap interactive checkbox while editing: toggles without losing focus.
	click("Task: Cà phê Hội An")
	if !tt.Focused("Note text") {
		t.Fatal("tapping checkbox while editing stole focus")
	}
	if !strings.HasPrefix(d.Text, "- [x] Cà phê Hội An\n") {
		t.Fatalf("checkbox did not check: %q", d.Text)
	}
	if !tt.Checked("Task: Cà phê Hội An") {
		t.Fatal("checkbox accessibility state not checked")
	}

	// Undo/Redo work on interactive checkbox toggle.
	click("Undo")
	if !strings.HasPrefix(d.Text, "- [ ] Cà phê Hội An\n") {
		t.Fatalf("undo checkbox failed: %q", d.Text)
	}
	click("Redo")
	if !strings.HasPrefix(d.Text, "- [x] Cà phê Hội An\n") {
		t.Fatalf("redo checkbox failed: %q", d.Text)
	}

	// Done button still works even with checked tasks visible (no label collision).
	click("Done")
	if tt.Focused("Note text") {
		t.Fatal("Done did not dismiss editing focus")
	}
	if _, ok := tt.Find("Markdown formatting"); ok {
		t.Fatal("Markdown toolbar remained visible in reading mode")
	}

	// Reading mode: tapping interactive checkbox toggles task WITHOUT raising keyboard.
	click("Task: 朝の散歩")
	if tt.Focused("Note text") {
		t.Fatal("tapping checkbox in reading mode raised keyboard")
	}
	wantBoth := "- [x] Cà phê Hội An\n- [x] 朝の散歩\n"
	if d.Text != wantBoth {
		t.Fatalf("reading toggle = %q, want %q", d.Text, wantBoth)
	}
	if !tt.Checked("Task: 朝の散歩") {
		t.Fatal("second checkbox not marked checked")
	}

	// Paper mode temporarily hides interactive checkboxes and restores them on exit.
	click("Paper")
	if _, ok := tt.Find("Task: 朝の散歩"); ok {
		t.Fatal("Paper mode kept Markdown task checkboxes")
	}
	click("Paper")
	if _, ok := tt.Find("Task: 朝の散歩"); !ok {
		t.Fatal("exiting Paper mode did not restore task checkboxes")
	}

	assertCleanReactive(t, tt)
}

func TestMobileFormat320KeyboardLargeFonts(t *testing.T) {
	a := mobileSample()
	tt, click := mobileTest(t, a, 320, 568)
	tt.SetDark(true)
	tt.SetPreferences(ui.Preferences{TextScale: 2, ReduceMotion: true})
	tt.Frame()

	click("New note")
	// Simulate soft keyboard taking 240pt from bottom of 568pt screen (328pt visible height).
	tt.SetInsets(0, 0, 240, 0)
	tt.Frame()
	tt.Frame()

	const visibleH = 568 - 240
	edRect, ok := tt.Find("Note text")
	if !ok || edRect.H < 100 {
		t.Fatalf("editor too cramped at 320pt with keyboard & 2x font: %+v", edRect)
	}

	// Primary Markdown tools and all editing actions must fit cleanly at 320pt >= 48x48.
	primary := []string{"Checklist", "Heading", "Bold", "Italic", "Bullet list", "Code", "Undo", "Redo", "Find", "Done"}
	for _, label := range primary {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("%q not found at 320pt large type", label)
		}
		if r.X < 0 || r.X+r.W > 320 || r.Y < 0 || r.Y+r.H > visibleH || r.W < 48 || r.H < 48 {
			t.Errorf("%q unusable at 320pt with keyboard & 2x font: %+v (visibleH=%d)", label, r, visibleH)
		}
	}

	// Scroll the formatting strip horizontally to reach Quote, Indent, Outdent.
	barRect, ok := tt.Find("Markdown formatting")
	if !ok {
		t.Fatal("Markdown formatting toolbar missing")
	}
	tt.Type("Hội An")
	tt.Frame()
	tt.Scroll(barRect.Center(), 260, 0)
	tt.Frame()
	tt.Frame()
	click("Quote")
	d := a.active.Peek()
	if d.Text != "> Hội An" {
		t.Fatalf("scrolled Quote button failed: %q", d.Text)
	}

	// Find still opens cleanly at 320pt + keyboard + large fonts and restores toolbar on close.
	click("Find")
	if _, ok := tt.Find("Find in note"); !ok {
		t.Fatal("Find bar did not open")
	}
	if _, ok := tt.Find("Markdown formatting"); ok {
		t.Fatal("Markdown toolbar stayed visible during Find")
	}
	click("Close Find")
	if !tt.Focused("Note text") {
		t.Fatal("closing Find did not restore editor focus")
	}
	if _, ok := tt.Find("Markdown formatting"); !ok {
		t.Fatal("closing Find did not restore Markdown toolbar")
	}

	// Done dismisses keyboard and returns reading actions.
	click("Done")
	if tt.Focused("Note text") {
		t.Fatal("Done left editor focused")
	}

	assertCleanReactive(t, tt)
}

func TestMobileFormatAutosaveAndMarkdownPreview(t *testing.T) {
	dir := t.TempDir()
	a := newMobileApp()
	a.store = &mobileStore{dir: dir}
	tt, click := mobileTest(t, a, 390, 700)

	posted := make(chan func(), 8)
	a.post = func(fn func()) { posted <- fn }
	drainSave := func() {
		t.Helper()
		select {
		case fn := <-posted:
			fn()
			tt.Frame()
		case <-time.After(5 * time.Second):
			t.Fatal("autosave did not complete")
		}
	}

	// Import Markdown note with tasks on line 0 and inside a code fence.
	src := "- [ ] Buy milk\n\n# Plan\n\n- [ ] Walk in Hội An\n\n```md\n- [ ] fenced\n```"
	a.importCopy("tasks.md", textfile.File{Text: src, Encoding: "utf-8", EOL: "lf"})
	tt.Frame()
	tt.Frame()
	drainSave() // checkpoint from import

	d := a.active.Peek()
	if !d.editor.liveOn() {
		t.Fatal("Markdown preview should be enabled for .md")
	}

	// Line 0 task is interactive immediately in reading mode even though caret starts at 0.
	click("Task: Buy milk")
	if tt.Focused("Note text") {
		t.Fatal("reading checkbox click raised keyboard")
	}
	if _, ok := tt.Find("Task: fenced"); ok {
		t.Fatal("code fence line turned into interactive checkbox")
	}

	// Autosave persists the checkbox toggle.
	tt.Advance(time.Second)
	drainSave()
	if a.saved.Peek() != "Saved on device" {
		t.Fatalf("saved status = %q", a.saved.Peek())
	}

	// Focus editor, format Heading on selection, verify autosave persists both edits.
	click("Note text")
	d.editor.code.Select(strings.Index(d.Text, "Hội An"), strings.Index(d.Text, "Hội An")+len("Hội An"))
	d.editor.code.Refresh()
	tt.Frame()
	click("Bold")
	tt.Advance(time.Second)
	drainSave()

	data, err := (&mobileStore{dir: dir}).load()
	if err != nil {
		t.Fatalf("load saved notes from %s: %v", filepath.Base(dir), err)
	}
	b := newMobileApp()
	b.restore(data)
	restored := b.active.Peek()
	want := "- [x] Buy milk\n\n# Plan\n\n- [ ] Walk in **Hội An**\n\n```md\n- [ ] fenced\n```"
	if restored == nil || restored.Text != want {
		t.Fatalf("restored:\ngot:  %q\nwant: %q", restored.Text, want)
	}

	assertCleanReactive(t, tt)
}

func TestMobileFormatMultilineUITouchAndLifecycle(t *testing.T) {
	a := mobileSample()
	tt, click := mobileTest(t, a, 320, 480)

	// Open an existing note, focus it, select multiline Unicode text, format via toolbar & undo/redo.
	click("Groceries")
	d := a.active.Peek()
	click("Note text")
	tt.SetInsets(0, 0, 180, 0)
	tt.Frame()

	// Verify touch tap (FingerDown/FingerUp) works on toolbar Checklist button for multiline selection.
	d.editor.code.Buffer.Set("Phở bò 🍜\n\n朝の散歩")
	d.editor.code.Select(0, d.editor.code.Buffer.Len())
	d.editor.code.Refresh()
	tt.Frame()
	tt.Frame()

	r, ok := tt.Find("Checklist")
	if !ok || r.W < 48 || r.H < 48 || r.X < 0 || r.X+r.W > 320 || r.Y+r.H > 300 {
		t.Fatalf("Checklist button rect invalid at 320x480 with keyboard: %+v", r)
	}
	tt.FingerDown(r.Center())
	tt.FingerUp(r.Center())
	tt.Frame()
	tt.Frame()
	wantCreated := "- [ ] Phở bò 🍜\n\n- [ ] 朝の散歩"
	if d.Text != wantCreated {
		t.Fatalf("multiline touch create = %q, want %q", d.Text, wantCreated)
	}

	// Second tap toggles both tasks checked.
	click("Checklist")
	wantChecked := "- [x] Phở bò 🍜\n\n- [x] 朝の散歩"
	if d.Text != wantChecked {
		t.Fatalf("multiline toggle checked = %q, want %q", d.Text, wantChecked)
	}

	// Single Undo reverts both tasks back to unchecked.
	click("Undo")
	if d.Text != wantCreated {
		t.Fatalf("undo multiline toggle = %q, want %q", d.Text, wantCreated)
	}
	click("Redo")
	if d.Text != wantChecked {
		t.Fatalf("redo multiline toggle = %q, want %q", d.Text, wantChecked)
	}

	// While the multiline selection actively covers line 2's marker, raw syntax stays editable;
	// collapsing the selection restores the interactive checkbox for line 2 immediately.
	d.editor.code.Select(d.editor.code.Buffer.Len(), d.editor.code.Buffer.Len())
	d.editor.code.Refresh()
	tt.Frame()
	tt.Frame()

	// Touch tap on an interactive checkbox toggles it while preserving focus.
	cbRect, ok := tt.Find("Task: 朝の散歩")
	if !ok {
		t.Fatalf("interactive checkbox missing for Unicode task: %q", tt.Texts())
	}
	tt.FingerDown(cbRect.Center())
	tt.FingerUp(cbRect.Center())
	tt.Frame()
	tt.Frame()
	wantMixed := "- [x] Phở bò 🍜\n\n- [ ] 朝の散歩"
	if d.Text != wantMixed {
		t.Fatalf("touch checkbox toggle = %q, want %q", d.Text, wantMixed)
	}
	if !tt.Focused("Note text") {
		t.Fatal("touch checkbox toggle lost editor focus")
	}

	// Switch away to Notes and back across extra frames (toolbar/checklists unmount and remount cleanly).
	click("Done")
	tt.SetInsets(0, 0, 0, 0)
	tt.Frame()
	click("Back to Notes")
	tt.Frame()
	tt.Frame()
	click("Groceries")
	tt.Frame()
	tt.Frame()
	if !tt.Checked("Task: Phở bò 🍜") || tt.Checked("Task: 朝の散歩") {
		t.Fatalf("checkbox states wrong after remount: checked1=%v checked2=%v",
			tt.Checked("Task: Phở bò 🍜"), tt.Checked("Task: 朝の散歩"))
	}
	if !d.editor.code.Buffer.CanUndo() {
		t.Fatal("undo history lost across navigation")
	}

	assertCleanReactive(t, tt)
}

func TestMobileFormatOverlapBinarySearchAndLargeFileCap(t *testing.T) {
	tasks := []markdownTask{
		{line: 0, markerStart: 0, markerEnd: 5},
		{line: 1, markerStart: 10, markerEnd: 15},
		{line: 2, markerStart: 20, markerEnd: 25},
	}
	cases := []struct {
		start, end int
		want       bool
	}{
		{0, 0, false},
		{5, 10, false},
		{15, 20, false},
		{25, 30, false},
		{0, 1, true},
		{4, 6, true},
		{9, 11, true},
		{12, 13, true},
		{14, 16, true},
		{18, 22, true},
		{0, 30, true},
	}
	for _, tc := range cases {
		if got := overlapsAnyTask(tasks, tc.start, tc.end); got != tc.want {
			t.Errorf("overlapsAnyTask([%d,%d)) = %v, want %v", tc.start, tc.end, got, tc.want)
		}
	}
	if overlapsAnyTask(nil, 0, 5) {
		t.Error("nil tasks should not overlap")
	}

	// Task scan cap stops cleanly at limit.
	many := strings.Repeat("- [ ] item\n", mobileMaxLiveTasks+50)
	capped := findMarkdownTasksCapped(many, mobileMaxLiveTasks)
	if len(capped) != mobileMaxLiveTasks {
		t.Fatalf("capped tasks = %d, want %d", len(capped), mobileMaxLiveTasks)
	}

	// Huge files (> mobileLiveMaxBytes) bypass live Markdown rendering and restore when shrunk.
	a := newMobileApp()
	huge := "# Huge\n\n- [ ] task\n" + strings.Repeat("a", mobileLiveMaxBytes)
	a.importCopy("huge.md", textfile.File{Text: huge, Encoding: "utf-8", EOL: "lf"})
	tt, _ := mobileTest(t, a, 390, 700)
	d := a.active.Peek()
	if len(d.editor.code.Replacements()) != 0 || len(d.editor.code.LineStyles()) != 0 {
		t.Fatalf("huge file was not capped: repls=%d styles=%d", len(d.editor.code.Replacements()), len(d.editor.code.LineStyles()))
	}

	// Shrinking below the cap restores live preview and interactive task checkboxes.
	d.editor.code.Buffer.Set("# Small\n\n- [ ] task")
	d.editor.code.Refresh()
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("Task: task"); !ok {
		t.Fatal("interactive task checkbox did not restore after shrinking below cap")
	}
	if len(d.editor.code.LineStyles()) == 0 {
		t.Fatal("heading live preview did not restore after shrinking below cap")
	}

	assertCleanReactive(t, tt)
}

func TestMobileFormatAllToolbarButtonsUndoable(t *testing.T) {
	a := newMobileApp()
	tt, click := mobileTest(t, a, 600, 700)
	click("New note")
	d := a.active.Peek()

	// Exercise every toolbar button and verify each edit is cleanly undoable.
	steps := []struct {
		init   string
		selLo  int
		selHi  int
		button string
		want   string
	}{
		{"Hội An", 0, len("Hội An"), "Bold", "**Hội An**"},
		{"Hội An", 0, len("Hội An"), "Italic", "*Hội An*"},
		{"Hội An", 0, len("Hội An"), "Code", "`Hội An`"},
		{"Hội An", 0, len("Hội An"), "Strikethrough", "~~Hội An~~"},
		{"Hội An", 0, len("Hội An"), "Link", "[Hội An](url)"},
		{"Title", 0, 0, "Heading", "# Title"},
		{"Item", 0, 0, "Bullet list", "- Item"},
		{"Thought", 0, 0, "Quote", "> Thought"},
		{"Sub", 0, 0, "Indent", "  Sub"},
		{"  Sub", 0, 0, "Outdent", "Sub"},
		{"Task", 0, 0, "Checklist", "- [ ] Task"},
	}
	for _, tc := range steps {
		d.editor.code.Buffer.Reset(tc.init)
		d.editor.code.Select(tc.selLo, tc.selHi)
		d.editor.code.Refresh()
		tt.Frame()

		click(tc.button)
		if got := d.editor.code.Buffer.String(); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.button, got, tc.want)
		}
		if !tt.Focused("Note text") {
			t.Fatalf("%s stole editor focus", tc.button)
		}
		click("Undo")
		if got := d.editor.code.Buffer.String(); got != tc.init {
			t.Fatalf("%s Undo: got %q, want %q", tc.button, got, tc.init)
		}
		click("Redo")
		if got := d.editor.code.Buffer.String(); got != tc.want {
			t.Fatalf("%s Redo: got %q, want %q", tc.button, got, tc.want)
		}
	}

	assertCleanReactive(t, tt)
}

func assertCleanReactive(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("owned writes: %v", w)
	}
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Errorf("static effects: %v", s)
	}
}
