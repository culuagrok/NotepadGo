package app

import (
	"strings"
	"testing"
)

func TestAboutMessage(t *testing.T) {
	if want := map[bool]string{false: "NotepadGo", true: "NotepadGo Test"}[testBuild]; appName != want {
		t.Errorf("appName = %q, want %q", appName, want)
	}
	title, msg, detail := aboutMessage("0.1.0")
	if title != "About "+appName || msg != appName+" 0.1.0" || !strings.Contains(detail, "culuagrok/NotepadGo") {
		t.Errorf("%q, %q, %q", title, msg, detail)
	}
}
