// Port of tests/test_tiny_bvh_c.c from TinyBVH 58439efd (MIT).
// C ABI checks for handles, pointer alignment, contexts, allocators, error
// codes and native file I/O have no Go API. See PORTING.md for the mapping.
package tinybvh

import (
	"math"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

const (
	cRefTriangles  = 6000
	cRefRays       = 3000
	cRefBundleSize = 64
	cRefFar        = 1e30
)

type cRefRandom uint32

func (s *cRefRandom) next() float32 {
	*s ^= *s << 13
	*s ^= *s >> 17
	*s ^= *s << 5
	return float32(*s&0xffffff) / 16777216
}

// Keep the generated data and brute-force oracle in single precision.
// The upstream double test promotes these same vertices and rays.
type cRefVec = matrix.Vec3T[float32]

func (s *cRefRandom) point(span, offset float32) cRefVec {
	return cRefVec{s.next()*span - offset, s.next()*span - offset, s.next()*span - offset}
}

func (s *cRefRandom) soup(n int, span, offset, size, bias float32) []matrix.Vec3 {
	v := make([]matrix.Vec3, 3*n)
	for i := range n {
		center := s.point(span, offset)
		for j := range 3 {
			for k := range 3 {
				v[i*3+j][k] = matrix.Float(center[k] + s.next()*size - bias)
			}
		}
	}
	return v
}

func cRef32(v matrix.Vec3) cRefVec {
	return cRefVec{float32(v[0]), float32(v[1]), float32(v[2])}
}

// tri_hit, independent of the BVH's intersection code and triangle ordering.
func cRefTriangle(o, d, a, b, c cRefVec) float32 {
	e1, e2 := b.Subtract(a), c.Subtract(a)
	h := d.Cross(e2)
	det := e1.Dot(h)
	if det > -1e-12 && det < 1e-12 {
		return cRefFar
	}
	f, s := 1/det, o.Subtract(a)
	u := f * s.Dot(h)
	if u < 0 || u > 1 {
		return cRefFar
	}
	q := s.Cross(e1)
	v := f * d.Dot(q)
	if v < 0 || u+v > 1 {
		return cRefFar
	}
	if dist := f * e2.Dot(q); dist > 0 {
		return dist
	}
	return cRefFar
}

type cRefResult struct {
	t    float32
	prim uint32
}

func cRefOracle(verts []matrix.Vec3, rays []Ray) []cRefResult {
	points := make([]cRefVec, len(verts))
	for i, p := range verts {
		points[i] = cRef32(p)
	}
	results := make([]cRefResult, len(rays))
	for i, ray := range rays {
		o, d := cRef32(ray.Origin), cRef32(ray.Direction)
		best := cRefResult{cRefFar, NoPrimitive}
		for j := 0; j < len(points); j += 3 {
			if distance := cRefTriangle(o, d, points[j], points[j+1], points[j+2]); distance < best.t {
				best = cRefResult{distance, uint32(j / 3)}
			}
		}
		results[i] = best
	}
	return results
}

func cRefSame(got matrix.Float, want float32) bool {
	target := matrix.Float(want)
	return (got >= 1e29 && target >= 1e29) || matrix.Abs(got-target) <= 1e-3*max(1, matrix.Abs(target))
}

type cRefScene struct {
	soup, shuffled []matrix.Vec3
	indices        []uint32
	rays           []Ray
	oracle         []cRefResult
}

func cRefMakeScene(s *cRefRandom) cRefScene {
	soup := s.soup(cRefTriangles, 10, 5, .6, .3)
	shuffled := make([]matrix.Vec3, len(soup))
	indices := make([]uint32, len(soup))
	for i := range indices {
		indices[i] = uint32(i)
	}
	for i := len(indices) - 1; i > 0; i-- {
		j := int(s.next()*float32(i+1)) % (i + 1)
		indices[i], indices[j] = indices[j], indices[i]
	}
	for i, id := range indices {
		shuffled[id] = soup[i]
	}
	rays := make([]Ray, cRefRays)
	for i := range rays {
		o, d := s.point(14, 7), s.point(1, .5)
		if i%97 == 0 {
			d[i%3] = 0
		}
		rays[i] = Ray{Origin: matrix.Vec3FromArray(o), Direction: matrix.Vec3FromArray(d), Limit: cRefFar}
	}
	return cRefScene{soup, shuffled, indices, rays, cRefOracle(soup, rays)}
}

func cRefBuild(t *testing.T, v []matrix.Vec3, idx []uint32, opts Options) *BVH {
	t.Helper()
	b, err := New(v, idx, opts)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Preserve the C test's relative distance tolerance, shared-edge tie rule,
// and allowance of at most one mismatch per thousand rays for each query.
func (s cRefScene) check(t *testing.T, b *BVH) {
	t.Helper()
	bad, occBad := 0, 0
	for i, r := range s.rays {
		want := s.oracle[i]
		hit := want.prim != NoPrimitive
		h, ok := b.Intersect(r)
		if ok != hit || ok && !cRefSame(h.T, want.t) {
			bad++
		} else if ok && h.Prim != want.prim {
			if h.Prim >= uint32(len(s.soup)/3) {
				t.Fatalf("ray %d invalid primitive %d", i, h.Prim)
			}
			p := s.soup[3*h.Prim:]
			tie := cRefTriangle(cRef32(r.Origin), cRef32(r.Direction), cRef32(p[0]), cRef32(p[1]), cRef32(p[2]))
			if !cRefSame(matrix.Float(tie), want.t) {
				bad++
			}
		}
		if b.IsOccluded(r) != hit {
			occBad++
		}
	}
	if bad > len(s.rays)/1000 || occBad > len(s.rays)/1000 {
		t.Fatalf("%d rays, %d closest-hit and %d occlusion mismatches", len(s.rays), bad, occBad)
	}
}

func (s cRefScene) layouts(t *testing.T, layout Layout) {
	for _, tc := range []struct {
		name    string
		builder Builder
		indexed bool
	}{
		{"Default", SAH, false},
		{"HQ", BonsaiHQ, false},
		{"Indexed", SAH, true},
		{"Quick", Quick, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verts := s.soup
			var idx []uint32
			if tc.indexed {
				verts, idx = s.shuffled, s.indices
			}
			b := cRefBuild(t, verts, idx, Options{Layout: layout, Builder: tc.builder})
			if b.PrimitiveCount() != cRefTriangles || b.NodeCount() == 0 || (len(b.indices) > 0) != tc.indexed || b.Options().Layout != layout {
				t.Fatal("incorrect tree metadata")
			}
			s.check(t, b)
		})
	}
}

func (s cRefScene) refit(t *testing.T, layout Layout) {
	v := slices.Clone(s.soup)
	opts := Options{Layout: layout}
	b := cRefBuild(t, v, nil, opts)
	for i := range v {
		v[i][0]++
	}
	if err := b.Refit(); err != nil {
		t.Fatal(err)
	}
	bad := 0
	for i, r := range s.rays {
		r.Origin[0]++
		h, ok := b.Intersect(r)
		if ok != (s.oracle[i].prim != NoPrimitive) || ok && !cRefSame(h.T, s.oracle[i].t) {
			bad++
		}
	}
	if bad > cRefRays/1000 {
		t.Fatalf("%d mismatches after translation and refit", bad)
	}
	if err := b.Build(v, nil, Options{Layout: layout, Builder: BonsaiHQ}); err != nil {
		t.Fatal(err)
	}
	if b.IsRefittable() || b.Refit() == nil {
		t.Fatal("HQ tree accepted refit")
	}
	if err := b.Build(s.soup, nil, opts); err != nil {
		t.Fatal(err)
	}
	if !b.IsRefittable() || b.Options().Builder != SAH {
		t.Fatal("HQ settings persisted in default rebuild")
	}
	s.check(t, b)
}

// Go supports bundles on Wide8 as well as Wide4. TLAS bundle tests use
// separate instances for closest hits and occlusion as upstream does.
func (s cRefScene) bundle(t *testing.T, b *BVH, delta matrix.Float) {
	rays := slices.Clone(s.rays[:cRefBundleSize])
	for i := range rays {
		rays[i].Origin[0] += delta
	}
	hits := make([]Hit, len(rays))
	if b.IntersectBundle(rays, hits) < 0 {
		t.Fatal("bundle intersection failed")
	}
	for i := range rays {
		rays[i].Origin[0] = s.rays[i].Origin[0] - delta
	}
	occ := make([]bool, len(rays))
	if b.IsOccludedBundle(rays, occ) < 0 {
		t.Fatal("bundle occlusion failed")
	}
	for i, h := range hits {
		want := s.oracle[i]
		if !cRefSame(h.T, want.t) || occ[i] != (want.prim != NoPrimitive) {
			t.Fatalf("bundle ray %d hit %+v, occluded %t, want %+v", i, h, occ[i], want)
		}
	}
}

func (s cRefScene) tlas(t *testing.T, axis int, shift matrix.Float, layouts [2]Layout) {
	inst := make([]Instance, 2)
	for i, l := range layouts {
		b := cRefBuild(t, s.soup, nil, Options{Layout: l})
		s.check(t, b)
		m := matrix.Mat4Identity()
		m[12+axis] = shift * matrix.Float(1-2*i)
		inst[i] = Instance{BLAS: b, Transform: m}
	}
	b, err := NewTLAS(inst, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if b.PrimitiveCount() != 2 || b.kind != kindInstances {
		t.Fatal("TLAS metadata")
	}
	bad := 0
	for i, ray := range s.rays {
		for k, v := range inst {
			r := ray
			r.Origin[axis] += v.Transform[12+axis]
			h, ok := b.Intersect(r)
			if ok != (s.oracle[i].prim != NoPrimitive) || ok && (!cRefSame(h.T, s.oracle[i].t) || h.Instance != uint32(k)) {
				bad++
			}
		}
	}
	if bad > cRefRays/500 {
		t.Fatalf("%d TLAS mismatches", bad)
	}
	if axis == 0 {
		s.bundle(t, b, shift)
	}
	inst[1].BLAS = nil
	if _, err := NewTLAS(inst, Options{}); err == nil {
		t.Fatal("invalid BLAS accepted")
	}
	if b.Refit() == nil {
		t.Fatal("triangle refit accepted TLAS")
	}
}

type cRefSphere struct {
	center matrix.Vec3
	radius matrix.Float
}

func (s cRefSphere) hit(r Ray) matrix.Float {
	oc := r.Origin.Subtract(s.center)
	a, b := r.Direction.LengthSquared(), oc.Dot(r.Direction)
	c := oc.LengthSquared() - s.radius*s.radius
	if disc := b*b - a*c; disc >= 0 {
		if t := (-b - matrix.Sqrt(disc)) / a; t > 0 {
			return t
		}
	}
	return cRefFar
}

func (s cRefScene) custom(t *testing.T, rng cRefRandom) {
	var spheres [64]cRefSphere
	var boxes [64]Bounds
	for i := range spheres {
		c := matrix.Vec3FromArray(rng.point(10, 5))
		r := matrix.Float(.2 + rng.next()*.5)
		spheres[i] = cRefSphere{c, r}
		e := matrix.NewVec3XYZ(r)
		boxes[i] = Bounds{Min: c.Subtract(e), Max: c.Add(e)}
	}
	cb := Custom{
		Intersect: func(id uint32, r Ray) (matrix.Float, matrix.Float, matrix.Float, bool) {
			d := spheres[id].hit(r)
			return d, 0, 0, d < r.Limit
		},
	}
	// The Go API allows omitting IsOccluded and falls back to Intersect.
	for _, explicit := range []bool{false, true} {
		if explicit {
			cb.IsOccluded = func(id uint32, r Ray) bool { return spheres[id].hit(r) < r.Limit }
		}
		b, err := NewCustom(boxes[:], cb, Options{})
		if err != nil {
			t.Fatal(err)
		}
		check := func() {
			t.Helper()
			for i, r := range s.rays {
				best := matrix.Float(cRefFar)
				for _, sphere := range spheres {
					best = min(best, sphere.hit(r))
				}
				h, ok := b.Intersect(r)
				if ok != (best < 1e29) || ok && !cRefSame(h.T, float32(best)) || b.IsOccluded(r) != ok {
					t.Fatalf("custom sphere ray %d got %+v hit=%t, want %g", i, h, ok, best)
				}
			}
		}
		check()
		if err := b.RefitBounds(boxes[:]); err != nil {
			t.Fatal(err)
		}
		check()
		if err := b.Build(s.soup, nil, Options{}); err != nil {
			t.Fatal(err)
		}
		if b.custom.Intersect != nil || b.custom.IsOccluded != nil {
			t.Fatal("triangle rebuild retained custom callbacks")
		}
		s.check(t, b)
	}
	b, err := NewAABB(boxes[:], Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.Intersect(s.rays[1]); ok != b.IsOccluded(s.rays[1]) {
		t.Fatal("AABB traversal")
	}
}

func (s cRefScene) errors(t *testing.T) {
	opts := Options{Layout: Wide8}
	var b BVH
	if err := b.Build(s.soup[:3], []uint32{0, 1, 99999}, opts); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("invalid index error %v", err)
	}
	if err := b.Build(s.soup[1:], nil, opts); err == nil {
		t.Fatal("partial triangle accepted")
	}
	if err := b.Build(s.soup[1:], nil, Options{Layout: Wide8, Builder: Quick}); err == nil {
		t.Fatal("Quick accepted partial triangle")
	}
	if err := b.Build(s.soup, nil, Options{Layout: Wide8, Builder: 255}); err == nil {
		t.Fatal("unknown quality accepted")
	}
	for _, empty := range []*BVH{nil, &b} {
		if _, ok := empty.Intersect(s.rays[0]); ok || empty.IsOccluded(s.rays[0]) {
			t.Fatal("hit on unbuilt tree")
		}
	}
	if err := b.Build(s.soup, nil, opts); err != nil {
		t.Fatal(err)
	}
	invalid := s.rays[0]
	invalid.Direction[1] = matrix.Float(math.NaN())
	if _, ok := b.Intersect(invalid); ok || b.IsOccluded(invalid) {
		t.Fatal("invalid ray hit")
	}
	if err := b.Build(s.soup, nil, Options{Layout: 255}); err == nil {
		t.Fatal("unknown layout accepted")
	}
	s.check(t, &b)
}

func (s cRefScene) saveLoad(t *testing.T, layout Layout) {
	b := cRefBuild(t, s.soup, nil, Options{Layout: layout})
	data, err := b.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	dst := cRefBuild(t, s.soup, nil, Options{Layout: layout, Builder: BonsaiHQ})
	if err := dst.UnmarshalBinary(data); err != nil {
		t.Fatal(err)
	}
	if !dst.IsRefittable() || dst.Options() != b.Options() || matrix.Abs(b.SAHCost()-dst.SAHCost()) >= 1e-6*b.SAHCost() {
		t.Fatal("load failed to replace HQ tree or changed SAH")
	}
	s.check(t, dst)
	// Snapshots embed geometry and are byte slices. Exercise an incorrect
	// primitive count and failed reads without relying on filesystem errors.
	wrong := *b
	wrong.verts = s.soup[:300]
	malformed, err := wrong.MarshalBinary()
	if err == nil && dst.UnmarshalBinary(malformed) == nil {
		t.Fatal("accepted mismatched geometry")
	}
	for _, invalid := range [][]byte{nil, data[:len(data)-1]} {
		if dst.UnmarshalBinary(invalid) == nil {
			t.Fatal("invalid snapshot accepted")
		}
		s.check(t, dst)
	}
	if layout == Binary {
		for next := Binary; next <= Wide8; next++ {
			loaded, err := Decode(data, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := loaded.SetLayout(next); err != nil {
				t.Fatal(err)
			}
			s.check(t, loaded)
		}
	}
}

func (s cRefScene) context(t *testing.T, layout Layout) {
	var scratch BuildScratch
	var b BVH
	opts := Options{Layout: layout, Workers: 1}
	for _, builder := range []Builder{SAH, BonsaiHQ} {
		if err := scratch.Build(&b, s.soup[:300], nil, opts); err != nil {
			t.Fatal(err)
		}
		grow := opts
		grow.Builder = builder
		if err := scratch.Build(&b, s.soup, nil, grow); err != nil {
			t.Fatal(err)
		}
		s.check(t, &b)
		if err := scratch.Build(&b, s.soup, nil, opts); err != nil {
			t.Fatal(err)
		}
		if err := scratch.Build(&b, s.soup, nil, opts); err != nil {
			t.Fatal(err)
		}
		s.check(t, &b)
	}
}

var cRefLayouts = [...]string{"Binary", "Wide4", "Wide8"}

func cRefThreaded(t *testing.T, rng cRefRandom) {
	if testing.Short() {
		t.Skip("120,000 triangles and 36 million brute-force comparisons")
	}
	v := rng.soup(120000, 20, 0, .3, 0)
	rays := make([]Ray, 300)
	for i := range rays {
		rays[i] = Ray{
			Origin:    matrix.NewVec3(rng.next()*20, rng.next()*20, -1),
			Direction: matrix.NewVec3(rng.next()-.5, rng.next()-.5, 1),
			Limit:     cRefFar,
		}
	}
	refs := cRefOracle(v, rays)
	check := func(t *testing.T, b *BVH, offset matrix.Float) {
		t.Helper()
		for i, r := range rays {
			r.Origin[2] += offset
			h, ok := b.Intersect(r)
			if ok != (refs[i].prim != NoPrimitive) || ok && !cRefSame(h.T, refs[i].t) {
				t.Fatalf("threaded ray %d got %+v hit=%t, want %+v", i, h, ok, refs[i])
			}
		}
	}
	// Use caller-owned scratch in place of the C counting allocator.
	for _, mode := range []string{"Default", "Scratch"} {
		for l, name := range cRefLayouts {
			t.Run(mode+"/"+name, func(t *testing.T) {
				var b BVH
				var scratch *BuildScratch
				if mode == "Scratch" {
					scratch = new(BuildScratch)
				}
				for _, builder := range []Builder{Bonsai, BonsaiHQ} {
					opts := Options{Layout: Layout(l), Builder: builder, Workers: 4}
					if err := scratch.Build(&b, v, nil, opts); err != nil {
						t.Fatal(err)
					}
					check(t, &b, 0)
					if builder == Bonsai {
						for i := range v {
							v[i][2] += 2
						}
						if err := b.Refit(); err != nil {
							t.Fatal(err)
						}
						check(t, &b, 2)
						for i := range v {
							v[i][2] -= 2
						}
					}
				}
			})
		}
	}
}

func TestUpstreamC(t *testing.T) {
	rng := cRefRandom(0x12345678)
	scene := cRefMakeScene(&rng)
	for l, name := range cRefLayouts {
		t.Run("Layouts/"+name, func(t *testing.T) { scene.layouts(t, Layout(l)) })
		t.Run("Refit/"+name, func(t *testing.T) { scene.refit(t, Layout(l)) })
		t.Run("SaveLoad/"+name, func(t *testing.T) { scene.saveLoad(t, Layout(l)) })
		t.Run("Context/"+name, func(t *testing.T) { scene.context(t, Layout(l)) })
	}
	t.Run("TLAS", func(t *testing.T) { scene.tlas(t, 0, 100, [2]Layout{Wide8, Binary}) })
	if matrix.FloatBits == 64 {
		t.Run("Double", func(t *testing.T) {
			double := scene
			double.rays = slices.Clone(scene.rays)
			for i := range double.rays {
				double.rays[i].Limit = matrix.Float(math.Pow10(300))
			}
			double.tlas(t, 1, 1e6, [2]Layout{Binary, Wide4})
		})
	}
	for _, l := range []Layout{Wide4, Wide8} {
		t.Run("Bundle/"+cRefLayouts[l], func(t *testing.T) {
			b := cRefBuild(t, scene.soup, nil, Options{Layout: l})
			scene.bundle(t, b, 0)
		})
	}
	t.Run("Custom", func(t *testing.T) { scene.custom(t, rng) })
	t.Run("Errors", scene.errors)
	// Consume test_custom's 64 spheres even when -run selects only Threaded.
	for range 64 * 4 {
		rng.next()
	}
	t.Run("Threaded", func(t *testing.T) { cRefThreaded(t, rng) })
}
