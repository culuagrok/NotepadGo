//go:build !windows

package latex

import (
	"context"
	"errors"
)

// raTeX is on Windows only in this trial.
type raTeX struct{}

func (*raTeX) render(context.Context, string, bool) (Math, error) {
	return Math{}, errors.New("latex: RaTeX is not built for this system")
}

func (*raTeX) unload() {}
