// Copyright (c) 2015-present Brent Farris. MIT License.

package textures

import (
	"bytes"

	"kaijuengine.com/rendering/loaders/gltfcodec"
)

const ktx2ID = "\xabKTX 20\xbb\r\n\x1a\n"

func IsKTX2(raw []byte) bool {
	return len(raw) >= len(ktx2ID) && string(raw[:len(ktx2ID)]) == ktx2ID
}

func readKTX2(raw []byte) (TextureData, error) {
	// Keep straight alpha and the same color handling as PNG. The material
	// selects the sampling color space. CPU consumers need only the base mip.
	w, h, pixels, err := gltfcodec.DecodeBasisRGBA(raw)
	if err != nil {
		return TextureData{}, err
	}
	return TextureData{
		basis: bytes.Clone(raw), Mem: pixels, Width: w, Height: h,
		InputType: FileFormatKTX2, InternalFormat: TextureInputTypeRgba8,
		Format: TextureColorFormatRgbaUnorm, Type: TextureMemTypeUnsignedByte,
		Dimensions: TextureDimensions2,
	}, nil
}

// HasBlocks reports whether the original data can supply immutable GPU blocks.
func (d *TextureData) HasBlocks() bool { return d.Blocks != nil || d.basis != nil }

// GPUBlocks supplies native 4x4 mip levels and a reader for CPU texels. Keep
// only a compact source for readback after the driver takes the uploaded mips.
// Basis can produce modes and alpha that the opaque Kaiju block decoder does
// not support, so recover its pixels from the original KTX2 container instead.
func (d *TextureData) GPUBlocks(target byte) ([][]byte, func() ([]byte, error)) {
	if c := d.Blocks; c != nil {
		if c.Width != d.Width || c.Height != d.Height {
			return nil, nil
		}
		levels := c.ForGPU(target)
		if len(levels) == 0 {
			return nil, nil
		}
		base := BlockChain{Width: c.Width, Height: c.Height, Encoding: target, Levels: [][]byte{levels[0]}}
		return levels, func() ([]byte, error) { return base.Pixels(0), nil }
	}
	src := d.basis
	if src == nil || d.Width%4 != 0 || d.Height%4 != 0 {
		return nil, nil
	}
	decode := gltfcodec.DecodeBasisBC7
	if target == ASTC {
		decode = gltfcodec.DecodeBasisASTC
	} else if target != BC7 {
		return nil, nil
	}
	w, h, levels, err := decode(src)
	if err != nil || w != d.Width || h != d.Height || len(levels) == 0 {
		return nil, nil
	}
	for i, level := range levels {
		if len(level) != BlockBytes(max(1, w>>i), max(1, h>>i)) {
			return nil, nil
		}
	}
	return levels, func() ([]byte, error) {
		_, _, pixels, err := gltfcodec.DecodeBasisRGBA(src)
		return pixels, err
	}
}
