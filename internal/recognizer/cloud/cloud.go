package cloud

import (
	"errors"

	"github.com/ups91/GopherTyper/internal/recognizer"
)

// GoogleConfig содержит SDK-независимые параметры для создания клиента Google Speech.
type GoogleConfig struct{ ProjectID, CredentialsFile, Language string }

// AWSConfig содержит SDK-независимые параметры региона и языка для AWS Transcribe.
type AWSConfig struct{ Region, Language string }

// OracleConfig содержит регион, compartment и язык для будущего Oracle Speech клиента.
type OracleConfig struct{ Region, CompartmentID, Language string }

// NewGoogle создаёт распознаватель на базе Google Cloud Speech; в текущей сборке
// возвращает ошибку, так как требуется реализация на основе официального SDK.
func NewGoogle(GoogleConfig) (recognizer.SpeechRecognizer, error) {
	return nil, errors.New("Google Cloud Speech adapter requires an SDK-backed implementation")
}

// NewAWS создаёт распознаватель на базе AWS Transcribe; в текущей сборке
// возвращает ошибку, так как требуется реализация на основе официального SDK.
func NewAWS(AWSConfig) (recognizer.SpeechRecognizer, error) {
	return nil, errors.New("AWS Transcribe adapter requires an SDK-backed implementation")
}

// NewOracle создаёт распознаватель на базе Oracle Cloud Speech; в текущей сборке
// возвращает ошибку, так как требуется реализация на основе официального SDK.
func NewOracle(OracleConfig) (recognizer.SpeechRecognizer, error) {
	return nil, errors.New("Oracle Speech adapter requires an SDK-backed implementation")
}
