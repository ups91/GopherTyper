package typewriter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Typewriter delivers final recognized text to its configured destination.
type Typewriter interface {
	TypeText(context.Context, string) error
}

// ErrUnavailable reports that active-window typing is unsupported or unconfigured.
var ErrUnavailable = errors.New("active-window typewriter unavailable")

// New creates the selected text output implementation.
func New(name string) (Typewriter, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "discard":
		return Discard{}, nil
	case "stdout":
		return NewStdout(os.Stdout), nil
	case "active":
		return newActive()
	default:
		return nil, fmt.Errorf("unknown typewriter %q; expected active, stdout, or discard", name)
	}
}

// Discard is an explicit no-op output implementation.
type Discard struct{}

// TypeText intentionally ignores text while still honoring cancellation.
func (Discard) TypeText(ctx context.Context, _ string) error {
	return ctx.Err()
}
