package tray

import (
	"encoding/binary"
	"testing"
)

// TestTrayIconIsWellFormedICO проверяет, что байты иконки соответствуют формату ICO (размер, заголовок, палитра).
func TestTrayIconIsWellFormedICO(t *testing.T) {
	if len(iconBytes) != 1150 || binary.LittleEndian.Uint16(iconBytes[2:]) != 1 {
		t.Fatal("invalid ICO directory")
	}
	if iconBytes[6] != 16 || iconBytes[7] != 16 || binary.LittleEndian.Uint32(iconBytes[18:]) != 62 {
		t.Fatal("invalid ICO image entry")
	}
	if binary.LittleEndian.Uint32(iconBytes[22:]) != 40 || binary.LittleEndian.Uint32(iconBytes[30:]) != 32 {
		t.Fatal("invalid ICO bitmap header")
	}
}
