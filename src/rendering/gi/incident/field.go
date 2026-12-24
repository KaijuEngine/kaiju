// Copyright (c) 2015-present Brent Farris. MIT License.

// Package incident computes diffuse irradiance divided by pi on
// fixed, opaque triangles. A Field owns its geometry and all visibility links.
// Rebuild after changing geometry or material. Camera changes need no work.
package incident

import (
	"errors"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/tinybvh"
)

// Triangle reflects on the side pointed to by (P1-P0) cross (P2-P0).
// Both sides block. Albedo is effective linear diffuse reflectance.
type Triangle struct {
	P      [3]matrix.Vec3
	Albedo matrix.Vec3
}

type SourceKind uint8

const (
	PointSource SourceKind = iota
	DirectionalSource
	SpotSource
)

// Point keeps the original point-only API source-compatible for keyed literals.
type Point = Source

// Radiance is linear light color times intensity. Direction points away
// from the emitter. Spot cutoffs are cosines, just as in the PBR shader.
// Directional position is ignored, including camera-relative CSM offsets.
// Pass ClusterRange
// only for clustered lighting, or zero for unbounded lights.
type Source struct {
	Position, Radiance                        matrix.Vec3
	Constant, Linear, Quadratic, ClusterRange matrix.Float
	Kind                                      SourceKind
	Direction                                 matrix.Vec3
	Cutoff, OuterCutoff                       matrix.Float
}

type surface struct {
	normal, lift, reflectance matrix.Vec3
}

type hit struct {
	position matrix.Vec3
	face     uint32
}

// Field must be updated serially. The zero value is uninitialized.
type Field struct {
	tree       *tinybvh.BVH
	center     matrix.Vec3
	surfaces   []surface
	hits       []hit
	sampled    []matrix.Vec3
	counts     []uint16
	seams      []uint16
	padding    []chartPad
	cache      *donorCache
	directions int
	values     []matrix.Vec3
	lights     []Point
	emitted    []matrix.Vec3
	emit       func(face int, u, v matrix.Float) matrix.Vec3
	valid      bool
}

func within(v matrix.Vec3, lo, hi matrix.Float) bool {
	for _, x := range v {
		if !(x >= lo && x <= hi) {
			return false
		}
	}
	return true
}

// New captures a geometry snapshot in local world coordinates within ±1e6.
// Each triangle has gi.Stride(n) sites, each with directions cosine samples.
// The ray cap bounds the visibility table to 16 MiB at float32 precision.
func New(faces []Triangle, n, directions int) (*Field, error) {
	return NewSampled(faces, n, directions, nil)
}

// NewSampled resolves spatially varying donor reflectance at each visible
// front hit. If non-nil, sample replaces Triangle.Albedo with a linear RGB
// value in [0,1] at P0 + u*(P1-P0) + v*(P2-P0). It must be safe for
// concurrent use during construction. Only the results are retained.
// Sampled materials require an additional Vec3 per visibility ray.
func NewSampled(faces []Triangle, n, directions int, sample func(face int, u, v matrix.Float) matrix.Vec3) (*Field, error) {
	if n < 1 || n > 128 || len(faces) > (1<<16)/gi.Stride(n) {
		return nil, errors.New("incident: invalid geometry or sampling settings")
	}
	levels := make([]uint8, len(faces))
	for i := range levels {
		levels[i] = uint8(n)
	}
	return NewSampledLevels(faces, levels, directions, sample)
}

func sceneCenter(faces []Triangle) (matrix.Vec3, error) {
	// Keep precision proportional to the local scene size. A large world
	// translation must not move an offset ray origin through a nearby wall.
	lo, hi := faces[0].P[0], faces[0].P[0]
	for _, face := range faces {
		for _, p := range face.P {
			if !within(p, -1e6, 1e6) {
				return matrix.Vec3{}, errors.New("incident: invalid position")
			}
			lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
		}
	}
	return lo.Add(hi).Scale(.5), nil
}

// NewSampledLevels works like NewSampled with a subdivision count for each
// face. Pack gi.Stride(levels[i]) sites per face without padding. Connected
// coplanar faces must have matching levels, as returned by AdaptiveLevels.
func NewSampledLevels(faces []Triangle, levels []uint8, directions int, sample func(face int, u, v matrix.Float) matrix.Vec3) (*Field, error) {
	return newField(faces, levels, directions, sample, false, false)
}

func newField(faces []Triangle, levels []uint8, directions int, sample func(face int, u, v matrix.Float) matrix.Vec3, area, refined bool) (*Field, error) {
	return buildField(faces, levels, directions, sample, area, refined, 0, false)
}

func buildField(faces []Triangle, levels []uint8, directions int, sample func(face int, u, v matrix.Float) matrix.Vec3, area, refined bool, cell matrix.Float, guided bool) (*Field, error) {
	return buildSources(faces, levels, directions, sample, area, refined, cell, guided, nil)
}

func buildSources(faces []Triangle, levels []uint8, directions int, sample func(face int, u, v matrix.Float) matrix.Vec3, area, refined bool, cell matrix.Float, guided bool, emit func(int, matrix.Float, matrix.Float) matrix.Vec3) (*Field, error) {
	if len(faces) == 0 || len(faces) != len(levels) || len(faces) > (1<<16)/3 || directions < 1 || directions > 4096 {
		return nil, errors.New("incident: invalid geometry or sampling settings")
	}
	size := 0
	offsets := make([]int, len(faces))
	for i, level := range levels {
		if level < 1 || level > 128 {
			return nil, errors.New("incident: invalid subdivision count")
		}
		offsets[i] = size
		size += gi.Stride(int(level))
		if size > 1<<16 || size > (1<<20)/directions {
			return nil, errors.New("incident: exceeds 65536 sites or 1048576 visibility rays")
		}
	}
	center, err := sceneCenter(faces)
	if err != nil {
		return nil, err
	}
	verts := make([]matrix.Vec3, 0, len(faces)*3)
	surfaces := make([]surface, len(faces))
	for i, face := range faces {
		a, b, c := face.P[0].Subtract(center), face.P[1].Subtract(center), face.P[2].Subtract(center)
		norm := b.Subtract(a).Cross(c.Subtract(a))
		if norm.LengthSquared() < 1e-20 || sample == nil && !within(face.Albedo, 0, 1) {
			return nil, errors.New("incident: degenerate face or invalid reflectance")
		}
		norm.Normalize()
		scale := norm.Abs().Dot(matrix.Vec3Max(a.Abs(), b.Abs(), c.Abs()))
		surfaces[i] = surface{norm, norm.Scale(max(1e-6, scale*16*matrix.FloatEpsilon)), face.Albedo}
		verts = append(verts, a, b, c)
	}
	edges := coplanarEdges(faces, func(i int) matrix.Vec3 { return surfaces[i].normal })
	for _, e := range edges {
		if levels[e.a/3] != levels[e.b/3] {
			return nil, errors.New("incident: incompatible subdivisions at shared edge")
		}
	}
	tree, err := tinybvh.New(verts, nil, tinybvh.Options{Layout: tinybvh.Wide8})
	if err != nil {
		return nil, err
	}
	f := &Field{
		tree: tree, center: center, surfaces: surfaces, directions: directions,
		counts: make([]uint16, size),
		values: make([]matrix.Vec3, size),
	}
	if emit != nil {
		f.emit = emit
		f.emitted = make([]matrix.Vec3, size)
	}
	// A compact field retains only a bounded window of rows during
	// construction. Traces are consumed in deterministic site order.
	if cell != 0 {
		f.cache = &donorCache{rows: make([]donorRow, size)}
		f.hits = make([]hit, coldRows(size, directions, len(faces), guided)*directions)
	} else {
		f.hits = make([]hit, size*directions)
	}
	if sample != nil || area {
		f.sampled = make([]matrix.Vec3, len(f.hits))
	}
	var patches []areaPatch
	if area {
		patches = donorPatches(verts, edges, refined)
		if guided && len(patches) <= 512 {
			for i := range patches {
				patches[i].guided = true
			}
		}
	}
	origins := make([]matrix.Vec3, size)
	var invalid atomic.Bool
	var compact *donorBuilder
	if cell != 0 {
		compact = newDonorBuilder(f, f.cache, cell)
	}
	trace := func(first, end int) {
		proposals := make([]areaProposal, len(patches))
		for face := first; face < end; face++ {
			if !f.build(verts, origins, face, int(levels[face]), offsets[face], sample, patches, proposals, nil, compact) {
				invalid.Store(true)
				return
			}
		}
	}
	if compact == nil {
		parallel(len(faces), trace)
	} else {
		if len(f.hits) == directions {
			trace(0, len(faces))
		} else if !compact.traceBatches(verts, origins, levels, offsets, sample, patches) {
			invalid.Store(true)
		}
		if compact.err != nil {
			return nil, compact.err
		}
		f.hits, f.sampled, f.counts = nil, nil, nil
		f.cache.radiance = make([]matrix.Vec3, len(f.cache.donors))
	}
	if invalid.Load() {
		return nil, errors.New("incident: invalid sampled reflectance or emission")
	}
	f.emit = nil // never keep references to builder material data
	if f.emitted != nil && !slices.ContainsFunc(f.emitted, func(x matrix.Vec3) bool { return x != (matrix.Vec3{}) }) {
		f.emitted = nil
	}
	f.buildSeams(edges, origins, levels, offsets)
	if refined {
		f.buildPadding(faces, levels, offsets)
	}
	return f, nil
}

func parallel(size int, run func(int, int)) {
	// A lit receiver can have no incident links, e.g. an isolated plane.
	if size == 0 {
		return
	}
	workers := min(4, runtime.GOMAXPROCS(0), size)
	var group sync.WaitGroup
	for w := 1; w < workers; w++ {
		group.Go(func() { run(w*size/workers, (w+1)*size/workers) })
	}
	run(0, size/workers)
	group.Wait()
}

func (f *Field) build(verts, origins []matrix.Vec3, face, n, offset int, sample func(int, matrix.Float, matrix.Float) matrix.Vec3, patches []areaPatch, proposals []areaProposal, openings *openingIndex, compact *donorBuilder) bool {
	p := verts[face*3:]
	a := p[0]
	u, v := p[1].Subtract(a), p[2].Subtract(a)
	s := f.surfaces[face]
	tangent := s.normal.Orthogonal().Normal()
	bitangent := s.normal.Cross(tangent)
	for i := 0; i <= n; i++ {
		// A trace window can start or end in the middle of a face.
		start := offset + gi.Index(n, i, 0)
		for j := max(0, -start); j < min(n-i+1, len(origins)-start); j++ {
			local := gi.Index(n, i, j)
			site := offset + local
			x, y, size := matrix.Float(i), matrix.Float(j), matrix.Float(n)
			// Keep boundary samples just inside their own face at a seam.
			if i == 0 || j == 0 || i+j == n {
				x += .01
				y += .01
				size += .03
			}
			origin := a.Add(u.Scale(x / size)).Add(v.Scale(y / size)).Add(s.lift)
			origins[site] = origin
			// Rotate a Fibonacci disk per site. Equal projected areas give
			// equal cosine weights. World state never depends on a frame seed.
			// Match the uniform control at this resolution even when another
			// face uses a different number of sites before this one.
			seed := face*gi.Stride(n) + local
			phase := matrix.Float((uint32(seed)*0x9e3779b9)>>8) * (2 * math.Pi / (1 << 24))
			cosine := f.directions
			if patches != nil {
				cosine = f.allocateArea(origin, face, patches, proposals, openings)
				for k, prop := range proposals {
					if prop.count == 0 || patches[k].other < k {
						continue
					}
					for i := range prop.count {
						var d matrix.Vec3
						var cell *areaCell
						if prop.compact {
							c := prop.domain.cell(i, prop.count)
							cell = &c
							d = c.center.Subtract(origin)
						} else {
							d = prop.domain.point(i, prop.count).Subtract(origin)
						}
						if s.normal.Dot(d) > 0 && !f.link(verts, site, origin, d, s.normal, sample, patches, proposals, cosine, k, cell) {
							return false
						}
					}
				}
			}
			for ray := range cosine {
				r2 := (matrix.Float(ray) + .5) / matrix.Float(cosine)
				radius := matrix.Sqrt(r2)
				d := tangent.Scale(radius * matrix.Cos(phase)).Add(bitangent.Scale(radius * matrix.Sin(phase))).Add(s.normal.Scale(matrix.Sqrt(1 - r2)))
				phase += 2.39996322973
				if !f.link(verts, site, origin, d, s.normal, sample, patches, proposals, cosine, -1, nil) {
					return false
				}
			}
			if compact != nil && !compact.storeRows(site, site+1, f.hits, f.sampled) {
				return false
			}
		}
	}
	return true
}

func (f *Field) link(verts []matrix.Vec3, site int, origin, d, normal matrix.Vec3, sample func(int, matrix.Float, matrix.Float) matrix.Vec3, patches []areaPatch, proposals []areaProposal, cosine, target int, cell *areaCell) bool {
	h, ok := f.tree.Intersect(tinybvh.Ray{Origin: origin, Direction: d, Limit: matrix.FloatMax})
	if !ok || f.surfaces[h.Prim].normal.Dot(d) >= 0 {
		return true
	}
	if target >= 0 && int(h.Prim) != target && int(h.Prim) != patches[target].other {
		return true // Blocked. Never credit an intervening surface with a different proposal's weight.
	}
	// Reconstruct on the actual donor plane, independent of the
	// receiving lattice. The light ray will start just above it.
	q := verts[h.Prim*3:]
	point := q[0].Add(q[1].Subtract(q[0]).Scale(h.U)).Add(q[2].Subtract(q[0]).Scale(h.V))
	index := int(f.counts[site])
	if f.cache == nil {
		index += site * f.directions
	}
	f.hits[index] = hit{point, h.Prim}
	if f.sampled != nil {
		albedo := f.surfaces[h.Prim].reflectance
		if sample != nil {
			albedo = sample(int(h.Prim), h.U, h.V)
			if !within(albedo, 0, 1) {
				return false
			}
		}
		if patches != nil {
			donor := f.surfaces[h.Prim].normal
			area, count := proposals[h.Prim].domain.area, proposals[h.Prim].count
			var weight matrix.Float
			if cell != nil {
				weight = cell.weight(origin, normal, donor, area, count, cosine)
			} else {
				weight = areaWeight(point.Subtract(origin), normal, donor, area, count, cosine)
			}
			if f.emit != nil {
				// Emission is outgoing radiance. The area weight already
				// includes the receiver's cosine/pi. Neither emitter albedo
				// nor a second donor BRDF belongs in this contribution.
				e := f.emit(int(h.Prim), h.U, h.V)
				if !within(e, 0, 1e12) {
					return false
				}
				f.emitted[site].AddAssign(e.Scale(weight))
			}
			albedo.ScaleAssign(weight * matrix.Float(f.directions))
		}
		f.sampled[index] = albedo
	}
	f.counts[site]++
	return true
}

// Update returns a borrowed read-only slice in face then gi.Index order.
// Apply the receiver's diffuse reflectance exactly once in material shading.
// Refined charts can include padding in buried texels. These values are for
// display reconstruction, never input to a further transport iteration.
// Invalid inputs leave the last successful solution intact.
func (f *Field) Update(lights []Point) ([]matrix.Vec3, bool, error) {
	return f.update(lights, false, false)
}

// Advance takes one temporal step for a small displacement of a single
// unchanged point source. The first stationary call settles all orders.
// A single light returning after blackout can reuse its exact full solution
// after checking the freshly gathered first order, including any emission.
// Use Update for an exact solve. Both methods immediately clear a blackout.
func (f *Field) Advance(lights []Point) ([]matrix.Vec3, bool, error) {
	return f.update(lights, true, false)
}

// Confirm checks an Advance performed early against the final light list
// before publication in the same frame. A changed list forces a fresh solve.
func (f *Field) Confirm(lights []Point) ([]matrix.Vec3, bool, error) {
	return f.update(lights, false, true)
}

func (f *Field) update(lights []Point, advance, confirm bool) ([]matrix.Vec3, bool, error) {
	if f.tree == nil || len(lights) > 32 {
		return nil, false, errors.New("incident: uninitialized field or more than 32 lights")
	}
	var local [32]Point
	for i, l := range lights {
		if !within(l.Position, -1e6, 1e6) || !within(l.Radiance, 0, 1e12) ||
			!within(matrix.Vec3{l.Constant, l.Linear, l.Quadratic}, 0, 1e12) ||
			!(l.ClusterRange >= 0 && l.ClusterRange <= 1e12) {
			return nil, false, errors.New("incident: invalid point light")
		}
		switch l.Kind {
		case PointSource:
			l.Direction, l.Cutoff, l.OuterCutoff = matrix.Vec3{}, 0, 0
		case SpotSource, DirectionalSource:
			// Reject the degenerate directions where pbrSafeNormalize uses a receiver-dependent fallback.
			if !within(l.Direction, -1e6, 1e6) || l.Direction.LengthSquared() <= 1e-8 {
				return nil, false, errors.New("incident: invalid light direction")
			}
			l.Direction.Normalize()
			if l.Kind == DirectionalSource {
				l = Source{Kind: l.Kind, Direction: l.Direction, Radiance: l.Radiance}
			} else if !(l.Cutoff >= l.OuterCutoff && l.Cutoff <= 1 && l.OuterCutoff >= -1) {
				return nil, false, errors.New("incident: invalid spot cone")
			}
		default:
			return nil, false, errors.New("incident: invalid light kind")
		}
		if l.Kind != DirectionalSource {
			l.Position = l.Position.Subtract(f.center)
		}
		local[i] = l
	}
	var p *propagation
	if f.cache != nil {
		p = f.cache.propagation
	}
	same := f.valid && slices.Equal(local[:len(lights)], f.lights)
	if same && (p == nil || p.age == 0 || confirm) {
		return f.values, false, nil
	}
	if p != nil {
		reuse := false
		if advance && f.valid && !same && len(f.lights) == 1 && len(lights) == 1 && (p.age < 64 || p.contractive) {
			last := f.lights[0]
			delta := last.Position.Subtract(local[0].Position)
			last.Position = local[0].Position
			reuse = last.Kind == PointSource && last == local[0] && delta.LengthSquared() <= .2*.2
		}
		if reuse {
			if p.age < math.MaxInt {
				p.age++
			}
		} else {
			p.age = 0
		}
	}
	// Only a transition from no analytic sources can use the restart
	// slot. Reaching age zero during ordinary motion is not a restart.
	restart := advance && p != nil && len(f.lights) == 0 && len(lights) == 1 && local[0].Radiance != (matrix.Vec3{})
	f.lights = append(f.lights[:0], local[:len(lights)]...)
	f.valid = true
	if len(lights) == 0 && f.emitted == nil {
		clear(f.values)
	} else {
		if f.cache != nil {
			f.shadeCached(restart)
		} else {
			parallel(len(f.values), f.shade)
		}
		f.resolveChart()
	}
	return f.values, true, nil
}

func (f *Field) shade(first, end int) {
	// Lambert donor BRDF contributes 1/pi. The cosine sampling density
	// cancels the receiving cosine/pi. Misses remain in the denominator.
	weight := 1 / (math.Pi * matrix.Float(f.directions))
	for i := first; i < end; i++ {
		var sum matrix.Vec3
		start := i * f.directions
		for k, h := range f.hits[start : start+int(f.counts[i])] {
			s := f.surfaces[h.face]
			if f.sampled != nil {
				s.reflectance = f.sampled[start+k]
			}
			if s.reflectance == (matrix.Vec3{}) {
				continue
			}
			sum.AddAssign(f.direct(h, s).Multiply(s.reflectance))
		}
		f.values[i] = sum.Scale(weight)
	}
}

// Bytes reports retained storage, excluding temporary builder memory,
// worker stacks, allocator overhead and GPU publication.
func (f *Field) Bytes() int {
	return f.cache.bytes() + int(unsafe.Sizeof(*f)+unsafe.Sizeof(*f.tree)) + f.tree.StorageBytes() +
		cap(f.surfaces)*int(unsafe.Sizeof(surface{})+3*unsafe.Sizeof(matrix.Vec3{})) +
		cap(f.hits)*int(unsafe.Sizeof(hit{})) + (cap(f.counts)+cap(f.seams))*2 +
		cap(f.padding)*int(unsafe.Sizeof(chartPad{})) +
		(cap(f.values)+cap(f.sampled)+cap(f.emitted))*int(unsafe.Sizeof(matrix.Vec3{})) + cap(f.lights)*int(unsafe.Sizeof(Point{}))
}

func (f *Field) direct(h hit, s surface) matrix.Vec3 {
	var sum matrix.Vec3
	for _, l := range f.lights {
		if l.Kind == DirectionalSource {
			delta := l.Direction.Scale(-1)
			cosine := min(1, delta.Dot(s.normal))
			// The entire supported world lies inside a cube of side 2e6.
			if cosine > 0 && !f.tree.IsOccluded(tinybvh.Ray{Origin: h.position.Add(s.lift), Direction: delta, Limit: 4e6}) {
				sum.AddAssign(l.Radiance.Scale(cosine))
			}
			continue
		}
		delta := l.Position.Subtract(h.position)
		projected := delta.Dot(s.normal)
		if projected <= 0 || l.Radiance == (matrix.Vec3{}) {
			continue
		}
		d := delta.Length()
		if d == 0 || l.ClusterRange > 0 && d >= l.ClusterRange {
			continue
		}
		p := h.position.Add(s.lift)
		if f.tree.IsOccluded(tinybvh.Ray{Origin: p, Direction: l.Position.Subtract(p), Limit: 1}) {
			continue
		}
		influence := matrix.Float(1)
		if l.ClusterRange > 0 && d > 0.9*l.ClusterRange {
			t := (d/l.ClusterRange - .9) * 10
			influence = max(0, 1-t*t*(3-2*t))
		}
		if l.Kind == SpotSource {
			theta := -l.Direction.Dot(delta) / d
			influence *= min(1, max(0, (theta-l.OuterCutoff)/max(l.Cutoff-l.OuterCutoff, .0001)))
		}
		cosine := min(1, projected/d)
		falloff := max(.0001, l.Constant+l.Linear*d+l.Quadratic*d*d)
		sum.AddAssign(l.Radiance.Scale(cosine * influence / falloff))
	}
	return sum
}
