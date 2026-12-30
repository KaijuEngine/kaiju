// Copyright (c) 2015-present Brent Farris. MIT License.

package textures

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Studio writes the uncompressed little-endian KTX 1 subset defined at
// https://registry.khronos.org/KTX/specs/1.0/ktxspec.v1.html. A single 2D
// level is sufficient. The renderer generates mips with the chosen filter.
// glType, glFormat and glInternalFormat are file constants, independent of
// the selected graphics API.
const ktxID = "\xabKTX 11\xbb\r\n\x1a\n"

type bakedFormat struct {
	name                         string
	channels, size               int
	glType, glFormat, glInternal uint32
	input                        InputType
	color                        ColorFormat
}

var bakedFormats = [...]bakedFormat{
	{"r8", 1, 1, 0x1401, 0x1903, 0x8229, TextureInputTypeR8, TextureColorFormatRUnorm},
	{"rg8", 2, 1, 0x1401, 0x8227, 0x822b, TextureInputTypeRg8, TextureColorFormatRgUnorm},
	{"rgba8", 4, 1, 0x1401, 0x1908, 0x8058, TextureInputTypeRgba8, TextureColorFormatRgbaUnorm},
	{"r16f", 1, 2, 0x140b, 0x1903, 0x822d, TextureInputTypeR16F, TextureColorFormatRFloat},
	{"rg16f", 2, 2, 0x140b, 0x8227, 0x822f, TextureInputTypeRg16F, TextureColorFormatRgFloat},
	{"rgba16f", 4, 2, 0x140b, 0x1908, 0x881a, TextureInputTypeRgba16F, TextureColorFormatRgbaFloat},
	{"rgba32f", 4, 4, 0x1406, 0x1908, 0x8814, TextureInputTypeRgba32F, TextureColorFormatRgbaFloat},
}

func IsKTX(raw []byte) bool {
	return len(raw) >= len(ktxID) && string(raw[:len(ktxID)]) == ktxID
}

func bakedLayout(name string) bakedFormat {
	if name == "" {
		name = "rgba8"
	}
	for _, f := range bakedFormats {
		if f.name == name {
			return f
		}
	}
	return bakedFormat{}
}

func BakedPixelBytes(format string) int {
	f := bakedLayout(format)
	return f.channels * f.size
}

// BakedChannels returns the number of stored channels, or zero for an unknown format.
func BakedChannels(format string) int { return bakedLayout(format).channels }

// EncodeLinearRGBA8 stores four independent data channels without gamma
// conversion or alpha premultiplication, even in a standard Stage texture slot.
func EncodeLinearRGBA8(w, h int, pixels []byte) ([]byte, error) {
	if err := checkDimensions(w, h); err != nil {
		return nil, err
	}
	if len(pixels) != w*h*4 {
		return nil, errors.New("expected four bytes per texel")
	}
	data := bakedLayout("rgba8").newKTX(w, h)
	copy(data[68:], pixels)
	return data, nil
}

func checkDimensions(w, h int) error {
	if w <= 0 || h <= 0 || w > 8192 || h > 8192 || w*h > 16<<20 {
		return errors.New("baked texture dimensions must be 1..8192 and at most 16 megapixels")
	}
	return nil
}

func (f bakedFormat) stride(w int) int { return (w*f.channels*f.size + 3) &^ 3 }

func (f bakedFormat) newKTX(w, h int) []byte {
	n := f.stride(w) * h
	raw := make([]byte, 0, 68+n)
	raw = append(raw, ktxID...)
	for _, v := range [...]uint32{
		0x04030201, f.glType, uint32(f.size), f.glFormat, f.glInternal, f.glFormat,
		uint32(w), uint32(h), 0, 0, 1, 1, 0, uint32(n),
	} {
		raw = binary.LittleEndian.AppendUint32(raw, v)
	}
	return raw[:cap(raw)]
}

type ktxHeader struct {
	bakedFormat
	w, h, offset int
}

func parseKTX(r io.Reader) (ktxHeader, error) {
	var empty ktxHeader
	var raw [64]byte
	if _, err := io.ReadFull(r, raw[:]); err != nil {
		return empty, err
	}
	field := func(at int) uint32 { return binary.LittleEndian.Uint32(raw[at:]) }
	if !IsKTX(raw[:]) || field(12) != 0x04030201 || field(44) != 0 || field(48) != 0 || field(52) != 1 || field(56) > 1 {
		return empty, errors.New("expected a little-endian 2D KTX with one level")
	}
	w, h := int(field(36)), int(field(40))
	if err := checkDimensions(w, h); err != nil {
		return empty, err
	}
	metadata := field(60)
	if metadata > 1<<20 || metadata%4 != 0 {
		return empty, errors.New("invalid KTX metadata size")
	}
	if metadata > 0 {
		if _, err := io.CopyN(io.Discard, r, int64(metadata)); err != nil {
			return empty, err
		}
	}
	var count [4]byte
	if _, err := io.ReadFull(r, count[:]); err != nil {
		return empty, err
	}
	for _, f := range bakedFormats {
		if field(16) == f.glType && field(20) == uint32(f.size) && field(24) == f.glFormat && field(28) == f.glInternal && field(32) == f.glFormat {
			if binary.LittleEndian.Uint32(count[:]) != uint32(f.stride(w)*h) {
				return empty, errors.New("incorrect KTX image size")
			}
			return ktxHeader{f, w, h, 68 + int(metadata)}, nil
		}
	}
	return empty, errors.New("unsupported KTX texture format")
}

func readKTX(raw []byte) (TextureData, error) {
	k, err := parseKTX(bytes.NewReader(raw))
	if err != nil {
		return TextureData{}, err
	}
	stride := k.stride(k.w)
	if len(raw)-k.offset != stride*k.h {
		return TextureData{}, errors.New("KTX payload size mismatch")
	}
	mem := raw[k.offset:]
	// KTX rows are four-byte aligned. Vulkan's zero bufferRowLength
	// addresses tightly packed texels, including on odd-width images.
	if row := k.w * k.channels * k.size; row != stride {
		packed := make([]byte, row*k.h)
		for y := range k.h {
			copy(packed[y*row:], mem[y*stride:y*stride+row])
		}
		mem = packed
	}
	typ := TextureMemTypeUnsignedByte
	if k.size == 2 {
		typ = TextureMemTypeHalfFloat
		for i := 0; i < len(mem); i += 2 {
			if binary.LittleEndian.Uint16(mem[i:])&0x7c00 == 0x7c00 {
				return TextureData{}, fmt.Errorf("nonfinite KTX half at byte %d", i)
			}
		}
	} else if k.size == 4 {
		typ = TextureMemTypeFloat
		for i := 0; i < len(mem); i += 4 {
			if binary.LittleEndian.Uint32(mem[i:])&0x7f800000 == 0x7f800000 {
				return TextureData{}, fmt.Errorf("nonfinite KTX float at byte %d", i)
			}
		}
	}
	return TextureData{Mem: mem, Width: k.w, Height: k.h, InputType: FileFormatKTX, InternalFormat: k.input, Format: k.color, Type: typ}, nil
}
