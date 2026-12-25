// Copyright (c) 2015-present Brent Farris. MIT License.

package compression

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/rendering/textures"
)

func TestBlockChain(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i] = byte(i / 4 % 64 * 3)
		img.Pix[i+1] = 100
		img.Pix[i+2] = 51
		img.Pix[i+3] = 255
	}
	c, d, err := encodeBlocks(t.Context(), img, "color", false)
	if err != nil || c == nil {
		t.Fatalf("candidate: %v %v", d, err)
	}
	for _, kind := range []byte{textures.Portable, textures.BC7, textures.ASTC} {
		data := c.Encode(kind)
		decoded, err := textures.ReadImage(data, "")
		if err != nil || len(decoded.Blocks.Levels) != 7 {
			t.Fatalf("decode %d: %v", kind, err)
		}
		if diff := compare(img.Pix, decoded.Mem, false); !diff.acceptable(false) {
			t.Fatalf("%d: %+v", kind, diff)
		}
		if _, err = textures.ParseBlocks(data[:len(data)-1]); err == nil {
			t.Fatal("accepted truncated mip chain")
		}
	}
}
func TestTextureCorpus(t *testing.T) {
	folder := os.Getenv("KAIJU_TEXTURE_CORPUS")
	if folder == "" {
		t.Skip("set KAIJU_TEXTURE_CORPUS to a folder of PNG samples")
	}
	err := filepath.WalkDir(folder, func(name string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".png") {
			return nil
		}
		raw, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		img, err := Raster(raw, 0)
		if err != nil || !img.Opaque() {
			return nil
		}
		c, d, err := encodeBlocks(context.Background(), img, "normal", false)
		t.Logf("%s %v %v %+v", entry.Name(), len(raw), c != nil, d)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
