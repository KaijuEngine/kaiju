package mesh_terrain

import (
	"errors"
	"slices"

	"kaijuengine.com/matrix"
)

// Missing, overlapping or tiled source UVs need new coordinates. Give
// each face an independent power-of-two tile. Size classes pack from
// largest to smallest in a quadtree, so every mip has aligned boundaries.
// Keep the original index order and copy the complete surface normals to
// the split corners. Projection never depends on a particular world axis.
func (a *ChannelAtlas) tileFaces(src *Mesh, width matrix.Float, limit int) error {
	tooLarge := errors.New("terrain channel atlas exceeds section budget, decrease section triangle limit or increase channel texel width")
	const minTile = 8
	if len(src.Indices) > MaxVertices || len(src.Indices)/3 > (limit/minTile)*(limit/minTile) {
		return tooLarge
	}
	buckets := make(map[int][]int)
	area, smallest := 0, limit
	for i := 0; i < len(src.Indices); i += 3 {
		ids := src.Indices[i : i+3]
		tile := minTile
		for j, id := range ids {
			length := src.Positions[id].Subtract(src.Positions[ids[(j+1)%3]]).Length()
			for matrix.Float(tile/2-1)*width < length {
				tile *= 2
				if tile > limit {
					return tooLarge
				}
			}
		}
		area += tile * tile
		if area > limit*limit {
			return tooLarge
		}
		smallest = min(smallest, tile)
		buckets[tile] = append(buckets[tile], i)
	}
	side := minTile
	for side*side < area {
		side *= 2
	}
	a.allocate(side)
	m := *src
	if len(m.Normals) == 0 {
		m.Normals = nil
		m.RecalculateNormals()
	}
	n := len(m.Indices)
	out := Mesh{
		Pivot: m.Pivot, Sections: slices.Clone(m.Sections),
		Positions: make([]matrix.Vec3, n), Normals: make([]matrix.Vec3, n),
		UVs: make([]matrix.Vec2, n), Indices: make([]uint32, n),
	}
	if len(m.Colors) > 0 {
		out.Colors = make([]matrix.Color, n)
	}
	if len(m.NormalGroups) > 0 {
		out.NormalGroups = make([]uint32, n)
	}
	if len(m.Weights) > 0 {
		out.Weights = make(map[string][]matrix.Float, len(m.Weights))
		for name := range m.Weights {
			out.Weights[name] = make([]matrix.Float, n)
		}
	}
	for k, id := range m.Indices {
		out.Indices[k] = uint32(k)
		out.Positions[k], out.Normals[k] = m.Positions[id], m.Normals[id]
		if len(out.Colors) > 0 {
			out.Colors[k] = m.Colors[id]
		}
		if len(out.NormalGroups) > 0 {
			out.NormalGroups[k] = m.NormalGroups[id]
		}
		for name, values := range m.Weights {
			out.Weights[name][k] = values[id]
		}
	}
	offset := 0
	for tile := side; tile >= smallest; tile /= 2 {
		for _, i := range buckets[tile] {
			// Decode the Morton-order offset to the next free tile.
			ox, oy := 0, 0
			for bit, k := 1, offset; k != 0; bit, k = bit*2, k/4 {
				if k&1 != 0 {
					ox += bit
				}
				if k&2 != 0 {
					oy += bit
				}
			}
			offset += tile * tile
			lo, span := tile/4, tile/2-1
			uv := func(x, y int) matrix.Vec2 {
				return matrix.Vec2{(matrix.Float(ox+x) + .5) / matrix.Float(side), (matrix.Float(oy+y) + .5) / matrix.Float(side)}
			}
			out.UVs[i], out.UVs[i+1], out.UVs[i+2] = uv(lo, lo), uv(lo+span, lo), uv(lo, lo+span)
			planes := a.channelPlanes(&m, m.Indices[i:i+3])
			for y := 0; y < tile; y++ {
				for x := 0; x < tile; x++ {
					// Extrapolate the linear signal into the gutter. This keeps
					// the interpolant on the diagonal continuous under filtering.
					v := matrix.Float(x-lo) / matrix.Float(span)
					w := matrix.Float(y-lo) / matrix.Float(span)
					a.writeTexel(&planes, (oy+y)*side+ox+x, v, w)
				}
			}
		}
	}
	a.Mesh = out
	for smallest > 4 {
		a.downsample(side)
		side /= 2
		smallest /= 2
	}
	return nil
}
