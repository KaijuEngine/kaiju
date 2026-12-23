package meshgi

import (
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Offline control for the light tree. Integrate every nondegenerate
// oriented triangle in the receiver hemisphere, including unlit surfaces.
// The density specifies the target number of samples per projected disk
// *per layer*. No footprint is lost solely because of its size.
type areaFull struct {
	field   *areaField
	density int
}

func newAreaFull(f *areaField, n int) areaQuery {
	return &areaFull{field: f, density: max(1, n)}
}

func (q *areaFull) Bytes() int { return int(unsafe.Sizeof(*q)) }

func (q *areaFull) Query(h Hit) (vec, areaCost) {
	f := q.field
	n := h.Normal
	p := h.Position.Add(n.Scale(offset))
	seed := areaKey(h)
	var st areaCost
	var mass float64
	var sum [3]float64
	st.Regions = len(f.Faces)
	for i := range f.Faces {
		face := &f.Faces[i]
		a := face.A.Subtract(p)
		if face.N.Dot(a) == 0 {
			continue
		}
		patch := polygonClip(a, face.B.Subtract(p), face.C.Subtract(p), n)
		if !(patch.total > 0) {
			continue
		}

		// A randomized phase avoids locking all thin emitters to one side
		// of a blocking edge. Cell weights always sum to the whole angular
		// footprint before visibility rejects occluded samples.
		phase := (float64(hash(seed^uint32(i))) + .5) / 4294967296
		count := max(1, int(math.Ceil(patch.total*float64(q.density))))
		weight := patch.total / float64(count)
		st.Taps += count
		st.Rays += count
		for j := range count {
			u := (float64(j) + phase) / float64(count)
			dir := patch.sample(n, u, 16, &st)
			donor, ok := f.W.Trace(p, dir, matrix.FloatMax)
			if !ok || f.Start[donor.Instance]+donor.Triangle != i || f.S.blocks(p, donor.Position) {
				continue
			}
			mass += weight
			if f.Exact {
				st.Shadows++
			}
			for k, c := range f.Radiance(donor) {
				sum[k] += float64(c) * weight
			}
		}
	}
	st.Mass = scalar(mass)
	return h.Albedo.Multiply(vec{scalar(sum[0]), scalar(sum[1]), scalar(sum[2])}), st
}
