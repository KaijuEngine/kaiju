package rendering

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestFontStrikeSubpixelBearings(t *testing.T) {
	var encoded bytes.Buffer
	for _, value := range []any{uint16(256), uint16(32), rune('A')} {
		if err := binary.Write(&encoded, binary.LittleEndian, value); err != nil {
			t.Fatal(err)
		}
	}
	// Ink starts a pixel to the left of the pen's integer part. Each
	// cached phase includes the fractional shift in the mask itself.
	for i := range 4 {
		_ = binary.Write(&encoded, binary.LittleEndian, [6]int16{-1, 10, int16(i) * 12, 8, 12, 10})
	}
	strike, w, h, err := parseFontStrike(encoded.Bytes(), 16)
	if err != nil || w != 256 || h != 32 {
		t.Fatalf("parsed size %dx%d: %v", w, h, err)
	}
	masks := strike.glyphs['A']
	for phase, mask := range masks {
		left := mask.plane[0]*16 + float32(phase)/4
		if left != -1 || mask.plane[1]*16 != 10 || mask.uv.Y() != 8.0/32 {
			t.Fatalf("misaligned phase %d: %+v", phase, mask)
		}
	}
	bad := encoded.Bytes()
	binary.LittleEndian.PutUint16(bad[14:], 30)
	if _, _, _, err := parseFontStrike(bad, 16); err == nil {
		t.Fatal("accepted glyph extending beyond the last atlas row")
	}
}
