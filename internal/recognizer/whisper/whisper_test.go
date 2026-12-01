package whisper

import (
	"context"
	"math"
	"sync"
	"testing"

	"github.com/ups91/GopherTyper/internal/recognizer"
)

type fakeModel struct {
	mu     sync.Mutex
	inputs [][]float32
	closed int
}

func (m *fakeModel) Transcribe(samples []float32) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.inputs = append(m.inputs, append([]float32(nil), samples...))
	return "recognized", nil
}

func (m *fakeModel) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed++
	return nil
}

func TestRecognizePassesPCMWindowsToOneLoadedModel(t *testing.T) {
	engine := &fakeModel{}
	r := newRecognizer(Config{WindowBytes: 4}, engine)
	pcm := make(chan []byte, 4)
	pcm <- []byte{0x00}
	pcm <- []byte{0x80, 0xff}
	pcm <- []byte{0x7f, 0x00, 0x40, 0xff}
	pcm <- []byte{0xff}
	close(pcm)

	session, err := r.Start(context.Background(), recognizer.RecognitionConfig{
		Format: recognizer.AudioFormat{
			Encoding:   recognizer.EncodingPCM16LE,
			SampleRate: 16000,
			Channels:   1,
		},
		EnablePartials: true,
	}, pcm)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	var results []recognizer.Event
	for event := range session.Events() {
		results = append(results, event)
	}
	for err := range session.Errors() {
		if err != nil {
			t.Fatal(err)
		}
	}

	engine.mu.Lock()
	inputs := append([][]float32(nil), engine.inputs...)
	engine.mu.Unlock()

	if len(inputs) != 2 {
		t.Fatalf("model received %d windows, want 2", len(inputs))
	}
	if len(results) != 4 {
		t.Fatalf("got %d events, want partial and final for both windows", len(results))
	}
	if results[0].Kind != recognizer.PartialResult || results[1].Kind != recognizer.FinalResult ||
		results[2].Kind != recognizer.PartialResult || results[3].Kind != recognizer.FinalResult {
		t.Fatalf("unexpected event kinds: %+v", results)
	}
	if got, want := inputs[0], []float32{-1, 32767.0 / 32768.0}; len(got) != len(want) ||
		math.Abs(float64(got[0]-want[0])) > 1e-6 || math.Abs(float64(got[1]-want[1])) > 1e-6 {
		t.Fatalf("first PCM window = %v, want %v", got, want)
	}
	if inputs[1][0] != 0.5 || inputs[1][1] != -1.0/32768.0 {
		t.Fatalf("second PCM window = %v", inputs[1])
	}

	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if engine.closed != 1 {
		t.Fatalf("model closed %d times, want 1", engine.closed)
	}
}

func TestPCMToFloat32(t *testing.T) {
	got := pcmToFloat32([]byte{0x00, 0x80, 0xff, 0x7f})
	if len(got) != 2 || got[0] != -1 || math.Abs(float64(got[1]-32767.0/32768.0)) > 1e-6 {
		t.Fatalf("unexpected PCM conversion: %v", got)
	}
}
