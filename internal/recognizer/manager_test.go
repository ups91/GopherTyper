package recognizer

import (
	"context"
	"errors"
	"testing"
)

type fakeRecognizer struct{ closed bool }

type fakeSession struct{}

func (*fakeSession) Events() <-chan Event {
	c := make(chan Event)
	close(c)
	return c
}
func (*fakeSession) Errors() <-chan error {
	c := make(chan error)
	close(c)
	return c
}
func (*fakeSession) Close() error { return nil }

func (*fakeRecognizer) Metadata() ProviderMetadata {
	return ProviderMetadata{ID: "fake", Name: "Fake", Offline: true}
}
func (*fakeRecognizer) Capabilities() Capabilities {
	return Capabilities{Formats: []AudioFormat{{Encoding: EncodingPCM16LE, SampleRate: 16000, Channels: 1}}}
}
func (*fakeRecognizer) Start(context.Context, RecognitionConfig, <-chan []byte) (Session, error) {
	return &fakeSession{}, nil
}

// Close реализует интерфейс SpeechRecognizer, помечая fake-реконгнизатор как закрытый.
func (f *fakeRecognizer) Close() error { f.closed = true; return nil }

// TestManagerSwitchClosesPreviousProvider проверяет, что переключение провайдера останавливает
// предыдущий распознаватель перед запуском нового.
func TestManagerSwitchClosesPreviousProvider(t *testing.T) {
	var made []*fakeRecognizer
	manager := NewManager(map[string]Factory{
		"first":  func() (SpeechRecognizer, error) { f := &fakeRecognizer{}; made = append(made, f); return f, nil },
		"second": func() (SpeechRecognizer, error) { f := &fakeRecognizer{}; made = append(made, f); return f, nil },
	})
	pcm := make(chan []byte)
	if _, _, err := manager.Switch(context.Background(), "first", pcm); err != nil {
		t.Fatal(err)
	}
	if _, _, err := manager.Switch(context.Background(), "second", pcm); err != nil {
		t.Fatal(err)
	}
	if !made[0].closed {
		t.Fatal("previous recognizer was not closed")
	}
	if err := manager.Stop(); err != nil {
		t.Fatal(err)
	}
	if !made[1].closed {
		t.Fatal("active recognizer was not closed")
	}
}

// TestManagerSurfacesFactoryErrors проверяет, что ошибки из фабрик распознавателей
// корректно передаются и останавливают текущего провайдера.
func TestManagerSurfacesFactoryErrors(t *testing.T) {
	first := &fakeRecognizer{}
	manager := NewManager(map[string]Factory{
		"first": func() (SpeechRecognizer, error) { return first, nil },
		"bad":   func() (SpeechRecognizer, error) { return nil, errors.New("setup failed") },
	})
	if _, _, err := manager.Switch(context.Background(), "first", make(chan []byte)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := manager.Switch(context.Background(), "bad", make(chan []byte)); err == nil {
		t.Fatal("expected provider factory error")
	}
	if first.closed {
		t.Fatal("factory failure stopped the active recognizer")
	}
	if _, _, err := manager.Switch(context.Background(), "missing", make(chan []byte)); err == nil {
		t.Fatal("expected unknown provider error")
	}
	if first.closed {
		t.Fatal("unknown provider stopped the active recognizer")
	}
	if err := manager.Stop(); err != nil {
		t.Fatal(err)
	}
}
