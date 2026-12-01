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

type session struct {
	events chan recognizer.Event
	errors chan error
	cancel context.CancelFunc
	once   sync.Once
}

func (s *session) Events() <-chan recognizer.Event { return s.events }
func (s *session) Errors() <-chan error            { return s.errors }
func (s *session) Close() error {
	s.once.Do(s.cancel)
	return nil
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

// Metadata возвращает описание локального offline-провайдера Whisper.
func (*Recognizer) Metadata() recognizer.ProviderMetadata {
	return recognizer.ProviderMetadata{
		ID: "whisper", Name: "Whisper",
		Description: "Local window-based speech recognition",
		Streaming:   false, Offline: true,
	}
}

// Capabilities описывает фиксированный PCM16 формат и оконный режим Whisper.
func (*Recognizer) Capabilities() recognizer.Capabilities {
	return recognizer.Capabilities{
		Formats: []recognizer.AudioFormat{{
			Encoding: recognizer.EncodingPCM16LE, SampleRate: 16000, Channels: 1,
		}},
		PartialResults: true, ContinuousInput: false,
	}
}

// Start собирает PCM в окна и запускает отдельную сессию загруженного Whisper.
func (r *Recognizer) Start(ctx context.Context, cfg recognizer.RecognitionConfig, pcm <-chan []byte) (recognizer.Session, error) {
	if cfg.Format.Encoding != 0 && cfg.Format.Encoding != recognizer.EncodingPCM16LE {
		return nil, fmt.Errorf("unsupported Whisper audio encoding: %d", cfg.Format.Encoding)
	}
	if cfg.Format.SampleRate != 0 && cfg.Format.SampleRate != 16000 {
		return nil, fmt.Errorf("unsupported Whisper sample rate: %d", cfg.Format.SampleRate)
	}
	if cfg.Format.Channels != 0 && cfg.Format.Channels != 1 {
		return nil, fmt.Errorf("unsupported Whisper channel count: %d", cfg.Format.Channels)
	}
	events, errs := make(chan recognizer.Event), make(chan error, 1)
	child, cancel := context.WithCancel(ctx)
	s := &session{events: events, errors: errs, cancel: cancel}
	go func() {
		defer close(events)
		defer close(errs)
		var window []byte
		sequence := uint64(0)
		for {
			select {
			case <-child.Done():
				return
			case chunk, ok := <-pcm:
				if !ok {
					if len(window) > 0 {
						r.runWindow(child, window, events, errs, &sequence)
					}
					return
				}
				window = append(window, chunk...)
				for len(window) >= r.cfg.WindowBytes {
					current := append([]byte(nil), window[:r.cfg.WindowBytes]...)
					window = append(window[:0], window[r.cfg.WindowBytes:]...)
					if !r.runWindow(child, current, events, errs, &sequence) {
						return
					}
				}
			}
		}
	}()
	return s, nil
}

func (r *Recognizer) runWindow(ctx context.Context, pcm []byte, events chan<- recognizer.Event, errs chan<- error, sequence *uint64) bool {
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
	*sequence = *sequence + 1
	if !send(ctx, events, recognizer.Event{
		Kind: recognizer.PartialResult, Text: text, Sequence: *sequence, UtteranceID: 1,
	}) {
		return false
	}
	return send(ctx, events, recognizer.Event{
		Kind: recognizer.FinalResult, Text: text, Sequence: *sequence, UtteranceID: 1,
	})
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
