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
		if img.Format != textures.TextureColorFormatLuminance {
			r.Colors = make([]matrix.Color, w*h)
		}
		for i := range r.Values {
			p := textures.BakedPixel(format, img.Mem[i*stride:])
			r.Values[i] = matrix.Float(p[0])
			if len(r.Colors) > 0 {
				r.Colors[i] = matrix.Color(p)
			}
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
	if config.ColorModel != color.GrayModel && config.ColorModel != color.Gray16Model {
		r.Colors = make([]matrix.Color, len(r.Values))
	}
	for y := range r.Height {
		for x := range r.Width {
			pixel := img.At(x, y)
			gray := color.Gray16Model.Convert(pixel).(color.Gray16)
			i := y*r.Width + x
			r.Values[i] = matrix.Float(gray.Y) / 65535
			if len(r.Colors) > 0 {
				// Preserve hidden RGB in fully transparent PNG texels.
				if p, ok := pixel.(color.NRGBA); ok {
					r.Colors[i] = matrix.Color{float32(p.R) / 255, float32(p.G) / 255, float32(p.B) / 255, float32(p.A) / 255}
				} else {
					p := color.NRGBA64Model.Convert(pixel).(color.NRGBA64)
					r.Colors[i] = matrix.Color{float32(p.R) / 65535, float32(p.G) / 65535, float32(p.B) / 65535, float32(p.A) / 65535}
				}
			}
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
	return r.sampleComponent(u, v, -1)
}

// Pixel supplies the natural grayscale fallback for older scalar-only
// snapshots and R16 input. The index is zero-based.
func (r *Raster) Pixel(i int) matrix.Color {
	if len(r.Colors) > 0 {
		return r.Colors[i]
	}
	h := float32(r.Values[i])
	return matrix.Color{h, h, h, 1}
}

func textureIndex(component string) int {
	switch component {
	case "red":
		return 0
	case "green":
		return 1
	case "blue":
		return 2
	case "alpha":
		return 3
	}
	return -1
}

func (op *Operation) SampleTexture(u, v matrix.Float) matrix.Float {
	return op.Raster.sampleComponent(u, v, textureIndex(op.TextureComponent))
}

func (op *Operation) TextureCoverage(u, v matrix.Float) matrix.Float {
	if op.coverageRaster != nil {
		return matrix.Clamp(op.coverageRaster.sampleComponent(u, v, textureIndex(op.AlphaComponent)), 0, 1)
	}
	if !op.AlphaCoverage {
		return 1
	}
	return matrix.Clamp(op.Raster.sampleComponent(u, v, 3), 0, 1)
}

func (r *Raster) sampleComponent(u, v matrix.Float, component int) matrix.Float {
	if matrix.IsNaN(u) || matrix.IsNaN(v) {
		return 0
	}
	x := max(0, min(1, u)) * matrix.Float(r.Width-1)
	y := max(0, min(1, v)) * matrix.Float(r.Height-1)
	i, j := int(x), int(y)
	k, l := min(i+1, r.Width-1), min(j+1, r.Height-1)
	fx, fy := x-matrix.Float(i), y-matrix.Float(j)
	if component >= 0 {
		if len(r.Colors) > 0 {
			at := func(index int) matrix.Float { return matrix.Float(r.Colors[index][component]) }
			return matrix.Lerp(matrix.Lerp(at(j*r.Width+i), at(j*r.Width+k), fx), matrix.Lerp(at(l*r.Width+i), at(l*r.Width+k), fx), fy)
		}
		if component == 3 {
			return 1
		}
	}
	return matrix.Lerp(
		matrix.Lerp(r.Values[j*r.Width+i], r.Values[j*r.Width+k], fx),
		matrix.Lerp(r.Values[l*r.Width+i], r.Values[l*r.Width+k], fx), fy)
}
