package rendering

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"io/fs"
	"strconv"
	"testing"

	"kaijuengine.com/engine/assets"
)

func TestStockTextStrikes(t *testing.T) {
	db, err := assets.NewFileDatabase("../editor/editor_embedded_content/editor_content/fonts")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cache := NewFontCache(nil, db)
	for _, face := range append(builtInFaces[:], "Press Start 2P") {
		t.Run(string(face), func(t *testing.T) {
			font := cache.requireFace(face)
			if font.strikes == nil {
				t.Fatal("missing hinted glyphs")
			}
			raw, err := db.Read(font.strikes.key)
			if err != nil {
				t.Fatal(err)
			}
			z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
			if err != nil {
				t.Fatal(err)
			}
			for size := 8; size <= 32; size++ {
				key := strconv.Itoa(size)
				metrics, err := fs.ReadFile(z, key+".bin")
				if err != nil {
					t.Fatal(err)
				}
				strike, width, height, err := parseFontStrike(metrics, size)
				if err != nil {
					t.Fatalf("%d px: %v", size, err)
				}
				for r := range font.letters {
					// The loader synthesizes spaces. The shared Regular CSS
					// archive covers a different set beyond printable ASCII.
					if r <= ' ' || r == '\u200b' || r == '\u202f' || r == '\u00a0' || (face == FontRegular && r > '~') {
						continue
					}
					if _, ok := strike.glyphs[r]; !ok {
						t.Fatalf("%d px: missing U+%04X", size, r)
					}
				}
				data, err := fs.ReadFile(z, key+".png")
				if err != nil {
					t.Fatal(err)
				}
				img, err := png.Decode(bytes.NewReader(data))
				mask, ok := img.(*image.Gray)
				if err != nil || !ok || mask.Rect != image.Rect(0, 0, width, height) {
					t.Fatalf("%d px: expected %dx%d grayscale mask, got %T (%v)", size, width, height, img, err)
				}
			}
		})
	}
}

func TestFontStrikeSharedWithBaseFace(t *testing.T) {
	cache := NewFontCache(nil, assets.NewMockDB(map[string][]byte{
		"Test.bin":             testFontBin(t, map[rune]float32{'A': 0.6}),
		"Test.css.bin":         testFontBin(t, map[rune]float32{'A': 0.7}),
		"Test.css.strikes.zip": {1},
	}))
	base, css := cache.requireFace("Test"), cache.requireFace("Test.css")
	if base.strikes == nil || base.strikes != css.strikes {
		t.Fatal("expected one shared strike archive")
	}
	if base.letters['A'].advance != 0.6 || css.letters['A'].advance != 0.7 {
		t.Fatal("sharing masks changed the layout metrics")
	}
}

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
