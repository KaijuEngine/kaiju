// Copyright (c) 2015-present Brent Farris. MIT License.

package textures

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"strings"

	"kaijuengine.com/matrix"
)

const BakedKTX = "baked-ktx:"

func IsEmbeddedBaked(key string) bool {
	return strings.HasPrefix(key, BakedPNG) || strings.HasPrefix(key, BakedKTX)
}

func EmbedBaked(raw []byte) string {
	prefix := BakedPNG
	if IsKTX(raw) {
		prefix = BakedKTX
	}
	return prefix + base64.StdEncoding.EncodeToString(raw)
}

func EmbeddedBaked(key string) ([]byte, error) {
	if encoded, ok := strings.CutPrefix(key, BakedKTX); ok {
		if len(key) > 128<<20 {
			return nil, errors.New("embedded KTX exceeds 128 MiB")
		}
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, err
		}
		if !IsKTX(raw) {
			return nil, errors.New("invalid embedded KTX header")
		}
		return raw, nil
	}
	return EmbeddedPNG(key)
}

// BakedHeader reads dimensions and storage format without decoding texels.
// The source may be a streaming base64 decoder or an open project file.
func BakedHeader(r io.Reader) (width, height int, format string, err error) {
	var id [12]byte
	if _, err := io.ReadFull(r, id[:]); err != nil {
		return 0, 0, "", err
	}
	r = io.MultiReader(bytes.NewReader(id[:]), r)
	if IsKTX(id[:]) {
		h, err := parseKTX(r)
		return h.w, h.h, h.name, err
	}
	cfg, err := rasterConfig(id[:], r)
	if err != nil {
		return 0, 0, "", err
	}
	format = "rgba8"
	if cfg.ColorModel == color.GrayModel {
		format = "r8"
	}
	return cfg.Width, cfg.Height, format, checkDimensions(cfg.Width, cfg.Height)
}

func BakedInfo(raw []byte) (width, height int, format string, err error) {
	return BakedHeader(bytes.NewReader(raw))
}

func ReadBaked(raw []byte) (TextureData, error) {
	if IsKTX(raw) {
		return readKTX(raw)
	}
	return readDataPNG(raw, true)
}

// EncodeBaked preserves independent linear channels. R and RG encode just
// the leading channels. Keep the RGBA8 path compatible with PNG materials.
func EncodeBaked(format string, width, height int, rgba []float32) ([]byte, error) {
	f := bakedLayout(format)
	if f.channels == 0 {
		return nil, fmt.Errorf("unknown baked texture format %q", format)
	}
	if err := checkDimensions(width, height); err != nil {
		return nil, err
	}
	if len(rgba) != 4*width*height {
		return nil, errors.New("expected four channels per source texel")
	}
	var raw, pixels []byte
	if f.name == "rgba8" {
		pixels = make([]byte, len(rgba))
	} else {
		raw = f.newKTX(width, height)
		pixels = raw[68:]
	}
	for y := range height {
		pos := y * f.stride(width)
		for i := y * width; i < (y+1)*width; i++ {
			for ch := range f.channels {
				x := rgba[i*4+ch]
				switch f.size {
				case 1:
					if !(x >= 0 && x <= 1) {
						return nil, fmt.Errorf("texel %d channel %d (%g) outside linear %s, normalize or choose a float format", i, ch, x, strings.ToUpper(f.name))
					}
					pixels[pos] = byte(x*255 + .5)
				case 2:
					if !(x >= -65504 && x <= 65504) {
						return nil, fmt.Errorf("texel %d channel %d (%g) outside finite binary16", i, ch, x)
					}
					binary.LittleEndian.PutUint16(pixels[pos:], matrix.PackHalf(x))
				case 4:
					if !(x >= -math.MaxFloat32 && x <= math.MaxFloat32) {
						return nil, fmt.Errorf("texel %d channel %d is not finite", i, ch)
					}
					binary.LittleEndian.PutUint32(pixels[pos:], math.Float32bits(x))
				}
				pos += f.size
			}
		}
	}
	if f.name == "rgba8" {
		var buf bytes.Buffer
		err := png.Encode(&buf, &image.NRGBA{Pix: pixels, Stride: width * 4, Rect: image.Rect(0, 0, width, height)})
		return buf.Bytes(), err
	}
	return raw, nil
}

func (f bakedFormat) pixel(data []byte) [4]float32 {
	p := [4]float32{0, 0, 0, 1}
	for i := range f.channels {
		switch f.size {
		case 1:
			p[i] = float32(data[i]) / 255
		case 2:
			p[i] = matrix.UnpackHalf(binary.LittleEndian.Uint16(data[2*i:]))
		case 4:
			p[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:]))
		}
	}
	return p
}

// BakedPixel decodes a GPU readback texel. Missing channels match Vulkan
// sampling defaults, including an opaque alpha for R and RG.
func BakedPixel(format string, data []byte) [4]float32 {
	f := bakedLayout(format)
	if f.channels == 0 || len(data) < f.channels*f.size {
		return [4]float32{}
	}
	return f.pixel(data)
}

func bakedImage(raw []byte) (TextureData, bakedFormat, error) {
	d, err := ReadBaked(raw)
	if err != nil {
		return TextureData{}, bakedFormat{}, err
	}
	for _, f := range bakedFormats {
		if d.InternalFormat == f.input {
			return d, f, nil
		}
	}
	return TextureData{}, bakedFormat{}, errors.New("unsupported texture format")
}

func DecodeBaked(raw []byte) (rgba []float32, width, height int, err error) {
	d, f, err := bakedImage(raw)
	if err != nil {
		return nil, 0, 0, err
	}
	out := make([]float32, d.Width*d.Height*4)
	for i := range d.Width * d.Height {
		p := f.pixel(d.Mem[i*f.channels*f.size:])
		if d.Format == TextureColorFormatLuminance {
			p[1], p[2] = p[0], p[0]
		}
		copy(out[4*i:], p[:])
	}
	return out, d.Width, d.Height, nil
}

// BakedThumbnail clamps HDR channels only for display. A single scalar
// channel is shown as grayscale, preserving the original image size.
func BakedThumbnail(raw []byte) (*image.NRGBA, error) {
	d, f, err := bakedImage(raw)
	if err != nil {
		return nil, err
	}
	if f.name == "rgba8" {
		return &image.NRGBA{Pix: d.Mem, Stride: d.Width * 4, Rect: image.Rect(0, 0, d.Width, d.Height)}, nil
	}
	out := image.NewNRGBA(image.Rect(0, 0, d.Width, d.Height))
	for i := range d.Width * d.Height {
		p := f.pixel(d.Mem[i*f.channels*f.size:])
		if f.channels == 1 {
			p[1], p[2] = p[0], p[0]
		}
		for ch, x := range p {
			out.Pix[4*i+ch] = byte(min(max(x, 0), 1)*255 + .5)
		}
	}
	return out, nil
}
