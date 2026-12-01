package audio

import (
	"encoding/binary"
	"math"
	"testing"
)

// TestPipelineDownmixesResamplesAndClips — проверяет, что конвейер сводит стерео в
// моно, ресемплирует частоту, ограничивает амплитуду и корректно кодирует PCM16.
func TestPipelineDownmixesResamplesAndClips(t *testing.T) {
	pipeline := Pipeline{
		Stages:  []Processor{Normalizer{Gain: 2}},
		Encoder: PCM16kMono{TargetRate: 16000},
	}
	pcm, err := pipeline.Process(Frame{
		Samples:    []float32{0.25, 0.25, 2, 2, -2, -2, 0, 0},
		SampleRate: 32000, Channels: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(pcm) != 4 {
		t.Fatalf("got %d bytes, want 4", len(pcm))
	}
	got := []int16{int16(binary.LittleEndian.Uint16(pcm)), int16(binary.LittleEndian.Uint16(pcm[2:]))}
	want := []int16{16384, -32767}
	for i := range want {
		if math.Abs(float64(got[i]-want[i])) > 1 {
			t.Fatalf("sample %d: got %d want %d", i, got[i], want[i])
		}
	}
}

// TestPipelineRequiresEncoder — проверяет, что конвейер без энкодера возвращает ошибку.
func TestPipelineRequiresEncoder(t *testing.T) {
	_, err := (Pipeline{}).Process(Frame{})
	if err == nil {
		t.Fatal("expected missing encoder error")
	}
}
