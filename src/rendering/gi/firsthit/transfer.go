// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"errors"
	"io"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

const transferDonors = 16384

// Transfer is a camera-independent, first-bounce operator for fixed opaque
// surfaces. The renderer must replace it on any geometry or material change.
// Links identify actual surface samples. Index zero is a miss and contributes
// zero without changing the cosine denominator. Use serially.
type Transfer struct {
	tree                 *tinybvh.BVH
	vertices             []matrix.Vec3
	donors               []transferDonor
	radiance, values     []matrix.Vec3
	links                []uint16
	weights              []uint16
	offsets              []uint32
	edges                []transferEdge
	quad                 *quadrature
	shared               []uint32
	intervals            *intervalRows
	samples, unsupported int
	sources              [32]incident.Source
	count                int
	valid                bool
	piece                bool
}

type transferDonor struct {
	point, normal, origin, diffuse, emission matrix.Vec3
}

// Bytes counts retained backing capacities, including borrowed BVH vertices.
// Temporary construction arrays, stacks, allocator overhead and publication
// buffers belong to the separate peak ledger.
func (t *Transfer) Bytes() int {
	if t == nil || t.tree == nil {
		return 0
	}
	return t.quad.bytes() + t.intervals.bytes() + int(unsafe.Sizeof(*t)+unsafe.Sizeof(*t.tree)) + t.tree.StorageBytes() +
		(cap(t.vertices)+cap(t.radiance)+cap(t.values))*int(unsafe.Sizeof(matrix.Vec3{})) +
		cap(t.donors)*int(unsafe.Sizeof(transferDonor{})) + 2*(cap(t.links)+cap(t.weights)) +
		4*(cap(t.offsets)+cap(t.shared)) + 3*cap(t.edges)
}

func (t *Transfer) Donors() int {
	if t.quad != nil {
		return t.quad.count
	}
	return len(t.donors)
}

// Unsupported counts front hits without a safe replacement. Count these as
// lost signal in error measurements, separately from physical misses.
func (t *Transfer) Unsupported() int { return t.unsupported }

func transferWorkers(n int, run func(int, int)) {
	workers := min(4, 1+n/128)
	var group sync.WaitGroup
	for i := 1; i < workers; i++ {
		group.Go(func() { run(n*i/workers, n*(i+1)/workers) })
	}
	run(0, n/workers)
	group.Wait()
}

// NewTransfer first samples a bounded pool of donor positions, independent of
// lamp state and camera visibility. Each subsequent cosine ray checks both
// the first surface and a finite connection to its replacement. The only
// per-light visibility work in Update is an exact segment per facing donor.
// The approximation is spatial: a shadow or a texture may vary between a
// sampled position and the nearby point that replaces it.
func NewTransfer(faces []incident.Triangle, materials []MaterialFace, receivers []Query, samples int) (*Transfer, error) {
	return newTransfer(faces, materials, receivers, samples, transferUniform)
}

type transferReduction uint8

const (
	transferUniform transferReduction = iota
	transferCentroid
	transferStratified
	transferHierarchy
	transferVariable
	transferQuadrature
	transferPatches
	transferShared
)

func newTransfer(faces []incident.Triangle, materials []MaterialFace, receivers []Query, samples int, reduction transferReduction) (*Transfer, error) {
	return buildTransfer(faces, materials, receivers, samples, reduction, nil, nil)
}

const (
	pieceRows   = 1 << 19
	pieceDonors = 1<<16 - 1 // ID zero is the black miss.
)

// NewPieceTransfer traces 32 cosine directions per receiver. The supplied
// basis must contain exposed donor positions on the original faces. Only
// positions reachable from both the hit and the receiver may replace a hit.
// Faces without donors remain occluders. Input slices are not retained.
func NewPieceTransfer(faces []incident.Triangle, materials []MaterialFace, receivers []Query, basis []Query) (*Transfer, error) {
	return makePieceTransfer(faces, materials, receivers, basis, nil)
}

func makePieceTransfer(faces []incident.Triangle, materials []MaterialFace, receivers, basis []Query, prepared io.Reader) (*Transfer, error) {
	if len(basis) == 0 || len(basis) > pieceDonors {
		return nil, errors.New("firsthit: invalid piece donor count")
	}
	for _, q := range basis {
		if q.Face >= uint32(len(faces)) || !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
			return nil, errors.New("firsthit: piece donor outside triangle")
		}
	}
	return buildTransfer(faces, materials, receivers, 32, transferUniform, basis, prepared)
}

func newTransferBuilder(faces []incident.Triangle, materials []MaterialFace, receivers []Query, queryLimit int) (*transferBuilder, error) {
	if len(faces) == 0 || len(faces) > 65536 || len(materials) != len(faces) ||
		len(receivers) == 0 || len(receivers) > queryLimit {
		return nil, errors.New("firsthit: invalid transfer dimensions")
	}
	if err := packGeometryFaces(faces, nil, nil); err != nil {
		return nil, err
	}
	if _, err := planMaterials(materials); err != nil {
		return nil, err
	}
	for _, q := range receivers {
		if q.Face >= uint32(len(faces)) || !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
			return nil, errors.New("firsthit: transfer receiver outside triangle")
		}
	}
	t := &Transfer{vertices: make([]matrix.Vec3, 3*len(faces))}
	b := transferBuilder{t: t, faces: make([]transferFace, len(faces))}
	for i, f := range faces {
		copy(t.vertices[3*i:], f.P[:])
		n := f.P[1].Subtract(f.P[0]).Cross(f.P[2].Subtract(f.P[0])).Normal()
		extent := matrix.Vec3Max(f.P[0].Abs(), f.P[1].Abs(), f.P[2].Abs())
		b.faces[i].normal = n
		b.faces[i].lift = n.Scale(max(1e-6, 16*0x1p-23*n.Abs().Dot(extent)))
	}
	var err error
	t.tree, err = tinybvh.New(t.vertices, nil, tinybvh.Options{Layout: tinybvh.Wide8, Workers: 4})
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func buildTransfer(faces []incident.Triangle, materials []MaterialFace, receivers []Query, samples int, reduction transferReduction, basis []Query, prepared io.Reader) (*Transfer, error) {
	weighted := reduction != transferUniform
	queryLimit := MaxQueries
	if basis != nil {
		queryLimit = pieceRows
	} else if reduction == transferVariable || reduction == transferQuadrature || reduction == transferPatches || reduction == transferShared {
		queryLimit = 1 << 18
	} else if weighted && samples > 0 && len(receivers) > (1<<20)/samples {
		return nil, errors.New("firsthit: weighted transfer exceeds link budget")
	}
	if samples != 16 && samples != 32 && samples != 64 {
		return nil, errors.New("firsthit: invalid transfer dimensions")
	}
	b, err := newTransferBuilder(faces, materials, receivers, queryLimit)
	if err != nil {
		return nil, err
	}
	t := b.t
	t.samples = samples
	if reduction == transferQuadrature || reduction == transferPatches {
		return b.buildQuadrature(receivers, materials, reduction == transferPatches)
	}
	if reduction == transferShared {
		return b.buildShared(receivers, materials)
	}
	if weighted {
		t.samples = weightedDirections
	}
	if basis != nil {
		t.piece = true
		b.points = make([]transferPoint, len(basis))
		for i, q := range basis {
			b.points[i] = transferPoint{position: b.point(q), query: q}
		}
		b.indexDonors(materials)
	} else {
		b.prepare(receivers, materials)
	}
	capacity := len(t.donors)
	if reduction == transferHierarchy {
		// Store aligned pairs, quads and larger reductions after the leaves.
		capacity *= 2
	}
	t.radiance = make([]matrix.Vec3, capacity+1)
	t.values = make([]matrix.Vec3, len(receivers))
	if reduction == transferVariable {
		b.variable(receivers, samples)
		return t, nil
	}
	t.links = make([]uint16, samples*len(receivers))
	if weighted {
		b.compress(receivers, samples, reduction)
		t.samples = samples
		return t, nil
	}
	if prepared != nil {
		if err := t.readPieceLinks(prepared); err != nil {
			return nil, err
		}
		return t, nil
	}
	var lost atomic.Int32
	transferWorkers(len(receivers), func(start, end int) {
		var unsupported int32
		for i := start; i < end; i++ {
			r := b.receiver(receivers[i])
			for j := range samples {
				if h, ok := b.trace(r, j); ok {
					id := b.replace(r, h)
					t.links[i*samples+j] = id
					if id == 0 {
						unsupported++
					}
				}
			}
		}
		lost.Add(unsupported)
	})
	t.unsupported = int(lost.Load())
	return t, nil
}

// Paged fields vary widely in row lengths and shadow traversal cost.
// Claim small contiguous batches while keeping each sum in its original
// order. All workers finish before the prefix scan or publication.
func (t *Transfer) updateBatches(n, size int, run func(int, int)) {
	if t.intervals == nil || t.intervals.pages == nil || n <= size {
		transferWorkers(n, run)
		return
	}
	var next atomic.Int32
	transferWorkers(n, func(_, _ int) {
		for {
			first := int(next.Add(int32(size))) - size
			if first >= n {
				return
			}
			run(first, min(n, first+size))
		}
	})
}

// Update returns borrowed irradiance divided by pi in receiver order. Callers
// must not modify the slice or retain it across updates. Any error bars
// publication, including values outside the finite half-float display range.
func (t *Transfer) Update(lights []incident.Source) ([]matrix.Vec3, bool, error) {
	if t == nil || t.tree == nil {
		return nil, false, errors.New("firsthit: uninitialized transfer")
	}
	if t.valid && slices.Equal(lights, t.sources[:t.count]) {
		return t.values, false, nil
	}
	active, err := t.relight(lights)
	if err != nil {
		return nil, false, err
	}
	return t.gather(active)
}

// Keep the full donor solve independent of which receivers are in view.
func (t *Transfer) relight(lights []incident.Source) ([]incident.Source, error) {
	// Use the same source validation and limits as GPU first-hit queries.
	var hdr [headerWords]uint32
	if _, err := updateHeader(hdr[:], t.Donors(), 0, lights, 1, 1, 0); err != nil {
		return nil, err
	}
	t.valid = false
	t.count = copy(t.sources[:], lights)
	active := t.sources
	for i := range lights {
		if active[i].Kind != incident.PointSource {
			active[i].Direction.Normalize()
		}
	}
	t.updateBatches(len(t.donors), 128, func(start, end int) {
		for i := start; i < end; i++ {
			d := &t.donors[i]
			v := d.emission
			if d.diffuse != (matrix.Vec3{}) {
				for _, light := range active[:t.count] {
					if light.Radiance != (matrix.Vec3{}) {
						v.AddAssign(t.direct(d, light).Multiply(d.diffuse))
					}
				}
			}
			t.radiance[i+1] = v
		}
	})
	if len(t.radiance) > len(t.donors)+1 {
		t.reduceDonors()
	}
	if t.intervals != nil && !t.intervals.integrate(t.radiance[1:]) {
		return nil, errors.New("firsthit: invalid donor radiance")
	}
	return active[:t.count], nil
}

func (t *Transfer) gather(active []incident.Source) ([]matrix.Vec3, bool, error) {
	var failed atomic.Bool
	t.updateBatches(len(t.values), 64, func(start, end int) {
		if t.intervals != nil {
			if !t.gatherIntervals(start, end) {
				failed.Store(true)
			}
			return
		}
		if t.quad != nil {
			if !t.gatherQuadrature(start, end, active[:t.count]) {
				failed.Store(true)
			}
			return
		}
		if t.shared != nil {
			if !t.gatherShared(start, end) {
				failed.Store(true)
			}
			return
		}
		if t.offsets != nil {
			if !t.gatherVariable(start, end) {
				failed.Store(true)
			}
			return
		}
		if t.weights != nil {
			if !t.gatherWeighted(start, end) {
				failed.Store(true)
			}
			return
		}
		weight := 1 / matrix.Float(t.samples)
		for i := start; i < end; i++ {
			var r, g, b matrix.Float
			for _, id := range t.links[i*t.samples:][:t.samples] {
				v := &t.radiance[id]
				r += v[0]
				g += v[1]
				b += v[2]
			}
			value := matrix.Vec3{r * weight, g * weight, b * weight}
			if !materialRange(value, 65504) {
				failed.Store(true)
				return
			}
			t.values[i] = value
		}
	})
	if failed.Load() {
		return nil, false, errors.New("firsthit: transfer outside publication range")
	}
	t.valid = true
	return t.values, true, nil
}

// Match firsthit_trace.glsl including the lifted origin of the shadow ray,
// the unlifted distance for attenuation, and the 90% cluster fade.
func (t *Transfer) direct(d *transferDonor, l incident.Source) matrix.Vec3 {
	direction := l.Direction.Negative()
	shadow := tinybvh.Ray{Origin: d.origin, Direction: direction, Limit: 4e6}
	weight := matrix.Float(1)
	if l.Kind != incident.DirectionalSource {
		delta := l.Position.Subtract(d.point)
		if delta.Dot(d.normal) <= 0 {
			return matrix.Vec3{}
		}
		dist := delta.Length()
		if dist == 0 || l.ClusterRange > 0 && dist >= l.ClusterRange {
			return matrix.Vec3{}
		}
		direction = delta.Scale(1 / dist)
		weight = 1 / max(.0001, l.Constant+dist*(l.Linear+dist*l.Quadratic))
		if l.ClusterRange > 0 && dist > .9*l.ClusterRange {
			x := min(1, max(0, (dist/l.ClusterRange-.9)*10))
			weight *= 1 - x*x*(3-2*x)
		}
		if l.Kind == incident.SpotSource {
			weight *= min(1, max(0, (direction.Dot(shadow.Direction)-l.OuterCutoff)/max(.0001, l.Cutoff-l.OuterCutoff)))
		}
		shadow.Direction = l.Position.Subtract(d.origin)
		shadow.Limit = 1
	}
	cosine := min(1, direction.Dot(d.normal))
	if cosine <= 0 || weight <= 0 || t.tree.IsOccluded(shadow) {
		return matrix.Vec3{}
	}
	return l.Radiance.Scale(cosine * weight * (1 / math.Pi))
}
