package parakeet

import (
	"context"
	"encoding/binary"
	"testing"

	"github.com/ups91/GopherTyper/internal/recognizer"
)

type fakeModel struct {
	inputs [][]float32
	closed int
}

func (m *fakeModel) Transcribe(samples []float32) (string, error) {
	m.inputs = append(m.inputs, append([]float32(nil), samples...))
	return "recognized", nil
}

func (m *fakeModel) Close() error {
	m.closed++
	return nil
}

func TestRecognizerSegmentsAudioAtPausesAndFlushesFinalUtterance(t *testing.T) {
	engine := &fakeModel{}
	r := newRecognizer(engine)
	pcm := make(chan []byte, 1)
	pcm <- testPCM(10, 0x3000, pauseFrames, 8, 0x3000)
	close(pcm)

	session, err := r.Start(context.Background(), recognizer.RecognitionConfig{
		Format: recognizer.AudioFormat{
			Encoding: recognizer.EncodingPCM16LE, SampleRate: sampleRate, Channels: 1,
		},
		EnablePartials: true,
	}, pcm)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	var events []recognizer.Event
	for event := range session.Events() {
		events = append(events, event)
	}
	for err := range session.Errors() {
		if err != nil {
			t.Fatal(err)
		}
	}

	if len(engine.inputs) != 2 || len(events) != 2 {
		t.Fatalf("decoded %d segments and emitted %d events; want 2 each", len(engine.inputs), len(events))
	}
	if events[0].Kind != recognizer.FinalResult || events[1].Kind != recognizer.FinalResult {
		t.Fatalf("expected final-only events, got %+v", events)
	}
	if events[0].Sequence != 1 || events[1].Sequence != 2 ||
		events[0].UtteranceID != 1 || events[1].UtteranceID != 2 {
		t.Fatalf("unexpected event ordering: %+v", events)
	}
}

func TestStartRejectsUnsupportedAudioFormat(t *testing.T) {
	r := newRecognizer(&fakeModel{})
	_, err := r.Start(context.Background(), recognizer.RecognitionConfig{
		Format: recognizer.AudioFormat{Encoding: recognizer.EncodingPCM16LE, SampleRate: 44100, Channels: 1},
	}, make(chan []byte))
	if err == nil {
		t.Fatal("expected unsupported sample rate error")
	}
}

func TestStartRejectsClosedRecognizer(t *testing.T) {
	r := newRecognizer(&fakeModel{})
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Start(context.Background(), recognizer.RecognitionConfig{}, make(chan []byte)); err == nil {
		t.Fatal("expected closed recognizer error")
	}
}

func TestSegmenterRejectsIncompleteSample(t *testing.T) {
	var s utteranceSegmenter
	s.feed([]byte{0x00})
	if _, err := s.finish(); err == nil {
		t.Fatal("expected incomplete sample error")
	}
}

func TestSegmenterCapsUninterruptedUtterances(t *testing.T) {
	var s utteranceSegmenter
	segments := s.feed(testPCM(maxUtteranceFrames+3, 0x3000, 0, 0, 0))
	if len(segments) != 1 || len(segments[0]) > maxUtteranceFrames*frameBytes {
		t.Fatalf("got %d segments; first segment length is invalid", len(segments))
	}
	remaining, err := s.finish()
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 1 {
		t.Fatalf("got %d trailing segments, want 1", len(remaining))
	}
}

func TestNewRejectsUnsupportedLanguage(t *testing.T) {
	_, err := New(Config{ModelDir: "model", Language: "ru-RU"})
	if err == nil || err.Error() != `Parakeet TDT model supports English, not "ru-RU"` {
		t.Fatalf("unexpected error: %v", err)
	}
}

func testPCM(voiceFrames int, voiceSample int16, silenceFrames, trailingVoiceFrames int, trailingSample int16) []byte {
	pcm := make([]byte, 0, (voiceFrames+silenceFrames+trailingVoiceFrames)*frameBytes)
	appendFrames := func(count int, sample int16) {
		frame := make([]byte, frameBytes)
		for i := 0; i < frameSamples; i++ {
			binary.LittleEndian.PutUint16(frame[i*2:], uint16(sample))
		}
		for i := 0; i < count; i++ {
			pcm = append(pcm, frame...)
		}
	}
	appendFrames(voiceFrames, voiceSample)
	appendFrames(silenceFrames, 0)
	appendFrames(trailingVoiceFrames, trailingSample)
	return pcm
}
