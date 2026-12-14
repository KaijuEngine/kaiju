package jungle

import (
	"slices"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// ResidencyWindow covers any camera orientation within travel metres of eye.
// Rebuild the window on leaving it or changing the projection or viewport.
type ResidencyWindow struct {
	eye                                      matrix.Vec3
	travel, scale, casterRange, far, padding matrix.Float
}

// Residency needs no recorded camera path. The rendering frustum uses six
// independent plane tests, which can keep a box even when it misses a far
// corner. Inflate each plane by the box radius, then bound that new corner.
func (c Camera) Residency(eye matrix.Vec3, travel, casterRange matrix.Float) ResidencyWindow {
	p := c.projection()
	x, y := 1/matrix.Abs(p[0]), 1/matrix.Abs(p[5])
	corner := matrix.Sqrt(1 + x*x + y*y)
	// Subtracting rows of the float32 view-projection to extract the far
	// plane magnifies roundoff by approximately far/near in world space.
	guard := (c.Far + eye.Length() + travel) * (c.Far / c.Near) * (4.0 / (1 << 23))
	x += matrix.Sqrt(1 + x*x)
	y += matrix.Sqrt(1 + y*y)
	return ResidencyWindow{
		eye: eye, travel: travel, casterRange: casterRange,
		scale: matrix.Abs(p[5]) * matrix.Float(c.Height) * .5,
		far:   (c.Far + guard) * corner, padding: matrix.Sqrt(1 + x*x + y*y),
	}
}

// WithDetailScale matches the renderer's projected band selection while
// preserving the output camera aspect ratio and frustum.
func (w ResidencyWindow) WithDetailScale(fraction matrix.Float) ResidencyWindow {
	w.scale *= fraction
	return w
}

func (w ResidencyWindow) Contains(eye matrix.Vec3) bool {
	return eye.Subtract(w.eye).LengthSquared() <= w.travel*w.travel
}

// Models from AllModels are already spatially ordered by the exporter. Cache
// bounds over consecutive runs to avoid touching distant placements and to
// preserve source order (including equal-depth ties) when switching windows.
const residencyBlockSize = 128

type residencyBounds struct {
	center, extent matrix.Vec3
	radius         matrix.Float
}

type residencyBlock struct {
	low, high matrix.Vec3
	radius    matrix.Float
}

type residencyPrototype struct {
	models   []matrix.Mat4
	tiers    [tierCount]InstanceTier
	sections int
	boxes    []residencyBounds
	blocks   []residencyBlock
	scratch  []tierSpan
}

// Each span describes all tiers potentially needed in the travel sphere.
// Adjacent entries in the output differ in caster eligibility, so stride by 2.
type tierSpan struct{ first, end uint8 }

type ResidencyIndex struct {
	prototypes []residencyPrototype
}

// NewResidencyIndex retains the immutable model slices from Scene.AllModels.
// Single-placement surfaces use the virtual geometry pipeline independently.
func NewResidencyIndex(meshes []Mesh, models [][]matrix.Mat4) *ResidencyIndex {
	idx := &ResidencyIndex{prototypes: make([]residencyPrototype, len(meshes))}
	for id, m := range meshes {
		dst := &idx.prototypes[id]
		dst.tiers = InstanceTiers(m)
		if m.Placements <= 1 || m.Triangles == 0 {
			continue
		}
		for _, s := range m.Sections {
			if s.Triangles > 0 {
				dst.sections++
			}
		}
		dst.models = models[id]
		dst.boxes = make([]residencyBounds, len(dst.models))
		dst.scratch = make([]tierSpan, len(dst.models))
		dst.blocks = make([]residencyBlock, (len(dst.models)+residencyBlockSize-1)/residencyBlockSize)
		local := geometry.AABBFromMinMax(m.Low, m.High)
		for b := range dst.blocks {
			start := b * residencyBlockSize
			end := min(start+residencyBlockSize, len(dst.models))
			mm := matrix.NewVec3MinMax()
			var radius matrix.Float
			for i := start; i < end; i++ {
				box := local.Transform(dst.models[i])
				// Match the low/high reconstruction used by scene_cells.comp.
				r := box.Max().Subtract(box.Min()).Length() * .5
				dst.boxes[i] = residencyBounds{box.Center, box.Extent, r}
				mm.Min, mm.Max = matrix.Vec3Min(mm.Min, box.Min()), matrix.Vec3Max(mm.Max, box.Max())
				radius = max(radius, r)
			}
			dst.blocks[b] = residencyBlock{mm.Min, mm.Max, radius}
		}
	}
	return idx
}

// RetainVisibilityOnly releases references to the original matrix streams
// and tier scratch once the renderer owns sorted copies. Call after all
// placement workers have finished. Only VisibleSections remains available.
func (idx *ResidencyIndex) RetainVisibilityOnly() {
	for i := range idx.prototypes {
		p := &idx.prototypes[i]
		p.models = nil
		p.scratch = nil
	}
}

func (idx *ResidencyIndex) placementSource(id int) *residencyPrototype {
	p := &idx.prototypes[id]
	if len(p.models) != len(p.boxes) {
		panic("jungle placement source released")
	}
	return p
}

// SplitTiers returns noncasters at 2*i and potential shadow casters at 2*i+1.
// Each placement contributes at most once to the returned count, even when
// several levels of detail are reachable. Calls for different IDs may run
// concurrently. Pass the previous result for reuse after its consumer is done.
func (idx *ResidencyIndex) SplitTiers(id int, w ResidencyWindow, reuse []InstanceTier) ([]InstanceTier, int) {
	const groups = tierCount * 2
	src := idx.placementSource(id)
	var counts [groups]int
	total := 0
	travel := w.travel + .1
	for b, block := range src.blocks {
		start := b * residencyBlockSize
		end := min(start+residencyBlockSize, len(src.boxes))
		nearest := matrix.Vec3Max(block.low, matrix.Vec3Min(block.high, w.eye))
		if nearest.Distance(w.eye) > travel+max(w.far+w.padding*block.radius, w.casterRange+block.radius) {
			clear(src.scratch[start:end])
			continue
		}
		for i := start; i < end; i++ {
			box := &src.boxes[i]
			d := box.center.Distance(w.eye)
			caster := d <= w.casterRange+travel+box.radius
			span := &src.scratch[i]
			*span = tierSpan{}
			if !caster && d > w.far+travel+w.padding*box.radius {
				continue
			}
			total++
			if caster {
				span.first = 1
			}
			projected := box.radius * w.scale
			for j := 1; j < tierCount; j++ {
				cut := src.tiers[j].MinPixels
				if projected < cut*(d-travel) {
					break
				}
				if projected >= cut*(d+travel) {
					span.first += 2
				}
				span.end += 2
			}
			span.end += 2
			for k := span.first; k < span.end; k += 2 {
				counts[k]++
			}
		}
	}
	// Allocate once per growing tier rather than repeatedly copying millions
	// of matrices as slices grow. Stable windows reuse all backing arrays.
	out := slices.Grow(reuse[:0], groups)[:groups]
	for i, n := range counts {
		models := slices.Grow(out[i].Models[:0], n)
		out[i] = src.tiers[i/2]
		out[i].CastsShadow = i%2 == 1
		out[i].Models = models
	}
	for i, span := range src.scratch {
		for j := span.first; j < span.end; j += 2 {
			out[j].Models = append(out[j].Models, src.models[i])
		}
	}
	return out, total
}

// VisibleSections is an independent full-scene check before depth rejection.
// It ignores the current residency window and projected detail bands.
func (idx *ResidencyIndex) VisibleSections(f geometry.Frustum) int {
	n := 0
	for i := range idx.prototypes {
		src := &idx.prototypes[i]
		for b, block := range src.blocks {
			box := node{low: block.low, high: block.high}
			outside, inside := box.classify(&f)
			if outside {
				continue
			}
			start := b * residencyBlockSize
			end := min(start+residencyBlockSize, len(src.boxes))
			if inside {
				n += (end - start) * src.sections
				continue
			}
			for j := start; j < end; j++ {
				a := &src.boxes[j]
				box := geometry.NewAABB(a.center, a.extent)
				if box.IntersectsFrustum(f) {
					n += src.sections
				}
			}
		}
	}
	return n
}
