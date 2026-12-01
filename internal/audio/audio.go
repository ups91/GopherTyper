package audio

import (
	"context"
	"errors"
	"fmt"
	"math"
)

// ErrSourceUnavailable возвращается адаптером микрофона, если его поддержка
// выключена build-тегом или недоступна на текущей платформе.
var ErrSourceUnavailable = errors.New("audio source unavailable in this build")

// Frame содержит чередующиеся float32-сэмплы, частоту дискретизации и число каналов.
type Frame struct {
	// Samples хранит сэмплы в порядке чередования каналов.
	Samples []float32
	// SampleRate задаёт частоту дискретизации Samples в герцах.
	SampleRate int
	// Channels задаёт число чередующихся каналов в Samples.
	Channels int
}

// AudioSource владеет устройством и выдаёт кадры, пока контекст не отменён или не возникла ошибка.
type AudioSource interface {
	// Frames запускает выдачу аудиокадров и ошибок до отмены контекста или сбоя источника.
	Frames(context.Context) (<-chan Frame, <-chan error)
	// Close останавливает устройство и освобождает принадлежащие источнику ресурсы.
	Close() error
}

// Processor преобразует аудиокадр, сохраняя его формат и возвращая ошибку при сбое.
type Processor interface{ Process(Frame) (Frame, error) }

// Encoder преобразует аудиокадр в байтовый формат, который принимает распознаватель.
type Encoder interface{ Encode(Frame) ([]byte, error) }

// Pipeline применяет упорядоченную цепочку Processor, затем кодирует кадр через Encoder.
type Pipeline struct {
	Stages  []Processor
	Encoder Encoder
}

// Process — последовательно прогоняет кадр через все стадии конвейера и кодирует
// результат в байты PCM с помощью энкодера; ошибка, если энкодер не задан.
func (p Pipeline) Process(frame Frame) ([]byte, error) {
	for _, stage := range p.Stages {
		var err error
		frame, err = stage.Process(frame)
		if err != nil {
			return nil, err
		}
	}
	if p.Encoder == nil {
		return nil, errors.New("audio pipeline has no PCM encoder")
	}
	return p.Encoder.Encode(frame)
}

// Normalizer масштабирует амплитуду каждого сэмпла; Gain равный нулю трактуется как 1.
type Normalizer struct{ Gain float32 }

// Process — применяет усиление (gain) к сэмплам кадра и ограничивает значения
// диапазоном [-1, 1], попутно проверяя корректность числа каналов.
func (n Normalizer) Process(frame Frame) (Frame, error) {
	if frame.Channels <= 0 || len(frame.Samples)%frame.Channels != 0 {
		return Frame{}, fmt.Errorf("invalid channel count %d for %d samples", frame.Channels, len(frame.Samples))
	}
	gain := n.Gain
	if gain == 0 {
		gain = 1
	}
	out := make([]float32, len(frame.Samples))
	for i, sample := range frame.Samples {
		value := sample * gain
		if value > 1 {
			value = 1
		}
		if value < -1 {
			value = -1
		}
		out[i] = value
	}
	frame.Samples = out
	return frame, nil
}

// PCM16kMono сводит каналы в mono, меняет частоту и кодирует сэмплы в PCM16.
type PCM16kMono struct {
	TargetRate int
}

// Encode — сводит многоканальный кадр в моно, ресемплирует его до 16 кГц и
// упаковывает сэмплы float32 в знаковый 16-битный little-endian PCM для распознавателя.
func (p PCM16kMono) Encode(frame Frame) ([]byte, error) {
	if frame.SampleRate <= 0 || frame.Channels <= 0 || len(frame.Samples)%frame.Channels != 0 {
		return nil, fmt.Errorf("invalid audio frame: rate=%d channels=%d samples=%d", frame.SampleRate, frame.Channels, len(frame.Samples))
	}
	target := p.TargetRate
	if target == 0 {
		target = 16000
	}
	if target != 16000 {
		return nil, fmt.Errorf("recognizer input must be 16000 Hz, got %d Hz", target)
	}
	mono := make([]float32, len(frame.Samples)/frame.Channels)
	for i := range mono {
		var sum float32
		for ch := 0; ch < frame.Channels; ch++ {
			sum += frame.Samples[i*frame.Channels+ch]
		}
		mono[i] = sum / float32(frame.Channels)
	}
	resampled := resample(mono, frame.SampleRate, target)
	pcm := make([]byte, len(resampled)*2)
	for i, sample := range resampled {
		v := float64(sample)
		if v > 1 {
			v = 1
		}
		if v < -1 {
			v = -1
		}
		quantized := int16(math.Round(v * 32767))
		pcm[2*i] = byte(quantized)
		pcm[2*i+1] = byte(uint16(quantized) >> 8)
	}
	return pcm, nil
}

// resample — линейно пересчитывает набор сэмплов из частоты from в частоту to,
// используя интерполяцию между соседними отсчётами.
func resample(in []float32, from, to int) []float32 {
	if len(in) == 0 {
		return nil
	}
	if from == to {
		return append([]float32(nil), in...)
	}
	n := int(math.Round(float64(len(in)) * float64(to) / float64(from)))
	if n < 1 {
		n = 1
	}
	out := make([]float32, n)
	for i := range out {
		pos := float64(i) * float64(from) / float64(to)
		left := int(pos)
		if left >= len(in)-1 {
			out[i] = in[len(in)-1]
			continue
		}
		fraction := float32(pos - float64(left))
		out[i] = in[left]*(1-fraction) + in[left+1]*fraction
	}
	return out
}
