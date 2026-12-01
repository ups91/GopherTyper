//go:build windows && hotkey

package input

import "testing"

// TestParseHotkey проверяет разбор корректного сочетания и отказ от неизвестной клавиши.
func TestParseHotkey(t *testing.T) {
	mods, key, err := parseHotkey("ctrl + alt + d")
	if err != nil {
		t.Fatal(err)
	}
	if mods&0x0002 == 0 || mods&0x0001 == 0 || key != 'D' {
		t.Fatalf("unexpected hotkey: modifiers=%#x key=%#x", mods, key)
	}
	if _, _, err := parseHotkey("CTRL+NOT_A_KEY"); err == nil {
		t.Fatal("expected unsupported key error")
	}
}
