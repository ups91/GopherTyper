//go:build parakeet && cgo && (windows || linux || darwin)

package parakeet

import (
	"errors"
	"fmt"
	"os"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"
)

type nativeModel struct {
	recognizer *sherpa.OfflineRecognizer
}

func newModel(cfg Config) (model, error) {
	info, err := os.Stat(cfg.ModelDir)
	if err != nil {
		return nil, fmt.Errorf("inspect Parakeet model directory %q: %w", cfg.ModelDir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("Parakeet model path %q is not a directory", cfg.ModelDir)
	}

	// Prefer quantized assets when available to reduce CPU and memory use.
	encoder, err := modelFile(cfg.ModelDir, "encoder.int8.onnx", "encoder.onnx")
	if err != nil {
		return nil, err
	}
	decoder, err := modelFile(cfg.ModelDir, "decoder.onnx", "decoder.int8.onnx")
	if err != nil {
		return nil, err
	}
	joiner, err := modelFile(cfg.ModelDir, "joiner.int8.onnx", "joiner.onnx")
	if err != nil {
		return nil, err
	}
	tokens, err := modelFile(cfg.ModelDir, "tokens.txt")
	if err != nil {
		return nil, err
	}

	config := sherpa.OfflineRecognizerConfig{
		FeatConfig: sherpa.FeatureConfig{SampleRate: sampleRate, FeatureDim: 80},
		ModelConfig: sherpa.OfflineModelConfig{
			Transducer: sherpa.OfflineTransducerModelConfig{
				Encoder: encoder, Decoder: decoder, Joiner: joiner,
			},
			Tokens:     tokens,
			NumThreads: cfg.NumThreads,
			Provider:   "cpu",
			ModelType:  "nemo_transducer",
		},
		DecodingMethod: "greedy_search",
	}
	engine := sherpa.NewOfflineRecognizer(&config)
	if engine == nil {
		return nil, errors.New("load Parakeet TDT model: sherpa-onnx could not create an offline recognizer")
	}
	return &nativeModel{recognizer: engine}, nil
}

func (m *nativeModel) Transcribe(samples []float32) (string, error) {
	if len(samples) == 0 {
		return "", nil
	}
	stream := sherpa.NewOfflineStream(m.recognizer)
	if stream == nil {
		return "", errors.New("create Parakeet offline stream: sherpa-onnx returned nil")
	}
	defer sherpa.DeleteOfflineStream(stream)

	stream.AcceptWaveform(sampleRate, samples)
	m.recognizer.Decode(stream)
	result := stream.GetResult()
	if result == nil {
		return "", errors.New("decode Parakeet audio: sherpa-onnx returned no result")
	}
	return result.Text, nil
}

func (m *nativeModel) Close() error {
	if m.recognizer != nil {
		sherpa.DeleteOfflineRecognizer(m.recognizer)
		m.recognizer = nil
	}
	return nil
}
