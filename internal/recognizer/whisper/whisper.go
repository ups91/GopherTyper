package whisper

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"

	"github.com/ups91/GopherTyper/internal/recognizer"
)

// Config задаёт модель, язык и размер сегмента PCM.
type Config struct {
	ModelPath   string
	Language    string
	WindowBytes int // 16 kHz mono PCM16; defaults to 4 seconds
}

type model interface {
	Transcribe([]float32) (string, error)
	Close() error
}

// Recognizer держит загруженную модель до Close и передаёт ей PCM-фрагменты напрямую.
type Recognizer struct {
	cfg    Config
	model  model
	mu     sync.Mutex
	closed bool
}

// New загружает модель whisper.cpp один раз и задаёт размер окна
// (по умолчанию 4 секунды PCM16 16 кГц моно).
func New(cfg Config) (*Recognizer, error) {
	if cfg.ModelPath == "" {
		return nil, errors.New("Whisper model path is required")
	}
	engine, err := newModel(cfg)
	if err != nil {
		return nil, err
	}
	return newRecognizer(cfg, engine), nil
}

func newRecognizer(cfg Config, engine model) *Recognizer {
	if cfg.WindowBytes <= 0 {
		cfg.WindowBytes = 16000 * 2 * 4
	}
	if cfg.WindowBytes%2 != 0 {
		cfg.WindowBytes++
	}
	return &Recognizer{cfg: cfg, model: engine}
}

// Recognize собирает PCM в окна и распознаёт каждое через загруженную модель.
func (r *Recognizer) Recognize(ctx context.Context, pcm <-chan []byte) (<-chan recognizer.Event, <-chan error) {
	events, errs := make(chan recognizer.Event), make(chan error, 1)
	go func() {
		defer close(events)
		defer close(errs)
		var window []byte
		for {
			select {
			case <-ctx.Done():
				return
			case chunk, ok := <-pcm:
				if !ok {
					if len(window) > 0 {
						r.runWindow(ctx, window, events, errs)
					}
					return
				}
				window = append(window, chunk...)
				for len(window) >= r.cfg.WindowBytes {
					current := append([]byte(nil), window[:r.cfg.WindowBytes]...)
					window = append(window[:0], window[r.cfg.WindowBytes:]...)
					if !r.runWindow(ctx, current, events, errs) {
						return
					}
				}
			}
		}
	}()
	return events, errs
}

func (r *Recognizer) runWindow(ctx context.Context, pcm []byte, events chan<- recognizer.Event, errs chan<- error) bool {
	if len(pcm)%2 != 0 {
		reportError(ctx, errs, errors.New("Whisper input contains an incomplete PCM16 sample"))
		return true
	}

	samples := pcmToFloat32(pcm)
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		reportError(ctx, errs, errors.New("Whisper recognizer is closed"))
		return false
	}
	text, err := r.model.Transcribe(samples)
	r.mu.Unlock()
	if err != nil {
		reportError(ctx, errs, fmt.Errorf("transcribe with whisper.cpp: %w", err))
		return false
	}
	if text == "" {
		return true
	}
	if !send(ctx, events, recognizer.Event{Kind: recognizer.PartialResult, Text: text}) {
		return false
	}
	return send(ctx, events, recognizer.Event{Kind: recognizer.FinalResult, Text: text})
}

// Close освобождает нативную модель.
func (r *Recognizer) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	return r.model.Close()
}

func pcmToFloat32(pcm []byte) []float32 {
	samples := make([]float32, len(pcm)/2)
	for i := range samples {
		sample := int16(binary.LittleEndian.Uint16(pcm[i*2:]))
		samples[i] = float32(sample) / 32768
	}
	return samples
}

func reportError(ctx context.Context, errs chan<- error, err error) {
	select {
	case errs <- err:
	case <-ctx.Done():
	}
}

func send(ctx context.Context, out chan<- recognizer.Event, event recognizer.Event) bool {
	select {
	case out <- event:
		return true
	case <-ctx.Done():
		return false
	}
}
