package typewriter

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestStdoutWritesFinalTextAndNewline(t *testing.T) {
	var out bytes.Buffer
	writer := NewStdout(&out)
	if err := writer.TypeText(context.Background(), "hello, world"); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "hello, world\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
}

func TestStdoutReturnsWriterErrors(t *testing.T) {
	want := errors.New("write failed")
	err := NewStdout(failingWriter{err: want}).TypeText(context.Background(), "hello")
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want wrapped writer error", err)
	}
}

func TestStdoutHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	if err := NewStdout(&out).TypeText(ctx, "hello"); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context cancellation", err)
	}
	if out.Len() != 0 {
		t.Fatalf("wrote %q after cancellation", out.String())
	}
}

func TestDiscardIsExplicitNoop(t *testing.T) {
	if err := (Discard{}).TypeText(context.Background(), "ignored"); err != nil {
		t.Fatal(err)
	}
}

func TestNewRejectsUnknownImplementation(t *testing.T) {
	_, err := New("unknown")
	if err == nil || !strings.Contains(err.Error(), "unknown typewriter") {
		t.Fatalf("unexpected error: %v", err)
	}
}
