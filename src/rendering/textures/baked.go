// Copyright (c) 2015-present Brent Farris. MIT License.
package textures

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"strings"
)

// Baked images use unassociated channels. Alpha may be an unrelated data
// channel, so a conversion through image.RGBA would lose RGB at zero alpha.
// Distinct cache keys allow the same asset to be used by legacy UI.
const BakedPNG = "baked-png:"
const BakedData = "baked-data:"

func EmbeddedPNG(key string) ([]byte, error) {
	if !strings.HasPrefix(key, BakedPNG) || len(key) > 128<<20 {
		return nil, errors.New("expected a bounded embedded texture")
	}
	return base64.StdEncoding.DecodeString(key[len(BakedPNG):])
}
func ReadDataPNG(raw []byte) (TextureData, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return TextureData{}, err
	}
	if cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 16<<20 {
		return TextureData{}, errors.New("packed texture exceeds 16 megapixels")
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return TextureData{}, err
	}
	dst, ok := img.(*image.NRGBA)
	if !ok {
		dst = image.NewNRGBA(img.Bounds())
		draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Src)
	}
	return TextureData{Mem: dst.Pix, Width: cfg.Width, Height: cfg.Height, InternalFormat: TextureInputTypeRgba8, Format: TextureColorFormatRgbaUnorm, Type: TextureMemTypeUnsignedByte}, nil
}
