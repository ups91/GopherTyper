//go:build !parakeet || !cgo || (!windows && !linux && !darwin)

package parakeet

import (
	"fmt"

	"github.com/ups91/GopherTyper/internal/recognizer"
)

func newModel(Config) (model, error) {
	return nil, fmt.Errorf("%w: Parakeet support requires a CGO build with the parakeet tag", recognizer.ErrProviderUnavailable)
}
