//go:build malgo && cgo

package audio

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"unsafe"

	"github.com/gen2brain/malgo"
)

type malgoSource struct {
	ctx    *malgo.AllocatedContext
	device *malgo.Device
	frames chan Frame
	errors chan error
	once   sync.Once
	rate   int
	ch     int
}

// NewMalgoSource — открывает выбранный микрофон через библиотеку malgo, настраивает
// захват float32-сэмплов и возвращает AudioSource, отдающий аудиокадры.
func NewMalgoSource(deviceName string, sampleRate, channels int) (AudioSource, error) {
	if sampleRate <= 0 {
		sampleRate = 48000
	}
	if channels <= 0 {
		channels = 1
	}
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("initialize malgo: %w", err)
	}
	var selected *malgo.DeviceInfo
	if deviceName != "" {
		devices, listErr := ctx.Devices(malgo.Capture)
		if listErr != nil {
			_ = ctx.Uninit()
			ctx.Free()
			return nil, fmt.Errorf("list capture devices: %w", listErr)
		}
		for i := range devices {
			if strings.EqualFold(devices[i].Name(), deviceName) {
				selected = &devices[i]
				break
			}
		}
		if selected == nil {
			_ = ctx.Uninit()
			ctx.Free()
			return nil, fmt.Errorf("microphone %q not found", deviceName)
		}
	}
	source := &malgoSource{ctx: ctx, frames: make(chan Frame, 32), errors: make(chan error, 1), rate: sampleRate, ch: channels}
	config := malgo.DefaultDeviceConfig(malgo.Capture)
	config.Capture.Format = malgo.FormatF32
	config.Capture.Channels = uint32(channels)
	config.SampleRate = uint32(sampleRate)
	if selected != nil {
		config.Capture.DeviceID = unsafe.Pointer(&selected.ID[0])
	}
	callbacks := malgo.DeviceCallbacks{
		Data: func(_, input []byte, frameCount uint32) {
			count := int(frameCount) * channels
			samples := make([]float32, count)
			for i := 0; i < count && i*4+4 <= len(input); i++ {
				samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(input[i*4 : i*4+4]))
			}
			select {
			case source.frames <- Frame{Samples: samples, SampleRate: sampleRate, Channels: channels}:
			default:
				select {
				case source.errors <- errors.New("audio frame buffer full; dropping microphone frames"):
				default:
				}
			}
		},
	}
	source.device, err = malgo.InitDevice(ctx.Context, config, callbacks)
	if err != nil {
		_ = ctx.Uninit()
		ctx.Free()
		return nil, fmt.Errorf("initialize microphone: %w", err)
	}
	if err = source.device.Start(); err != nil {
		source.Close()
		return nil, fmt.Errorf("start microphone: %w", err)
	}
	return source, nil
}

// Frames — возвращает каналы кадров и ошибок, а также закрывает источник при
// отмене переданного контекста.
func (s *malgoSource) Frames(ctx context.Context) (<-chan Frame, <-chan error) {
	go func() {
		<-ctx.Done()
		_ = s.Close()
	}()
	return s.frames, s.errors
}

// Close — однократно останавливает и освобождает микрофон и контекст malgo,
// закрывая каналы кадров и ошибок.
func (s *malgoSource) Close() error {
	var result error
	s.once.Do(func() {
		if s.device != nil {
			s.device.Stop()
			s.device.Uninit()
		}
		if s.ctx != nil {
			result = s.ctx.Uninit()
			s.ctx.Free()
		}
		close(s.frames)
		close(s.errors)
	})
	return result
}
