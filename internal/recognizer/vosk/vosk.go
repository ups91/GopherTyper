//go:build vosk && cgo

package vosk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"

	voskapi "github.com/alphacep/vosk-api/go"
	"github.com/ups91/GopherTyper/internal/recognizer"
)

// Config задаёт каталог модели Vosk и частоту PCM, передаваемую распознавателю.
type Config struct {
	ModelPath  string
	SampleRate float64
}

// Recognizer владеет нативной моделью Vosk и обрабатывает PCM-чанки потоково.
type Recognizer struct {
	mu     sync.Mutex
	model  *voskapi.VoskModel
	rec    *voskapi.VoskRecognizer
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

// New создаёт распознаватель Vosk, проверяя наличие и корректность пути к модели,
// а также инициализируя нативную библиотеку и распознаватель.
func New(cfg Config) (*Recognizer, error) {
	if cfg.ModelPath == "" {
		return nil, errors.New("Vosk model path is required")
	}
	info, err := os.Stat(cfg.ModelPath)
	if err != nil {
		return nil, fmt.Errorf("inspect Vosk model %q: %w", cfg.ModelPath, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("Vosk model path %q is not a directory", cfg.ModelPath)
	}
	if cfg.SampleRate <= 0 {
		cfg.SampleRate = 16000
	}
	model, err := voskapi.NewModel(cfg.ModelPath)
	if err != nil {
		return nil, fmt.Errorf("load Vosk model: %w", err)
	}
	rec, err := voskapi.NewRecognizer(model, cfg.SampleRate)
	if err != nil {
		model.Free()
		return nil, fmt.Errorf("create Vosk recognizer: %w", err)
	}
	return &Recognizer{model: model, rec: rec}, nil
}

// Metadata возвращает описание локального streaming-провайдера Vosk.
func (*Recognizer) Metadata() recognizer.ProviderMetadata {
	return recognizer.ProviderMetadata{
		ID: "vosk", Name: "Vosk", Description: "Local streaming speech recognition",
		Streaming: true, Offline: true,
	}
}

// Capabilities описывает поддерживаемый PCM формат и возможности результатов Vosk.
func (*Recognizer) Capabilities() recognizer.Capabilities {
	return recognizer.Capabilities{
		Formats: []recognizer.AudioFormat{{
			Encoding: recognizer.EncodingPCM16LE, SampleRate: 16000, Channels: 1,
		}},
		PartialResults: true, ContinuousInput: true, EndOfUtterance: true,
	}
}

// Start запускает отдельную сессию распознавания с заданным форматом и языком.
func (r *Recognizer) Start(ctx context.Context, cfg recognizer.RecognitionConfig, pcm <-chan []byte) (recognizer.Session, error) {
	if cfg.Format.Encoding != 0 && cfg.Format.Encoding != recognizer.EncodingPCM16LE {
		return nil, fmt.Errorf("unsupported Vosk audio encoding: %d", cfg.Format.Encoding)
	}
	if cfg.Format.SampleRate != 0 && cfg.Format.SampleRate != 16000 {
		return nil, fmt.Errorf("unsupported Vosk sample rate: %d", cfg.Format.SampleRate)
	}
	if cfg.Format.Channels != 0 && cfg.Format.Channels != 1 {
		return nil, fmt.Errorf("unsupported Vosk channel count: %d", cfg.Format.Channels)
	}
	events, errs := make(chan recognizer.Event), make(chan error, 1)
	child, cancel := context.WithCancel(ctx)
	s := &session{events: events, errors: errs, cancel: cancel}
	go func() {
		defer close(events)
		defer close(errs)
		sequence := uint64(0)
		for {
			select {
			case <-child.Done():
				return
			case chunk, ok := <-pcm:
				if !ok {
					r.mu.Lock()
					text := parseText(r.rec.FinalResult())
					r.mu.Unlock()
					sendEvent(child, events, recognizer.Event{
						Kind: recognizer.FinalResult, Text: text, Sequence: sequence,
						UtteranceID: 1,
					})
					return
				}
				r.mu.Lock()
				final := r.rec.AcceptWaveform(chunk) != 0
				var text string
				kind := recognizer.PartialResult
				if final {
					text, kind = parseText(r.rec.Result()), recognizer.FinalResult
				} else {
					text = parseText(r.rec.PartialResult())
				}
				r.mu.Unlock()
				if text != "" {
					sequence++
				}
				if text != "" && !sendEvent(child, events, recognizer.Event{
					Kind: kind, Text: text, Sequence: sequence, UtteranceID: 1,
				}) {
					return
				}
			}
		}
	}()
	return s, nil
}

// Close освобождает ресурсы модели и распознавателя Vosk.
func (r *Recognizer) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	r.rec.Free()
	r.model.Free()
	return nil
}

// parseText извлекает текст из JSON-ответа Vosk, поддерживая как финальный, так и частичный результат.
func parseText(raw string) string {
	var result struct {
		Text    string `json:"text"`
		Partial string `json:"partial"`
	}
	if json.Unmarshal([]byte(raw), &result) != nil {
		return ""
	}
	if result.Text != "" {
		return result.Text
	}
	return result.Partial
}

// sendEvent отправляет событие в выходной канал, если он не пуст, и возвращает false при отмене контекста.
func sendEvent(ctx context.Context, out chan<- recognizer.Event, event recognizer.Event) bool {
	if event.Text == "" {
		return true
	}
	select {
	case out <- event:
		return true
	case <-ctx.Done():
		return false
	}
}
