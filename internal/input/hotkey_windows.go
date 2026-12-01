//go:build windows && hotkey

package input

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	wmHotkey = 0x0312
	wmQuit   = 0x0012
)

var (
	user32                 = syscall.NewLazyDLL("user32.dll")
	registerHotKeyProc     = user32.NewProc("RegisterHotKey")
	unregisterHotKeyProc   = user32.NewProc("UnregisterHotKey")
	getMessageProc         = user32.NewProc("GetMessageW")
	peekMessageProc        = user32.NewProc("PeekMessageW")
	postThreadMessageProc  = user32.NewProc("PostThreadMessageW")
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	getCurrentThreadIDProc = kernel32.NewProc("GetCurrentThreadId")
)

// GlobalHotkey обслуживает зарегистрированное системное сочетание клавиш Windows.
type GlobalHotkey struct {
	events chan struct{}
	ready  chan hotkeyReady
	thread uint32
	once   sync.Once
}

type hotkeyReady struct {
	thread uint32
	err    error
}

// NewGlobalHotkey регистрирует глобальную клавишу Windows на отдельном потоке
// сообщений; поддерживаются сочетания вроде CTRL+ALT+D, CTRL+SHIFT+F9 и WIN+SPACE.
func NewGlobalHotkey(spec string) (Hotkey, error) {
	mods, key, err := parseHotkey(spec)
	if err != nil {
		return nil, err
	}
	h := &GlobalHotkey{events: make(chan struct{}, 1), ready: make(chan hotkeyReady, 1)}
	go h.run(mods, key)
	result := <-h.ready
	if result.err != nil {
		return nil, result.err
	}
	h.thread = result.thread
	return h, nil
}

// parseHotkey разбирает строку сочетания и возвращает Win32-модификаторы и virtual-key code.
func parseHotkey(spec string) (uint32, uint32, error) {
	var mods uint32
	const (
		modAlt      = 0x0001
		modControl  = 0x0002
		modShift    = 0x0004
		modWin      = 0x0008
		modNoRepeat = 0x4000
	)
	parts := strings.Split(strings.ToUpper(strings.ReplaceAll(spec, " ", "")), "+")
	if len(parts) < 2 {
		return 0, 0, fmt.Errorf("hotkey %q must include a modifier and a key", spec)
	}
	var key uint32
	for _, part := range parts {
		switch part {
		case "CTRL", "CONTROL":
			mods |= modControl
		case "ALT":
			mods |= modAlt
		case "SHIFT":
			mods |= modShift
		case "WIN", "WINDOWS":
			mods |= modWin
		default:
			if key != 0 {
				return 0, 0, fmt.Errorf("hotkey %q has more than one key", spec)
			}
			if len(part) == 1 && part[0] >= 'A' && part[0] <= 'Z' {
				key = uint32(part[0])
			} else if len(part) == 1 && part[0] >= '0' && part[0] <= '9' {
				key = uint32(part[0])
			} else if strings.HasPrefix(part, "F") {
				var n int
				if _, scanErr := fmt.Sscanf(part, "F%d", &n); scanErr == nil && n >= 1 && n <= 24 {
					key = uint32(0x70 + n - 1)
				}
			} else if part == "SPACE" {
				key = 0x20
			}
			if key == 0 {
				return 0, 0, fmt.Errorf("unsupported key %q in hotkey %q", part, spec)
			}
		}
	}
	if mods == 0 || key == 0 {
		return 0, 0, errors.New("hotkey requires at least one modifier and one key")
	}
	return mods | modNoRepeat, key, nil
}

// run регистрирует клавишу и обрабатывает сообщения Win32 на закреплённом потоке ОС.
func (h *GlobalHotkey) run(mods, key uint32) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	thread, _, _ := getCurrentThreadIDProc.Call()
	var msg [48]byte // Enough space for MSG on both 32-bit and 64-bit Windows.
	messageOffset := uintptr(4)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		messageOffset = 8
	}
	peekMessageProc.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, 0)
	if ok, _, callErr := registerHotKeyProc.Call(0, 1, uintptr(mods), uintptr(key)); ok == 0 {
		h.ready <- hotkeyReady{err: fmt.Errorf("register global hotkey: %w", callErr)}
		close(h.events)
		return
	}
	h.ready <- hotkeyReady{thread: uint32(thread)}
	defer unregisterHotKeyProc.Call(0, 1)
	for {
		result, _, _ := getMessageProc.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
		if int32(result) <= 0 {
			return
		}
		if *(*uint32)(unsafe.Pointer(&msg[messageOffset])) == wmHotkey {
			select {
			case h.events <- struct{}{}:
			default:
			}
		}
	}
}

// Events возвращает канал, в который поступает сигнал о нажатии горячей клавиши.
func (h *GlobalHotkey) Events() <-chan struct{} { return h.events }

// Close отправляет потоку сообщений команду завершения и снимает регистрацию клавиши.
func (h *GlobalHotkey) Close() error {
	h.once.Do(func() { postThreadMessageProc.Call(uintptr(h.thread), wmQuit, 0, 0) })
	return nil
}
