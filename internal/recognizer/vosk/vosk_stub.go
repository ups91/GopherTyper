//go:build !vosk || !cgo

package vosk

import (
	"context"
	"github.com/ups91/GopherTyper/internal/recognizer"
)

// Config сохраняет тот же формат настроек, что и нативная сборка Vosk.
type Config struct {
	ModelPath  string
	SampleRate float64
}

// Recognizer — тип совместимости для сборки, в которой нативный Vosk отключён.
type Recognizer struct{}

// New reports that the Vosk backend is disabled in this build.
func New(Config) (*Recognizer, error) {
	return nil, recognizer.ErrProviderUnavailable
}

// Recognize returns closed channels because the backend is disabled in this build.
func (*Recognizer) Recognize(context.Context, <-chan []byte) (<-chan recognizer.Event, <-chan error) {
	events := make(chan recognizer.Event)
	errs := make(chan error)
	close(events)
	close(errs)
	return events, errs
}

// Close ничего не делает в стаб-реализации.
func (*Recognizer) Close() error { return nil }
