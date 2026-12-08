package mermaid

import (
	"context"
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	svg, err := Render(context.Background(), "flowchart LR\n  A[Start] --> B{Done?}\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<svg", "Start", "Done?", "prefers-color-scheme: dark"} {
		if !strings.Contains(svg, want) {
			t.Errorf("the SVG lacks %q", want)
		}
	}
}

func TestRenderError(t *testing.T) {
	_, err := Render(context.Background(), "flowchart LR\n  A -->\n  ]]]")
	if err == nil || strings.Contains(err.Error(), "at ") && strings.Contains(err.Error(), ".js") {
		t.Fatalf("err = %v, want Pele's message", err)
	}
	// The engine still draws after an error.
	if _, err := Render(context.Background(), "flowchart TD\n  A --> B\n"); err != nil {
		t.Fatal(err)
	}
}

func TestRenderCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Render(ctx, "flowchart TD\n  A --> B\n"); err == nil {
		t.Fatal("a canceled render drew")
	}
}
