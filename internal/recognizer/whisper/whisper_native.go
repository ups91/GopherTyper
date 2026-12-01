//go:build whisper && cgo && (windows || linux || darwin)

package whisper

/*
#cgo windows LDFLAGS: -lwhisper -l:ggml.a -l:ggml-cpu.a -l:ggml-base.a -lstdc++
#cgo linux LDFLAGS: -lwhisper -lggml -lggml-cpu -lggml-base -lstdc++
#cgo darwin LDFLAGS: -lwhisper -lggml -lggml-cpu -lggml-base -lc++
#include <whisper.h>
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unsafe"
)

type nativeModel struct {
	ctx      *C.struct_whisper_context
	language *C.char
}

func newModel(cfg Config) (model, error) {
	info, err := os.Stat(cfg.ModelPath)
	if err != nil {
		return nil, fmt.Errorf("inspect Whisper model %q: %w", cfg.ModelPath, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("Whisper model path %q is not a file", cfg.ModelPath)
	}

	path := C.CString(cfg.ModelPath)
	defer C.free(unsafe.Pointer(path))
	params := C.whisper_context_default_params()
	params.use_gpu = false
	ctx := C.whisper_init_from_file_with_params(path, params)
	if ctx == nil {
		return nil, errors.New("load Whisper model: whisper.cpp could not initialize the model")
	}

	engine := &nativeModel{ctx: ctx}
	language := strings.ToLower(strings.TrimSpace(cfg.Language))
	if language == "auto" {
		engine.language = C.CString(language)
	} else if language != "" {
		if region := strings.IndexByte(language, '-'); region >= 0 {
			language = language[:region]
		}
		engine.language = C.CString(language)
		if C.whisper_lang_id(engine.language) < 0 {
			C.free(unsafe.Pointer(engine.language))
			C.whisper_free(ctx)
			return nil, fmt.Errorf("unsupported Whisper language %q", cfg.Language)
		}
	}
	return engine, nil
}

func (m *nativeModel) Transcribe(samples []float32) (string, error) {
	if m.ctx == nil {
		return "", errors.New("Whisper model is closed")
	}
	if len(samples) == 0 {
		return "", nil
	}

	params := C.whisper_full_default_params(C.WHISPER_SAMPLING_GREEDY)
	params.print_special = false
	params.print_progress = false
	params.print_realtime = false
	params.print_timestamps = false
	params.no_context = true
	params.language = m.language

	if result := C.whisper_full(
		m.ctx,
		params,
		(*C.float)(unsafe.Pointer(&samples[0])),
		C.int(len(samples)),
	); result != 0 {
		return "", fmt.Errorf("whisper_full returned status %d", int(result))
	}

	var text strings.Builder
	for i := 0; i < int(C.whisper_full_n_segments(m.ctx)); i++ {
		text.WriteString(C.GoString(C.whisper_full_get_segment_text(m.ctx, C.int(i))))
	}
	return strings.TrimSpace(text.String()), nil
}

func (m *nativeModel) Close() error {
	if m.ctx != nil {
		C.whisper_free(m.ctx)
		m.ctx = nil
	}
	if m.language != nil {
		C.free(unsafe.Pointer(m.language))
		m.language = nil
	}
	return nil
}
