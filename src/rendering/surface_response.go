// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "kaijuengine.com/matrix"

// Cache a unit diffuse response in the authored UV domain. The identity
// changes when a texture publishes a new snapshot. Placement, lighting,
// vertex colors and instance parameters remain independent of the tile.
type surfaceSource struct {
	base, orm *rayImage
	linear    bool
}

func rayImageAt(m *Material, index int) *rayImage {
	if m == nil || index < 0 || index >= len(m.Textures) || m.Textures[index] == nil {
		return nil
	}
	return m.Textures[index].rayImage
}

// Square-root coding keeps detail in dark reflectors. Convert the authored
// transfer curve once per input byte, outside the per-texel loop.
var surfaceTransfer = func() (lut [2][256]uint32) {
	for i := range 256 {
		x := matrix.Float(i) / 255
		y := x / 12.92
		if x > 0.04045 {
			y = matrix.Pow((x+0.055)/1.055, 2.4)
		}
		lut[0][i] = uint32(matrix.Sqrt(y)*127 + 0.5)
		lut[1][i] = uint32(matrix.Sqrt(x)*127 + 0.5)
	}
	return
}()

func (m *rayMaterials) surfaceTile(src surfaceSource) uint32 {
	if src.base == nil && src.orm == nil {
		return 0
	}
	if offset := m.responses[src]; offset != 0 {
		return offset
	}
	if m.responses == nil {
		m.responses = make(map[surfaceSource]uint32)
	}
	width, height := 1, 1
	for _, img := range []*rayImage{src.base, src.orm} {
		if img != nil {
			width, height = max(width, img.width), max(height, img.height)
		}
	}
	at := uint32(len(m.atlas))
	m.responses[src] = at
	m.atlas = append(m.atlas, uint32(width), uint32(height))
	pixel := func(img *rayImage, x, y int) uint32 {
		if img == nil {
			return 0xffffffff
		}
		return img.pixels[rayTexel(y, height, img.height)*img.width+rayTexel(x, width, img.width)]
	}
	lut := &surfaceTransfer[0]
	if src.linear {
		lut = &surfaceTransfer[1]
	}
	for y := range height {
		for x := range width {
			c := pixel(src.base, x, y)
			orm := pixel(src.orm, x, y)
			ao := ((orm&255)*31 + 127) / 255
			metal := (((orm>>16)&255)*63 + 127) / 255
			v := lut[byte(c)] | lut[byte(c>>8)]<<7 | lut[byte(c>>16)]<<14 | ao<<21 | metal<<26
			m.atlas = append(m.atlas, v)
		}
	}
	return at
}
