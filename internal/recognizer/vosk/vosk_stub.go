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

// Metadata describes the unavailable compatibility provider.
func (*Recognizer) Metadata() recognizer.ProviderMetadata {
	return recognizer.ProviderMetadata{ID: "vosk", Name: "Vosk", Offline: true}
}

// Capabilities reports no usable native capabilities while Vosk is disabled.
func (*Recognizer) Capabilities() recognizer.Capabilities { return recognizer.Capabilities{} }

// Start reports that Vosk cannot be started in this build.
func (*Recognizer) Start(context.Context, recognizer.RecognitionConfig, <-chan []byte) (recognizer.Session, error) {
	return nil, recognizer.ErrProviderUnavailable
}

// Close ничего не делает в стаб-реализации.
func (*Recognizer) Close() error { return nil }
