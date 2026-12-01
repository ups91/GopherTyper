package recognizer

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// SpeechProviderManager переключает распознаватели, не закрывая общий источник аудио.
type SpeechProviderManager struct {
	mu        sync.Mutex
	factories map[string]Factory
	current   SpeechRecognizer
	session   Session
	cancel    context.CancelFunc
}

// NewManager создает менеджер распознавателей, используя переданные фабрики провайдеров.
func NewManager(factories map[string]Factory) *SpeechProviderManager {
	return &SpeechProviderManager{factories: factories}
}

// Switch переключает активный распознаватель на переданный провайдер; при переключении
// останавливает прежний, если он работает, и запускает новый.
func (m *SpeechProviderManager) Switch(ctx context.Context, name string, pcm <-chan []byte) (<-chan Event, <-chan error, error) {
	return m.SwitchWithConfig(ctx, name, pcm, RecognitionConfig{
		Format:         AudioFormat{Encoding: EncodingPCM16LE, SampleRate: 16000, Channels: 1},
		EnablePartials: true,
	})
}

// SwitchWithConfig переключает провайдера и запускает сессию с указанным конфигом.
func (m *SpeechProviderManager) SwitchWithConfig(ctx context.Context, name string, pcm <-chan []byte, cfg RecognitionConfig) (<-chan Event, <-chan error, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	factory, ok := m.factories[name]
	if !ok {
		return nil, nil, fmt.Errorf("unknown speech provider %q", name)
	}
	next, err := factory()
	if err != nil {
		return nil, nil, fmt.Errorf("create %s provider: %w", name, err)
	}
	if err := m.stopLocked(); err != nil {
		if closeErr := next.Close(); closeErr != nil {
			return nil, nil, errors.Join(err, closeErr)
		}
		return nil, nil, err
	}
	child, cancel := context.WithCancel(ctx)
	session, err := next.Start(child, cfg, pcm)
	if err != nil {
		cancel()
		if closeErr := next.Close(); closeErr != nil {
			return nil, nil, errors.Join(err, closeErr)
		}
		return nil, nil, fmt.Errorf("start %s recognition session: %w", name, err)
	}
	m.current, m.session, m.cancel = next, session, cancel
	return session.Events(), session.Errors(), nil
}

// Stop останавливает текущий распознаватель и отменяет его контекст.
func (m *SpeechProviderManager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stopLocked()
}

// stopLocked выполняет внутреннюю остановку активного распознавателя (без блокировки менеджера).
func (m *SpeechProviderManager) stopLocked() error {
	var result error
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	if m.session != nil {
		err := m.session.Close()
		m.session = nil
		result = errors.Join(result, err)
	}
	if m.current != nil {
		err := m.current.Close()
		m.current = nil
		if err != nil && !errors.Is(err, context.Canceled) {
			result = errors.Join(result, err)
		}
	}
	return result
}
