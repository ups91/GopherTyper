//go:build !malgo || !cgo

package audio

// NewMalgoSource сообщает, что захват звука отключён для этой сборки.
func NewMalgoSource(deviceName string, sampleRate, channels int) (AudioSource, error) {
	return nil, ErrSourceUnavailable
}
