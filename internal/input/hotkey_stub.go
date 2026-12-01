//go:build !windows || !hotkey

package input

// NewGlobalHotkey сообщает, что горячие клавиши отключены или недоступны на этой платформе.
func NewGlobalHotkey(string) (Hotkey, error) { return nil, ErrInputUnavailable }
