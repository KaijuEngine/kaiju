// Copyright (c) 2015-present Brent Farris. MIT License.
package textures

import "fmt"

// ColorReader reads texels in row-major order. It keeps straight alpha and
// reports stored channels before any color-space conversion.
func (d TextureData) ColorReader() (func(index int) [4]float32, error) {
	if d.Blocks != nil {
		d.Mem = d.Blocks.Pixels(0)
		d.InternalFormat = TextureInputTypeRgba8
	}
	for _, f := range bakedFormats {
		if f.input != d.InternalFormat {
			continue
		}
		size := f.channels * f.size
		if d.Width <= 0 || d.Height <= 0 || d.Width > len(d.Mem)/size/d.Height {
			return nil, fmt.Errorf("invalid texture dimensions")
		}
		return func(i int) [4]float32 {
			v := f.pixel(d.Mem[i*size:])
			if d.Format == TextureColorFormatLuminance {
				v[1], v[2] = v[0], v[0]
			}
			return v
		}, nil
	}
	return nil, fmt.Errorf("unsupported texel format %v", d.InternalFormat)
}
