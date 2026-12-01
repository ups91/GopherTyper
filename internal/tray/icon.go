package tray

import "encoding/binary"

var iconBytes = makeTrayIcon()

// makeTrayIcon создаёт 16x16 пиксельную иконку, используемую в меню трея (изображение "микрофон").
func makeTrayIcon() []byte {
	const size = 16
	const headerSize = 22 + 40
	const pixelBytes = size * size * 4
	const maskBytes = size * 4
	icon := make([]byte, headerSize+pixelBytes+maskBytes)
	icon[2], icon[4] = 1, 1
	icon[6], icon[7] = size, size
	binary.LittleEndian.PutUint16(icon[10:], 1)
	binary.LittleEndian.PutUint16(icon[12:], 32)
	binary.LittleEndian.PutUint32(icon[14:], uint32(40+pixelBytes+maskBytes))
	binary.LittleEndian.PutUint32(icon[18:], headerSize)

	binary.LittleEndian.PutUint32(icon[22:], 40)
	binary.LittleEndian.PutUint32(icon[26:], size)
	binary.LittleEndian.PutUint32(icon[30:], size*2)
	binary.LittleEndian.PutUint16(icon[34:], 1)
	binary.LittleEndian.PutUint16(icon[36:], 32)
	binary.LittleEndian.PutUint32(icon[42:], pixelBytes)

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			offset := headerSize + ((size-1-y)*size+x)*4
			color := [4]byte{0x36, 0x24, 0x12, 0xFF}
			mic := (x >= 6 && x <= 9 && y >= 3 && y <= 9) ||
				((x == 5 || x == 10) && y >= 7 && y <= 10) ||
				(x >= 7 && x <= 8 && y >= 10 && y <= 13) ||
				(x >= 5 && x <= 10 && y == 14)
			if mic {
				color = [4]byte{0xFF, 0xFF, 0xFF, 0xFF}
			}
			copy(icon[offset:offset+4], color[:])
		}
	}
	return icon
}
