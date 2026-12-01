//go:build windows && typer

package typewriter

import (
	"context"
	"errors"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	inputKeyboard    = 1
	keyeventfUnicode = 0x0004
	keyeventfKeyup   = 0x0002
)

type keyboardInput struct {
	VirtualKey uint16
	Scan       uint16
	Flags      uint32
	Time       uint32
	ExtraInfo  uintptr
}

type inputRecord struct {
	Type uint32
	Ki   keyboardInput
	Pad  uint64
}

var sendInputProc = syscall.NewLazyDLL("user32.dll").NewProc("SendInput")

// ActiveWindow sends Unicode keyboard events to the focused Windows window.
type ActiveWindow struct{}

func newActive() (Typewriter, error) { return ActiveWindow{}, nil }

// TypeText sends Unicode keyboard events through Win32 SendInput.
func (ActiveWindow) TypeText(ctx context.Context, text string) error {
	for _, unit := range utf16.Encode([]rune(text)) {
		if err := ctx.Err(); err != nil {
			return err
		}
		events := []inputRecord{
			{Type: inputKeyboard, Ki: keyboardInput{Scan: unit, Flags: keyeventfUnicode}},
			{Type: inputKeyboard, Ki: keyboardInput{Scan: unit, Flags: keyeventfUnicode | keyeventfKeyup}},
		}
		for _, event := range events {
			ret, _, callErr := sendInputProc.Call(1, uintptr(unsafe.Pointer(&event)), unsafe.Sizeof(event))
			if ret != 1 {
				if callErr != syscall.Errno(0) {
					return callErr
				}
				return errors.New("SendInput did not inject a keyboard event")
			}
		}
	}
	return nil
}
