//go:build !typer || (!windows && !linux)

package typewriter

import (
	"context"
	"fmt"
)

// ActiveWindow is an unavailable active-window typewriter on this build.
type ActiveWindow struct{}

func newActive() (Typewriter, error) {
	return nil, fmt.Errorf("%w: rebuild with the typer tag on Windows or Linux", ErrUnavailable)
}

// TypeText reports that this build cannot send text to an active window.
func (ActiveWindow) TypeText(context.Context, string) error { return ErrUnavailable }
