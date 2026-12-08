package app

import (
	"strings"
	"testing"
)

func TestAboutMessage(t *testing.T) {
	title, msg, detail := aboutMessage("0.1.0")
	if title != "About NotepadGo" || msg != "NotepadGo 0.1.0" || !strings.Contains(detail, "culuagrok/NotepadGo") {
		t.Errorf("%q, %q, %q", title, msg, detail)
	}
}
