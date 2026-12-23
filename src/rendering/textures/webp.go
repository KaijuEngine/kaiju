// Copyright (c) 2015-present Brent Farris. MIT License.

package textures

import (
	"bytes"
	"image"
	"image/png"
	"io"

	"golang.org/x/image/webp"
)

// Web exports may store a smaller, pixel-identical WebP behind the same
// texture ID. Keep both the ordinary PNG and straight-channel bake paths.
func isWebP(raw []byte) bool {
	return len(raw) >= 12 && string(raw[:4]) == "RIFF" && string(raw[8:12]) == "WEBP"
}

func decodeRaster(raw []byte) (image.Image, error) {
	if isWebP(raw) {
		return webp.Decode(bytes.NewReader(raw))
	}
	return png.Decode(bytes.NewReader(raw))
}

func rasterConfig(header []byte, r io.Reader) (image.Config, error) {
	if isWebP(header) {
		return webp.DecodeConfig(r)
	}
	return png.DecodeConfig(r)
}
