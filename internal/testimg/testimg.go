// Package testimg fabrique des images de test (utilisé par les tests seulement).
package testimg

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
)

// BombPNG renvoie un PNG valide pour DecodeConfig mais déclarant w×h pixels :
// quelques dizaines d'octets, aucune donnée de pixels (le décodage échouerait).
func BombPNG(w, h uint32) []byte { return bombPNG(w, h, 8, 2) }

// BombPNG16 est BombPNG pour un RGBA 16 bits (8 octets décodés par pixel).
func BombPNG16(w, h uint32) []byte { return bombPNG(w, h, 16, 6) }

func bombPNG(w, h uint32, depth, colorType byte) []byte {
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	chunk := func(typ string, data []byte) {
		_ = binary.Write(&b, binary.BigEndian, uint32(len(data))) //nolint:gosec // G115 : petits PNG de test
		body := append([]byte(typ), data...)
		b.Write(body)
		_ = binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(body))
	}
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = depth, colorType
	chunk("IHDR", ihdr)
	chunk("IDAT", []byte{0x78, 0x9c, 0x03, 0x00, 0x00, 0x00, 0x00, 0x01})
	chunk("IEND", nil)
	return b.Bytes()
}
