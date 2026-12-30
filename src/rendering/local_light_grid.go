// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"math"
	"reflect"
	"slices"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

const (
	localLightHeaderWords = 16
	localLightRecordWords = 28
	localGridCols         = 16
	localGridRows         = 8
	localGridSlices       = 16
	localGridCells        = localGridCols * localGridRows * localGridSlices
	// If lists alone would take more than 16 MiB, use the direct loop.
	// Even this exceptional case retains every visible light.
	localGridMaxIndices = 4 << 20
)

var localLightLayout = newGPUPackPlan(reflect.TypeFor[GPULightInfo]())

// LocalLightGrid owns reusable scratch space for one view. Words begins with
// a 16-word header shared by native and WebGPU shaders. All offsets are in
// uint32 words from the start of the buffer.
//
//	0:    local record count
//	1:    cell table offset, or zero to loop directly over the records
//	2..4: dimensions (X, Y, depth)
//	5..6: float bits of depth scale and bias
//	7:    start of optional shadow data
//	8:    directional slots in the view's global uniforms
//
// Records start at word 16. The last two padding words of each packed
// GPULightInfo carry the source index and optional shadow offset. Cells
// store (first index offset, count) in X-major order, then the index array
// lists local records, never slots from the old fixed-size uniforms.
type LocalLightGrid struct {
	Words       []uint32
	Sources     []int // local record -> source in the complete frame snapshot
	LegacySlots []int // source -> compatibility uniform slot, -1 if absent

	bounds []localGridBounds
	legacy []Light
	// Only visible local lights can require caster tracking. A ray-selected
	// light still needs its raster fallback for materials without ray support.
	hasShadowCaster bool
}

// Legacy supplies a small per-camera selection for features that still
// consume global uniforms (e.g. ray effects). It never filters the source
// used by Build. Preserve authored directional order for sun ownership.
func (g *LocalLightGrid) Legacy(camera cameras.Camera, lights LightsForRender) LightsForRender {
	src := lights.Lights
	g.LegacySlots = slices.Grow(g.LegacySlots[:0], len(src))[:len(src)]
	var at matrix.Vec3
	if camera != nil {
		at = camera.Position()
	}
	type candidate struct {
		source int
		dist   matrix.Float
		id     uint64
	}
	var nearest [MaxLocalLights]candidate
	n := 0
	for i := range src {
		g.LegacySlots[i] = -1
		l := &src[i]
		if !l.IsValid() {
			continue
		}
		key := candidate{source: i, dist: -1}
		if l.Type() != LightTypeDirectional {
			key.dist = l.position.Subtract(at).LengthSquared()
			key.id = l.StableID()
		}
		// Insertion into a small bounded prefix avoids sorting the frame.
		j := n
		for j > 0 {
			prev := nearest[j-1]
			if prev.dist < key.dist || prev.dist == key.dist && prev.id <= key.id {
				break
			}
			j--
		}
		if j < len(nearest) {
			n = min(n+1, len(nearest))
			copy(nearest[j+1:n], nearest[j:n-1])
			nearest[j] = key
		}
	}
	if len(g.legacy) > n {
		clear(g.legacy[n:])
	}
	g.legacy = slices.Grow(g.legacy[:0], n)[:n]
	for slot, key := range nearest[:n] {
		g.LegacySlots[key.source] = slot
		g.legacy[slot] = src[key.source]
	}
	return LightsForRender{Lights: g.legacy, HasChanges: lights.HasChanges, BakedSun: lights.BakedSun}
}

func (g *LocalLightGrid) Record(i int) []uint32 {
	base := localLightHeaderWords + i*localLightRecordWords
	return g.Words[base : base+localLightRecordWords]
}

// SyncLegacy copies the ray pass's signed far-plane marker into the
// corresponding local record, even if cameras chose different subsets.
func (g *LocalLightGrid) SyncLegacy(ubo *GlobalShaderData) {
	for i, source := range g.Sources {
		if source < len(g.LegacySlots) {
			if slot := g.LegacySlots[source]; slot >= 0 {
				g.Record(i)[22] = math.Float32bits(ubo.LightInfos[slot].FarPlane)
			}
		}
	}
}

type localGridBounds struct {
	left, right, bottom, top, near, far int // half-open cell ranges
}

type localGridProjection struct {
	near, far, scale, bias matrix.Float
	ortho                  bool
	xPlanes                [localGridCols + 1]matrix.Float
	yPlanes                [localGridRows + 1]matrix.Float
}

func (p *localGridProjection) prepare(ubo *GlobalShaderData, camera cameras.Camera) {
	p.near, p.far = matrix.Float(camera.NearPlane()), matrix.Float(camera.FarPlane())
	p.ortho = camera.IsOrthographic()
	if !(p.far > p.near) || (!p.ortho && p.near <= 0) {
		return
	}
	first, last := p.near, p.far
	if !p.ortho {
		first, last = matrix.Log2(first), matrix.Log2(last)
	}
	p.scale = localGridSlices / (last - first)
	p.bias = -first * p.scale
	// Use the exact projected view, including temporal jitter and crop.
	clusterPlaneLengths(p.xPlanes[:], &ubo.Projection, 0)
	clusterPlaneLengths(p.yPlanes[:], &ubo.Projection, 1)
}

// Each NDC boundary is a plane in view space. Find the outermost tiles
// touching the sphere without dividing by W near or behind the eye.
func localTileSpan(lengths []matrix.Float, coord, w, radius matrix.Float) (int, int) {
	n := len(lengths) - 1
	step := matrix.Float(2) / matrix.Float(n)
	if coord+w < -radius*lengths[0] || coord-w > radius*lengths[n] {
		return 0, 0
	}
	first, last := 0, n
	for first < last && coord-(matrix.Float(first+1)*step-1)*w > radius*lengths[first+1] {
		first++
	}
	for last > first && coord-(matrix.Float(last-1)*step-1)*w < -radius*lengths[last-1] {
		last--
	}
	return first, last
}

func (p *localGridProjection) project(ubo *GlobalShaderData, l *Light) (localGridBounds, bool) {
	r := matrix.Float(l.EffectiveRange())
	if p.scale == 0 || r <= 0 {
		return localGridBounds{0, localGridCols, 0, localGridRows, 0, localGridSlices}, true
	}
	pos := l.position
	// A spotlight reaches a spherical sector. For a narrow cone the
	// bounding sphere touches the tip and outer rim. For wider cones its
	// center lies on the rim's plane. Legacy ambient fill is omnidirectional.
	if l.Type() == LightTypeSpot && l.outerCutoff > 0 && l.direction.LengthSquared() > 1e-8 &&
		(ubo.SceneSky[3] > 0 || l.ambient == (matrix.Vec3{})) {
		c := min(matrix.Float(1), matrix.Float(l.outerCutoff))
		offset := r * c
		if c*c >= .5 {
			offset = r / (2 * c)
			r = offset
		} else {
			r *= matrix.Sqrt(1 - c*c)
		}
		pos = pos.Add(l.direction.Normal().Scale(offset))
	}
	r += matrix.Tiny * max(1, r)
	center := matrix.Mat4MultiplyVec4(ubo.View, pos.AsVec4WithW(1))
	depth := -center[2]
	lo, hi := max(p.near, depth-r), min(p.far, depth+r)
	if hi < lo {
		return localGridBounds{}, false
	}
	clip := matrix.Mat4MultiplyVec4(ubo.Projection, center)
	x0, x1 := localTileSpan(p.xPlanes[:], clip[0], clip[3], r)
	if x0 == x1 {
		return localGridBounds{}, false
	}
	y0, y1 := localTileSpan(p.yPlanes[:], clip[1], clip[3], r)
	if y0 == y1 {
		return localGridBounds{}, false
	}
	if !p.ortho {
		lo, hi = matrix.Log2(lo), matrix.Log2(hi)
	}
	z0 := max(0, int(lo*p.scale+p.bias-matrix.Tiny))
	z1 := min(localGridSlices, int(hi*p.scale+p.bias+matrix.Tiny)+1)
	return localGridBounds{x0, x1, y0, y1, z0, z1}, z1 > z0
}

// Build consumes all source lights and the view's final camera uniforms.
// Append any shadow records only after this returns.
func (g *LocalLightGrid) Build(ubo *GlobalShaderData, camera cameras.Camera, lights LightsForRender) {
	g.Sources = g.Sources[:0]
	g.bounds = g.bounds[:0]
	g.hasShadowCaster = false
	var p localGridProjection
	indices := 0
	if camera != nil {
		for i := range lights.Lights {
			l := &lights.Lights[i]
			if !l.IsValid() || l.Type() == LightTypeDirectional {
				continue
			}
			if len(g.Sources) == 0 && p.scale == 0 {
				p.prepare(ubo, camera)
			}
			b, visible := p.project(ubo, l)
			if !visible {
				continue
			}
			g.hasShadowCaster = g.hasShadowCaster || l.CastsShadows()
			g.Sources = append(g.Sources, i)
			g.bounds = append(g.bounds, b)
			indices += (b.right - b.left) * (b.top - b.bottom) * (b.far - b.near)
		}
	}
	n := len(g.Sources)
	total := localLightHeaderWords + localLightRecordWords*n
	table := 0
	if n > 4 && indices < n*localGridCells && indices <= localGridMaxIndices {
		table = total
		total += localGridCells*2 + indices
	}
	// Align the optional shadow records to vec4 boundaries.
	size := (total + 3) &^ 3
	g.Words = slices.Grow(g.Words[:0], size)[:size]
	clear(g.Words[total:])
	h := g.Words[:localLightHeaderWords]
	clear(h)
	h[0], h[1] = uint32(n), uint32(table)
	h[2], h[3], h[4] = localGridCols, localGridRows, localGridSlices
	h[5], h[6] = floatWord(p.scale), floatWord(p.bias)
	h[7] = uint32(size)
	for slot := range ubo.LightInfos {
		l := &ubo.LightInfos[slot]
		if l.Type == int32(LightTypeDirectional) && (l.Intensity > 0 || l.Ambient[0] > 0 || l.Ambient[1] > 0 || l.Ambient[2] > 0) {
			h[8] |= 1 << slot
		}
	}
	for i, source := range g.Sources {
		info := lights.Lights[source].transformToGPULightInfo()
		dst := g.Record(i)
		localLightLayout.pack(unsafe.Pointer(&dst[0]), unsafe.Pointer(&info))
		dst[26], dst[27] = uint32(source), 0
	}
	if table != 0 {
		g.fillCells(table)
	}
}

// Prefix sums reserve each cell's contiguous range. Reuse the first pass
// counts as write cursors so no per-cell slices or atomics are required.
func (g *LocalLightGrid) fillCells(table int) {
	cells := g.Words[table : table+localGridCells*2]
	clear(cells)
	for _, b := range g.bounds {
		for z := b.near; z < b.far; z++ {
			for y := b.bottom; y < b.top; y++ {
				row := (z*localGridRows + y) * localGridCols
				for x := b.left; x < b.right; x++ {
					cells[(row+x)*2+1]++
				}
			}
		}
	}
	offset := uint32(table + len(cells))
	for i := 0; i < len(cells); i += 2 {
		cells[i] = offset
		offset += cells[i+1]
		cells[i+1] = 0
	}
	for index, b := range g.bounds {
		for z := b.near; z < b.far; z++ {
			for y := b.bottom; y < b.top; y++ {
				row := (z*localGridRows + y) * localGridCols
				for x := b.left; x < b.right; x++ {
					cell := (row + x) * 2
					g.Words[cells[cell]+cells[cell+1]] = uint32(index)
					cells[cell+1]++
				}
			}
		}
	}
}
