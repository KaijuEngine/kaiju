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
	return readDataPNG(raw, false)
}

func readDataPNG(raw []byte, compact bool) (TextureData, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return TextureData{}, err
	}
	if err := checkDimensions(cfg.Width, cfg.Height); err != nil {
		return TextureData{}, err
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return TextureData{}, err
	}
	// Painted masks are encoded as grayscale PNGs. Retain one byte per
	// texel through upload. Their image view replicates red into green and
	// blue, unlike a data bake explicitly authored as R8.
	if gray, ok := img.(*image.Gray); compact && ok {
		return TextureData{Mem: gray.Pix, Width: cfg.Width, Height: cfg.Height, InputType: FileFormatPng, InternalFormat: TextureInputTypeR8, Format: TextureColorFormatLuminance, Type: TextureMemTypeUnsignedByte}, nil
	}
	dst, ok := img.(*image.NRGBA)
	if !ok {
		dst = image.NewNRGBA(img.Bounds())
		draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Src)
	}
	return TextureData{Mem: dst.Pix, Width: cfg.Width, Height: cfg.Height, InternalFormat: TextureInputTypeRgba8, Format: TextureColorFormatRgbaUnorm, Type: TextureMemTypeUnsignedByte}, nil
}
