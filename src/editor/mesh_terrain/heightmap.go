package mesh_terrain

import (
	"encoding/binary"
	"fmt"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"strings"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

// RasterExtensions is shared by the file picker and project import scripts.
func RasterExtensions() []string {
	return []string{"png", "jpg", "jpeg", "bmp", "webp", "svg", "ktx", "r16"}
}

// ReadRaster imports a height or brush image. Only raw R16 images need
// explicit dimensions. Bound the encoded input and decoded size separately.
func ReadRaster(r io.Reader, ext string, width, height int) (*Raster, error) {
	const maxBytes = 128 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, fmt.Errorf("height image exceeds 128 MiB")
	}
	if strings.EqualFold(ext, ".r16") {
		return DecodeR16(data, width, height)
	}
	return DecodeHeightmap(data)
}

// DecodeHeightmap preserves the full range of 16-bit grayscale PNGs. Image
// row zero maps to the -Z edge of the terrain. No display gamma is applied.
func DecodeHeightmap(data []byte) (*Raster, error) {
	if textures.IsKTX(data) {
		// Studio data textures contain independent linear channels. Use
		// the first channel directly, preserving signed and HDR heights.
		w, h, format, err := textures.BakedInfo(data)
		if err != nil {
			return nil, err
		}
		if err := checkRasterSize(w, h); err != nil {
			return nil, err
		}
		img, err := textures.ReadBaked(data)
		if err != nil {
			return nil, err
		}
		r := &Raster{Width: w, Height: h, Values: make([]matrix.Float, w*h)}
		stride := textures.BakedPixelBytes(format)
		for i := range r.Values {
			r.Values[i] = matrix.Float(textures.BakedPixel(format, img.Mem[i*stride:])[0])
		}
		return r, nil
	}
	config, _, err := textures.DecodeConfig(data)
	if err != nil {
		return nil, fmt.Errorf("heightmap header: %w", err)
	}
	if err := checkRasterSize(config.Width, config.Height); err != nil {
		return nil, err
	}
	img, _, err := textures.DecodeImage(data)
	if err != nil {
		return nil, fmt.Errorf("heightmap: %w", err)
	}
	r := &Raster{Width: config.Width, Height: config.Height, Values: make([]matrix.Float, config.Width*config.Height)}
	for y := range r.Height {
		for x := range r.Width {
			gray := color.Gray16Model.Convert(img.At(x, y)).(color.Gray16)
			r.Values[y*r.Width+x] = matrix.Float(gray.Y) / 65535
		}
	}
	return r, nil
}

func checkRasterSize(w, h int) error {
	if w < 1 || h < 1 || w > (1<<24)/h {
		return fmt.Errorf("raster dimensions %d x %d must contain 1 to %d samples", w, h, 1<<24)
	}
	return nil
}

// NewRaster creates an empty height or brush image using the same size
// bounds as imported snapshots. Check dimensions before allocating.
func NewRaster(width, height int) (*Raster, error) {
	if err := checkRasterSize(width, height); err != nil {
		return nil, err
	}
	return &Raster{Width: width, Height: height, Values: make([]matrix.Float, width*height)}, nil
}

// DecodeR16 decodes a row-major little-endian unsigned height field.
func DecodeR16(data []byte, width, height int) (*Raster, error) {
	if err := checkRasterSize(width, height); err != nil {
		return nil, err
	}
	if len(data) != width*height*2 {
		return nil, fmt.Errorf("expected %d R16 bytes, got %d", width*height*2, len(data))
	}
	r := &Raster{Width: width, Height: height, Values: make([]matrix.Float, width*height)}
	for i := range r.Values {
		r.Values[i] = matrix.Float(binary.LittleEndian.Uint16(data[i*2:])) / 65535
	}
	return r, nil
}

// Sample bilinearly filters a raster with clamp-to-edge addressing.
func (r *Raster) Sample(u, v matrix.Float) matrix.Float {
	if matrix.IsNaN(u) || matrix.IsNaN(v) {
		return 0
	}
	x := max(0, min(1, u)) * matrix.Float(r.Width-1)
	y := max(0, min(1, v)) * matrix.Float(r.Height-1)
	i, j := int(x), int(y)
	k, l := min(i+1, r.Width-1), min(j+1, r.Height-1)
	fx, fy := x-matrix.Float(i), y-matrix.Float(j)
	return matrix.Lerp(
		matrix.Lerp(r.Values[j*r.Width+i], r.Values[j*r.Width+k], fx),
		matrix.Lerp(r.Values[l*r.Width+i], r.Values[l*r.Width+k], fx), fy)
}
