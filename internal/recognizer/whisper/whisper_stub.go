//go:build !whisper || !cgo || (!windows && !linux && !darwin)

package whisper

import (
	"fmt"

	"github.com/ups91/GopherTyper/internal/recognizer"
)

func newModel(Config) (model, error) {
	return nil, fmt.Errorf("%w: Whisper support requires a CGO build with the whisper tag", recognizer.ErrProviderUnavailable)
}
