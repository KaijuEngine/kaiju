package textures

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"testing"
)

func TestAtlasBlockRGBA(t *testing.T) {
	// A single block contains four distinct opaque-to-transparent colors.
	// Verify format headers, endpoints, raster order and the alpha plane.
	src := image.NewNRGBA(image.Rect(3, 5, 7, 9))
	for y := range 4 {
		for x := range 4 {
			v := uint8(x * 85)
			src.SetNRGBA(3+x, 5+y, color.NRGBA{R: v, G: v, B: v, A: 255 - v})
		}
	}
	bc, err := EncodeAtlasRegion(src, src.Rect, AtlasBC3)
	if err != nil || len(bc) != 16 {
		t.Fatal(err)
	}
	if bc[0] != 255 || bc[1] != 0 || binary.LittleEndian.Uint16(bc[8:]) != 0 || binary.LittleEndian.Uint16(bc[10:]) != 65535 || binary.LittleEndian.Uint32(bc[12:]) != 0x78787878 {
		t.Fatalf("invalid BC3 color plane %x", bc)
	}
	for i := range 16 {
		if ix := binary.LittleEndian.Uint64(bc) >> (16 + i*3) & 7; ix != [4]uint64{0, 3, 6, 1}[i%4] {
			t.Fatalf("alpha index %d at %d", ix, i)
		}
	}
	astc, err := EncodeAtlasRegion(src, src.Rect, AtlasASTC)
	if err != nil || len(astc) != 16 {
		t.Fatal(err)
	}
	lo, hi := binary.LittleEndian.Uint64(astc), binary.LittleEndian.Uint64(astc[8:])
	if lo&0x1ffff != 0x18042 || lo>>17|hi<<47 != 0x00ffff00ff00ff00 || hi>>32 != 0x27272727 {
		t.Fatalf("invalid ASTC block %x", astc)
	}
}

func TestAtlasRegionStrided(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 24, 16)).SubImage(image.Rect(5, 3, 17, 11)).(*image.NRGBA)
	for i := range src.Pix {
		src.Pix[i] = byte(i * 31)
	}
	for _, mode := range []string{AtlasBC3, AtlasASTC} {
		all, err := EncodeAtlasRegion(src, src.Rect, mode)
		if err != nil || len(all) != 96 {
			t.Fatal(err)
		}
		patch, err := EncodeAtlasRegion(src, image.Rect(9, 3, 17, 11), mode)
		if err != nil || !bytes.Equal(patch[:32], all[16:48]) || !bytes.Equal(patch[32:], all[64:96]) {
			t.Fatal("strided block update", err)
		}
		for _, r := range []image.Rectangle{image.Rect(6, 3, 10, 7), image.Rect(5, 3, 9, 8), image.Rect(1, 3, 5, 7)} {
			if _, err := EncodeAtlasRegion(src, r, mode); err == nil {
				t.Fatal("invalid patch accepted", r)
			}
		}
	}
}
