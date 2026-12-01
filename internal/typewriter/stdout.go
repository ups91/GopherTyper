package typewriter

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"
)

// Stdout writes each final result as one line.
type Stdout struct {
	writer io.Writer
	mu     sync.Mutex
}

// NewStdout creates a synchronized stdout writer, defaulting to os.Stdout.
func NewStdout(writer io.Writer) *Stdout {
	if writer == nil {
		writer = os.Stdout
	}
	return &Stdout{writer: writer}
}

// TypeText writes text and a newline, returning any output error to the caller.
func (s *Stdout) TypeText(ctx context.Context, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(s.writer, text); err != nil {
		return fmt.Errorf("write recognized text to stdout: %w", err)
	}
	return nil
}
