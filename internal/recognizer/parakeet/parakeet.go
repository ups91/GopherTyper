package parakeet

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ups91/GopherTyper/internal/recognizer"
)

const (
	sampleRate   = 16000
	frameSamples = sampleRate / 50
	frameBytes   = frameSamples * 2
	// A 600 ms quiet interval closes an utterance; retain 120 ms around boundaries.
	pauseFrames   = 30
	preRollFrames = 6
	// TDT is an offline decoder, so cap uninterrupted speech to avoid unbounded inputs.
	maxUtteranceFrames = sampleRate * 20 / frameSamples
	// RMS is measured in int16 units; this corresponds to 0.01 on normalized PCM.
	energyThreshold = 327.68
)

// Config selects a sherpa-onnx Parakeet TDT model directory.
type Config struct {
	ModelDir   string
	Language   string
	NumThreads int
}

type model interface {
	Transcribe([]float32) (string, error)
	Close() error
}

// Recognizer owns one offline TDT model and segments the live PCM stream at pauses.
type Recognizer struct {
	mu     sync.Mutex
	model  model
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

// New loads a sherpa-onnx model exported from NVIDIA Parakeet TDT.
func New(cfg Config) (*Recognizer, error) {
	if strings.TrimSpace(cfg.ModelDir) == "" {
		return nil, errors.New("Parakeet model directory is required")
	}
	if language := strings.ToLower(strings.TrimSpace(cfg.Language)); language != "" &&
		language != "en" && !strings.HasPrefix(language, "en-") {
		return nil, fmt.Errorf("Parakeet TDT model supports English, not %q", cfg.Language)
	}
	if cfg.NumThreads <= 0 {
		cfg.NumThreads = 1
	}
	engine, err := newModel(cfg)
	if err != nil {
		return nil, err
	}
	return &Recognizer{model: engine}, nil
}

func newRecognizer(engine model) *Recognizer {
	return &Recognizer{model: engine}
}

// Metadata describes the local offline Parakeet TDT provider.
func (*Recognizer) Metadata() recognizer.ProviderMetadata {
	return recognizer.ProviderMetadata{
		ID: "parakeet", Name: "Parakeet TDT",
		Description: "Local English offline transducer recognition",
		Offline:     true,
	}
}

// Capabilities reports the model's fixed input format and final-only results.
func (*Recognizer) Capabilities() recognizer.Capabilities {
	return recognizer.Capabilities{
		Formats: []recognizer.AudioFormat{{
			Encoding: recognizer.EncodingPCM16LE, SampleRate: sampleRate, Channels: 1,
		}},
		ContinuousInput: true,
	}
}

// Start segments the PCM stream by silence and emits one final event per utterance.
func (r *Recognizer) Start(ctx context.Context, cfg recognizer.RecognitionConfig, pcm <-chan []byte) (recognizer.Session, error) {
	if cfg.Format.Encoding != 0 && cfg.Format.Encoding != recognizer.EncodingPCM16LE {
		return nil, fmt.Errorf("unsupported Parakeet audio encoding: %d", cfg.Format.Encoding)
	}
	if cfg.Format.SampleRate != 0 && cfg.Format.SampleRate != sampleRate {
		return nil, fmt.Errorf("unsupported Parakeet sample rate: %d", cfg.Format.SampleRate)
	}
	if cfg.Format.Channels != 0 && cfg.Format.Channels != 1 {
		return nil, fmt.Errorf("unsupported Parakeet channel count: %d", cfg.Format.Channels)
	}

	r.mu.Lock()
	closed := r.closed
	r.mu.Unlock()
	if closed {
		return nil, errors.New("Parakeet recognizer is closed")
	}

	events, errs := make(chan recognizer.Event), make(chan error, 1)
	child, cancel := context.WithCancel(ctx)
	s := &session{events: events, errors: errs, cancel: cancel}
	go r.run(child, pcm, events, errs)
	return s, nil
}

func (r *Recognizer) run(ctx context.Context, pcm <-chan []byte, events chan<- recognizer.Event, errs chan<- error) {
	defer close(events)
	defer close(errs)

	var segmenter utteranceSegmenter
	var sequence, utteranceID uint64
	transcribe := func(audio []byte) bool {
		if len(audio) == 0 {
			return true
		}
		samples := pcmToFloat32(audio)
		r.mu.Lock()
		if r.closed {
			r.mu.Unlock()
			reportError(ctx, errs, errors.New("Parakeet recognizer is closed"))
			return false
		}
		text, err := r.model.Transcribe(samples)
		r.mu.Unlock()
		if err != nil {
			reportError(ctx, errs, fmt.Errorf("transcribe with Parakeet TDT: %w", err))
			return false
		}
		text = strings.TrimSpace(text)
		if text == "" {
			return true
		}
		sequence++
		utteranceID++
		return send(ctx, events, recognizer.Event{
			Kind: recognizer.FinalResult, Text: text,
			Sequence: sequence, UtteranceID: utteranceID,
		})
	}

	for {
		select {
		case <-ctx.Done():
			return
		case chunk, ok := <-pcm:
			if !ok {
				segments, err := segmenter.finish()
				if err != nil {
					reportError(ctx, errs, err)
					return
				}
				for _, segment := range segments {
					if !transcribe(segment) {
						return
					}
				}
				return
			}
			for _, segment := range segmenter.feed(chunk) {
				if !transcribe(segment) {
					return
				}
			}
		}
	}
}

// Close releases the shared model after any in-flight segment finishes.
func (r *Recognizer) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	return r.model.Close()
}

type utteranceSegmenter struct {
	pending         []byte
	preRoll         []byte
	utterance       []byte
	speaking        bool
	silenceFrames   int
	utteranceFrames int
}

func (s *utteranceSegmenter) feed(pcm []byte) [][]byte {
	s.pending = append(s.pending, pcm...)
	var segments [][]byte
	for len(s.pending) >= frameBytes {
		frame := append([]byte(nil), s.pending[:frameBytes]...)
		s.pending = s.pending[frameBytes:]
		if segment := s.processFrame(frame); segment != nil {
			segments = append(segments, segment)
		}
	}
	return segments
}

func (s *utteranceSegmenter) finish() ([][]byte, error) {
	var segments [][]byte
	if len(s.pending)%2 != 0 {
		return nil, errors.New("Parakeet input contains an incomplete PCM16 sample")
	}
	if len(s.pending) > 0 {
		frame := make([]byte, frameBytes)
		copy(frame, s.pending)
		s.pending = nil
		if segment := s.processFrame(frame); segment != nil {
			segments = append(segments, segment)
		}
	}
	if s.speaking && s.utteranceFrames > 0 {
		segments = append(segments, append([]byte(nil), s.utterance...))
	}
	s.reset()
	return segments, nil
}

func (s *utteranceSegmenter) processFrame(frame []byte) []byte {
	speech := frameEnergy(frame) >= energyThreshold*energyThreshold
	if speech {
		if !s.speaking {
			s.utterance = append(s.utterance[:0], s.preRoll...)
			s.speaking = true
		}
		s.utterance = append(s.utterance, frame...)
		s.utteranceFrames++
		s.silenceFrames = 0
		s.preRoll = s.preRoll[:0]
		if s.utteranceFrames >= maxUtteranceFrames {
			segment := append([]byte(nil), s.utterance...)
			s.reset()
			return segment
		}
		return nil
	}

	if s.speaking {
		s.utterance = append(s.utterance, frame...)
		s.utteranceFrames++
		s.silenceFrames++
		if s.silenceFrames >= pauseFrames {
			trim := s.silenceFrames - preRollFrames
			if trim > 0 {
				s.utterance = s.utterance[:len(s.utterance)-trim*frameBytes]
			}
			segment := append([]byte(nil), s.utterance...)
			s.reset()
			return segment
		}
		if s.utteranceFrames >= maxUtteranceFrames {
			segment := append([]byte(nil), s.utterance...)
			s.reset()
			return segment
		}
		return nil
	}

	s.preRoll = append(s.preRoll, frame...)
	if len(s.preRoll) > preRollFrames*frameBytes {
		s.preRoll = append(s.preRoll[:0], s.preRoll[len(s.preRoll)-preRollFrames*frameBytes:]...)
	}
	return nil
}

func (s *utteranceSegmenter) reset() {
	s.utterance = s.utterance[:0]
	s.speaking = false
	s.silenceFrames = 0
	s.utteranceFrames = 0
}

func frameEnergy(frame []byte) float64 {
	var sum float64
	for i := 0; i < len(frame); i += 2 {
		sample := float64(int16(binary.LittleEndian.Uint16(frame[i:])))
		sum += sample * sample
	}
	return sum / float64(len(frame)/2)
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

func modelFile(dir string, names ...string) (string, error) {
	for _, name := range names {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err == nil && info.Mode().IsRegular() {
			return path, nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("inspect Parakeet model file %q: %w", path, err)
		}
	}
	return "", fmt.Errorf("Parakeet model file not found in %q (expected one of %s)", dir, strings.Join(names, ", "))
}
