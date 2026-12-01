//go:build linux && typer

package typewriter

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// ActiveWindow types text into the focused X11 window using xdotool.
type ActiveWindow struct {
	xdotool string
}

func newActive() (Typewriter, error) {
	path, err := exec.LookPath("xdotool")
	if err != nil {
		return nil, fmt.Errorf("%w: install xdotool for X11 typing: %v", ErrUnavailable, err)
	}
	return &ActiveWindow{xdotool: path}, nil
}

// TypeText uses an argument list rather than a shell so text is passed literally.
func (t *ActiveWindow) TypeText(ctx context.Context, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if text == "" {
		return nil
	}
	cmd := exec.CommandContext(ctx, t.xdotool, "type", "--clearmodifiers", "--delay", "0", "--", text)
	output, err := cmd.CombinedOutput()
	if err != nil {
		if detail := strings.TrimSpace(string(output)); detail != "" {
			return fmt.Errorf("type text with xdotool: %w: %s", err, detail)
		}
		return fmt.Errorf("type text with xdotool: %w", err)
	}
	return nil
}
