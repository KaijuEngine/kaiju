// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"errors"
	"slices"

	"kaijuengine.com/matrix"
)

// Address is one corner's unnormalized atlas position and flat chart index.
// Interpolate only Texel. Clamp it to the chart bounds before sampling.
type Address struct {
	Texel matrix.Vec2
	Chart uint32
}

func (c Chart) fits(width, height, gutter int) bool {
	return c.X >= gutter && c.Y >= gutter && c.Width >= 2 && c.Height >= 2 &&
		c.X <= width-gutter-c.Width && c.Y <= height-gutter-c.Height
}

// PackedBounds stores the first and last inclusive interior texels as two
// words. X occupies the low 16 bits of each word, Y the high 16 bits.
func (c Chart) PackedBounds() ([2]uint32, error) {
	if !c.fits(1<<16, 1<<16, 0) {
		return [2]uint32{}, errors.New("charts: unrepresentable bounds")
	}
	return [2]uint32{
		uint32(c.X) | uint32(c.Y)<<16,
		uint32(c.X+c.Width-1) | uint32(c.Y+c.Height-1)<<16,
	}, nil
}

// UnpackBounds decodes texel centers in the same units as Chart.Bounds.
func UnpackBounds(words [2]uint32) (matrix.Vec2, matrix.Vec2) {
	center := func(word uint32) matrix.Vec2 {
		return matrix.Vec2{matrix.Float(word&65535) + .5, matrix.Float(word>>16) + .5}
	}
	return center(words[0]), center(words[1])
}

func checkRects(l Layout, width, height int) error {
	g := l.Gutter
	if width < 4 || height < 4 || width > 16384 || height > 16384 || g < 0 || g > 1 ||
		(g == 0 && (width&(width-1) != 0 || height&(height-1) != 0)) {
		return errors.New("charts: invalid address atlas")
	}
	order := make([]uint32, len(l.Charts))
	for i, c := range l.Charts {
		if !c.fits(width, height, g) || c.axis < 0 || c.axis >= 6 || !(c.Scale[0] > 0 && c.Scale[1] > 0) {
			return errors.New("charts: invalid chart")
		}
		order[i] = uint32(i)
	}
	// Sweep top to bottom. Each column needs only the past allocation's
	// exclusive lower edge, even when the atlas is mostly empty.
	slices.SortFunc(order, func(i, j uint32) int { return l.Charts[i].Y - l.Charts[j].Y })
	end := make([]uint16, width)
	for _, id := range order {
		c := l.Charts[id]
		for x := c.X - g; x < c.X+c.Width+g; x++ {
			if int(end[x]) > c.Y-g {
				return errors.New("charts: overlapping allocations")
			}
			end[x] = uint16(c.Y + c.Height + g)
		}
	}
	return nil
}

// Addresses expands a Build or BuildCompact layout in placement, triangle,
// then corner order. Keep the original placement order and world positions.
// No partial stream is returned if a triangle loses coverage in float32.
func Addresses(objects []Placement, layout Layout, atlasWidth, atlasHeight int) ([]Address, error) {
	const maxFaces = 65536
	if len(objects) == 0 || len(objects) > maxFaces || len(layout.FaceChart) > maxFaces ||
		len(layout.Charts) == 0 || len(layout.Charts) > len(layout.FaceChart) {
		return nil, errors.New("charts: invalid address counts")
	}
	if err := checkRects(layout, atlasWidth, atlasHeight); err != nil {
		return nil, err
	}
	out := make([]Address, 3*len(layout.FaceChart))
	face, positions := 0, 0
	var next uint32
	for _, m := range objects {
		if len(m.Indices) == 0 || len(m.Indices)%3 != 0 || len(m.Indices)/3 > len(layout.FaceChart)-face ||
			len(m.Positions) > 3*maxFaces-positions {
			return nil, errors.New("charts: invalid address mesh")
		}
		positions += len(m.Positions)
		for _, p := range m.Positions {
			for _, v := range p {
				if !(v >= -1e6 && v <= 1e6) {
					return nil, errors.New("charts: invalid position")
				}
			}
		}
		// Build numbers charts on first use. Older placements own all
		// IDs below base, and this placement may not skip any new ID.
		base := next
		for i := 0; i < len(m.Indices); i += 3 {
			id := layout.FaceChart[face]
			if id < base || id > next || id >= uint32(len(layout.Charts)) {
				return nil, errors.New("charts: invalid placement chart")
			}
			if id == next {
				next++
			}
			c := layout.Charts[id]
			lo, hi := c.Bounds()
			tri := out[3*face : 3*face+3]
			var world [3]matrix.Vec3
			for j, idx := range m.Indices[i : i+3] {
				if idx >= uint32(len(m.Positions)) {
					return nil, errors.New("charts: invalid vertex index")
				}
				world[j] = m.Positions[idx]
				q := c.Texel(world[j])
				for k := range q {
					// Scaling an endpoint by (size / extent) can round
					// just above the last center. Bound that error by
					// the span, independent of the atlas offset.
					slack := 2 * matrix.FloatEpsilon * (hi[k] - lo[k])
					if !(q[k] >= lo[k] && q[k] <= hi[k]+slack) {
						return nil, errors.New("charts: corner outside chart")
					}
					q[k] = matrix.Float(float32(min(q[k], hi[k])))
				}
				tri[j] = Address{q, id}
			}
			u := tri[1].Texel.Subtract(tri[0].Texel)
			v := tri[2].Texel.Subtract(tri[0].Texel)
			area := float32(u[0])*float32(v[1]) - float32(u[1])*float32(v[0])
			if direction(world[0], world[1], world[2]) != c.axis || area == 0 || (area < 0) != (c.axis >= 3) {
				return nil, errors.New("charts: invalid mapped winding")
			}
			face++
		}
	}
	if face != len(layout.FaceChart) || int(next) != len(layout.Charts) {
		return nil, errors.New("charts: incomplete address coverage")
	}
	return out, nil
}
