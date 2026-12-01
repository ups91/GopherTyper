package recognizer

import (
	"context"
	"errors"
	"time"
)

// EventKind различает промежуточное обновление распознанного текста и завершённую фразу.
type EventKind uint8

const (
	// PartialResult сообщает текст, который распознаватель ещё может изменить.
	PartialResult EventKind = iota + 1
	// FinalResult сообщает подтверждённый текст распознанного сегмента.
	FinalResult
	// EndOfUtterance сообщает библиотеке, что распознаватель определил конец фразы.
	EndOfUtterance
)

// Alternative представляет один вариант распознанного текста.
type Alternative struct {
	Text       string
	Confidence float64
}

// Word представляет распознанное слово с временной меткой и уверенность.
type Word struct {
	Text       string
	Start      time.Duration
	Duration   time.Duration
	Confidence float64
}

// Event переносит текстовый результат и необязательную структурную информацию.
type Event struct {
	Kind         EventKind
	Text         string
	Confidence   float64
	Alternatives []Alternative
	Words        []Word
	UtteranceID  uint64
	Sequence     uint64
	Start        time.Duration
	Duration     time.Duration
}

// AudioEncoding описывает формат PCM-потока.
type AudioEncoding uint8

const (
	// EncodingPCM16LE означает signed 16-bit little-endian PCM.
	EncodingPCM16LE AudioEncoding = iota + 1
)

// AudioFormat описывает формат аудиопотока, который принимает распознаватель.
type AudioFormat struct {
	Encoding   AudioEncoding
	SampleRate int
	Channels   int
}

// RecognitionConfig задаёт параметры конкретной распознавательной сессии.
type RecognitionConfig struct {
	Format           AudioFormat
	Language         string
	EnablePartials   bool
	EnableWordTimes  bool
	AlternativeCount int
	Punctuation      bool
}

// ProviderMetadata описывает идентификатор и способ использования провайдера.
type ProviderMetadata struct {
	ID          string
	Name        string
	Description string
	Streaming   bool
	Offline     bool
}

// Capabilities описывает возможности провайдера и поддерживаемые форматы.
type Capabilities struct {
	Formats          []AudioFormat
	Languages        []string
	PartialResults   bool
	WordTimestamps   bool
	Alternatives     bool
	EndOfUtterance   bool
	ContinuousInput  bool
	MaximumChunkSize int
}

// Session представляет одну активную распознавательную сессию.
type Session interface {
	Events() <-chan Event
	Errors() <-chan error
	Close() error
}

// SpeechRecognizer создаёт сессии распознавания и освобождает общие ресурсы провайдера.
type SpeechRecognizer interface {
	Metadata() ProviderMetadata
	Capabilities() Capabilities
	Start(context.Context, RecognitionConfig, <-chan []byte) (Session, error) 	// Recognize читает PCM-чанки до отмены ctx или закрытия входного канала.

	Close() error 	// Close останавливает распознавание и освобождает ресурсы провайдера.

}

// Factory создаёт распознаватель выбранного провайдера и возвращает ошибку настройки.
type Factory func() (SpeechRecognizer, error)

// ErrProviderUnavailable указывает, что выбранный провайдер недоступен в этой сборке.
var ErrProviderUnavailable = errors.New("provider is not available in this build")
