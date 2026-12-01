package recognizer

import (
	"context"
	"errors"
)

// EventKind различает промежуточное обновление распознанного текста и завершённую фразу.
type EventKind uint8

const (
	// PartialResult сообщает текст, который распознаватель ещё может изменить.
	PartialResult EventKind = iota + 1
	// FinalResult сообщает подтверждённый текст распознанного сегмента.
	FinalResult
)

// Event переносит тип результата распознавания и его текст.
type Event struct {
	Kind EventKind
	Text string
}

// SpeechRecognizer принимает моно PCM16 с частотой 16 кГц и асинхронно выдаёт
// промежуточные/финальные события; Close освобождает ресурсы реализации.
type SpeechRecognizer interface {
	// Recognize читает PCM-чанки до отмены ctx или закрытия входного канала.
	Recognize(context.Context, <-chan []byte) (<-chan Event, <-chan error)
	// Close останавливает распознавание и освобождает ресурсы провайдера.
	Close() error
}

// Factory создаёт распознаватель выбранного провайдера и возвращает ошибку настройки.
type Factory func() (SpeechRecognizer, error)

// ErrProviderUnavailable указывает, что выбранный провайдер недоступен в этой сборке.
var ErrProviderUnavailable = errors.New("provider is not available in this build")
