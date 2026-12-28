package mesh_terrain

import (
	"errors"
	"fmt"
	"image"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/matrix"
)

const MaxBakedChannels = 24

// ChannelAtlas holds one section's render mesh and linear, straight RGBA8
// weight textures. Slot i is component i%4 of Pages[i/4]. Each page starts
// with the full resolution image, followed by progressively smaller mips.
// Clamp the sampler to the edge and to the last supplied mip. A chart must
// never share its filter footprint with a different floor of the terrain.
type ChannelAtlas struct {
	Mesh         Mesh
	Names        []string
	Pages        [][]*image.NRGBA
	PreservedUVs bool
}

// BakeChannels uses the same slot order on every section. Missing channels
// and unused components are zero. Passing nil selects all weights sorted by
// name. A zero texel width defaults to one terrain unit. No source attributes
// are modified. The output uses UV0 and retains the original vertex tint.
func BakeChannels(m *Mesh, names []string, texelWidth matrix.Float) (ChannelAtlas, error) {
	var out ChannelAtlas
	if err := ValidateMesh(m); err != nil {
		return out, err
	}
	if !validNumber(texelWidth) || texelWidth < 0 {
		return out, errors.New("channel texel width must be finite and nonnegative")
	}
	if texelWidth == 0 {
		texelWidth = 1
	}
	if names == nil {
		names = slices.Sorted(maps.Keys(m.Weights))
	}
	if len(names) > MaxBakedChannels {
		return out, fmt.Errorf("select at most %d terrain weight channels", MaxBakedChannels)
	}
	for i, name := range names {
		if strings.TrimSpace(name) == "" || slices.Contains(names[:i], name) {
			return out, fmt.Errorf("empty or duplicate terrain channel %q", name)
		}
	}
	if len(names) == 0 {
		return ChannelAtlas{Mesh: m.Clone(), PreservedUVs: true}, nil
	}
	if len(m.Indices) == 0 {
		return out, errors.New("channel bake needs a surface")
	}
	// Limit texture storage per section, including all mips, to 128 MiB.
	pageCount := (len(names) + 3) / 4
	maxSide := 4096
	for maxSide*maxSide*pageCount*4*4/3 > 128<<20 {
		maxSide /= 2
	}
	out.Names = slices.Clone(names)
	out.Pages = make([][]*image.NRGBA, pageCount)
	if source, size := channelUVLayout(m, texelWidth, maxSide); size > 0 {
		if out.rasterUVs(&source, size) {
			out.Mesh, out.PreservedUVs = source.Clone(), slices.Equal(source.UVs, m.UVs)
			return out, nil
		}
	}
	if err := out.tileFaces(m, texelWidth, maxSide); err != nil {
		return ChannelAtlas{}, err
	}
	return out, nil
}

// GPU material samplers use repeat addressing. A UV of zero would interpolate
// the last and first texels, e.g. wet and dry river banks. Preserve an inset
// source layout exactly. Fit a full-range or tiled layout to texel centers
// on a derived copy. In particular a single grid section should not require
// textures as large as the whole terrain.
func channelUVLayout(m *Mesh, width matrix.Float, limit int) (Mesh, int) {
	if len(m.UVs) == 0 {
		return Mesh{}, 0
	}
	lo, hi := m.UVs[0], m.UVs[0]
	for _, uv := range m.UVs {
		for axis, x := range uv {
			lo[axis] = min(lo[axis], x)
			hi[axis] = max(hi[axis], x)
		}
	}
	span := hi.Subtract(lo)
	if span[0] <= 0 || span[1] <= 0 || !validNumber(span[0]) || !validNumber(span[1]) {
		return Mesh{}, 0
	}
	if size := sourceAtlasSize(m, width, limit); size > 0 {
		edge := matrix.Float(.5) / matrix.Float(size)
		if min(lo[0], lo[1]) >= edge && max(hi[0], hi[1]) <= 1-edge {
			return *m, size
		}
	}
	derived := *m
	derived.UVs = make([]matrix.Vec2, len(m.UVs))
	for i, uv := range m.UVs {
		derived.UVs[i] = matrix.Vec2{(uv[0] - lo[0]) / span[0], (uv[1] - lo[1]) / span[1]}
	}
	size := sourceAtlasSize(&derived, width, limit)
	if size == 0 {
		return Mesh{}, 0
	}
	edge := matrix.Float(.5) / matrix.Float(size)
	for i, uv := range derived.UVs {
		derived.UVs[i] = uv.Scale(1 - 2*edge).Add(matrix.Vec2{edge, edge})
	}
	return derived, size
}

func sourceAtlasSize(m *Mesh, width matrix.Float, limit int) int {
	if len(m.UVs) == 0 {
		return 0
	}
	for _, uv := range m.UVs {
		if min(uv[0], uv[1]) < 0 || max(uv[0], uv[1]) > 1 {
			return 0
		}
	}
	size := 16
	for i := 0; i < len(m.Indices); i += 3 {
		ids := m.Indices[i : i+3]
		u := m.UVs[ids[1]].Subtract(m.UVs[ids[0]])
		v := m.UVs[ids[2]].Subtract(m.UVs[ids[0]])
		area := matrix.Abs(atlasCross(u, v))
		if area == 0 {
			return 0
		}
		for j, a := range ids {
			b := ids[(j+1)%3]
			edge := m.UVs[b].Subtract(m.UVs[a]).Length()
			// Leave room for the filter kernel on both sides of the
			// narrowest altitude, even on heavily subdivided terrain.
			required := max(3*edge/area, m.Positions[b].Subtract(m.Positions[a]).Length()/width/edge)
			for matrix.Float(size) < required {
				size *= 2
				if size > limit {
					return 0
				}
			}
		}
	}
	return size
}

func atlasCross(a, b matrix.Vec2) matrix.Float {
	return a[0]*b[1] - a[1]*b[0]
}

func (a *ChannelAtlas) allocate(side int) {
	for p := range a.Pages {
		a.Pages[p] = []*image.NRGBA{image.NewNRGBA(image.Rect(0, 0, side, side))}
	}
}

// Rasterize at texel centers. The footprint of a bilinear tap extends a texel
// past the edge, so reserve a gutter even when no center is inside it. A
// positive owner identifies a covered pixel, a negative one is a gutter.
func (a *ChannelAtlas) rasterUVs(m *Mesh, side int) bool {
	a.allocate(side)
	owner := make([]int32, side*side)
	// Reject pathological layouts (long overlapping slivers) before spending
	// unbounded time scanning their axis-aligned bounding boxes.
	budget := side * side * 24
	for i := 0; i < len(m.Indices); i += 3 {
		ids := m.Indices[i : i+3]
		p, q, r := m.UVs[ids[0]].Scale(matrix.Float(side)), m.UVs[ids[1]].Scale(matrix.Float(side)), m.UVs[ids[2]].Scale(matrix.Float(side))
		u, v := q.Subtract(p), r.Subtract(p)
		area := atlasCross(u, v)
		if area == 0 {
			return false
		}
		x0, x1 := max(0, int(min(p[0], q[0], r[0]))-1), min(side, int(max(p[0], q[0], r[0]))+2)
		y0, y1 := max(0, int(min(p[1], q[1], r[1]))-1), min(side, int(max(p[1], q[1], r[1]))+2)
		budget -= (x1 - x0) * (y1 - y0)
		if budget < 0 {
			return false
		}
		margin := func(d matrix.Vec2) matrix.Float { return (matrix.Abs(d[0]) + matrix.Abs(d[1])) / matrix.Abs(area) }
		ma, mb, mc := margin(v.Subtract(u)), margin(v), margin(u)
		planes := a.channelPlanes(m, ids)
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				d := matrix.Vec2{matrix.Float(x) + .5 - p[0], matrix.Float(y) + .5 - p[1]}
				wb, wc := atlasCross(d, v)/area, atlasCross(u, d)/area
				wa := 1 - wb - wc
				if wa < -ma || wb < -mb || wc < -mc {
					continue
				}
				pixel := y*side + x
				prev := owner[pixel]
				interior := min(wa, wb, wc)
				if prev != 0 {
					start := (max(prev, -prev) - 1) * 3
					other := m.Indices[start : start+3]
					// Disconnected sheets, even with identical UVs, cannot
					// share a texel. A folded chart can overlap itself too.
					if !slices.Contains(other, ids[0]) && !slices.Contains(other, ids[1]) && !slices.Contains(other, ids[2]) {
						return false
					}
					if prev > 0 {
						if interior > .00001 {
							return false
						}
						continue
					}
				}
				owner[pixel] = int32(i/3 + 1)
				if interior < -0.00001 {
					owner[pixel] *= -1
					wa, wb, wc = max(0, wa), max(0, wb), max(0, wc)
					sum := wa + wb + wc
					wb, wc = wb/sum, wc/sum
				}
				a.writeTexel(&planes, pixel, wb, wc)
			}
		}
	}
	// A completely covered grid can safely reduce to one texel. With a
	// partial chart the next bilinear footprint could reach past the gutter.
	if slices.ContainsFunc(owner, func(id int32) bool { return id <= 0 }) {
		return true
	}
	for side > 1 {
		a.downsample(side)
		side /= 2
	}
	return true
}

// Interpolate differences from a corner so a constant half-weight stays
// exactly 0.5 before UNORM rounding. Resolve channel names once per face.
func (a *ChannelAtlas) channelPlanes(m *Mesh, ids []uint32) (planes [MaxBakedChannels]matrix.Vec3) {
	for i, name := range a.Names {
		values := m.Weights[name]
		if values == nil {
			continue
		}
		base := matrix.Clamp(values[ids[0]], 0, 1)
		planes[i] = matrix.Vec3{base, matrix.Clamp(values[ids[1]], 0, 1) - base, matrix.Clamp(values[ids[2]], 0, 1) - base}
	}
	return planes
}

func (a *ChannelAtlas) writeTexel(planes *[MaxBakedChannels]matrix.Vec3, pixel int, v, w matrix.Float) {
	for i := range a.Names {
		p := planes[i]
		value := p[0] + v*p[1] + w*p[2]
		a.Pages[i/4][0].Pix[4*pixel+i%4] = byte(matrix.Clamp(value, 0, 1)*255 + .5)
	}
}

func (a *ChannelAtlas) downsample(side int) {
	for p, levels := range a.Pages {
		src := levels[len(levels)-1].Pix
		dst := image.NewNRGBA(image.Rect(0, 0, side/2, side/2))
		for y := 0; y < side/2; y++ {
			for x := 0; x < side/2; x++ {
				for c := 0; c < 4; c++ {
					k := (y*2*side+x*2)*4 + c
					sum := int(src[k]) + int(src[k+4]) + int(src[k+4*side]) + int(src[k+4*side+4])
					dst.Pix[(y*side/2+x)*4+c] = byte((sum + 2) / 4)
				}
			}
		}
		a.Pages[p] = append(levels, dst)
	}
}
