// Port of tests/tiny_bvh_simd_reference_test.cpp, TinyBVH 58439efd (MIT).
// The opacity micromap variants require an API absent from this CPU port.
package tinybvh

import (
	"testing"

	"kaijuengine.com/matrix"
)

// Upstream generates all inputs in float32 and widens them in the double
// tests. Use the same xorshift generator in both Go build configurations.
type simdRefRNG uint32

func (seed *simdRefRNG) next() float32 {
	*seed ^= *seed << 13
	*seed ^= *seed >> 17
	*seed ^= *seed << 5
	return float32(*seed) * 0x1p-32
}

type simdRefPoint = matrix.Vec3T[float32]

func simdRefWiden(v simdRefPoint) matrix.Vec3 { return matrix.NewVec3(v[0], v[1], v[2]) }

func (seed *simdRefRNG) point(span, margin float32) simdRefPoint {
	// Fix constructor evaluation order to g++'s right-to-left order.
	z, y, x := seed.next(), seed.next(), seed.next()
	return simdRefPoint{x*span - margin, y*span - margin, z*span - margin}
}
func (seed *simdRefRNG) unit() simdRefPoint {
	for {
		v := seed.point(1, .5)
		if v.LengthSquared() <= .25 {
			return v.Normal()
		}
	}
}

type simdRefScene struct {
	verts   []matrix.Vec3
	indices []uint32
}

func simdRefSoup() simdRefScene {
	seed := simdRefRNG(12345)
	scene := simdRefScene{verts: make([]matrix.Vec3, 0, 4000*3)}
	for range 4000 {
		center := seed.point(10, 0)
		for range 3 {
			scene.verts = append(scene.verts, simdRefWiden(center.Add(seed.unit().Scale(.5))))
		}
	}
	return scene
}

func simdRefGrid() simdRefScene {
	const res = 48
	seed := simdRefRNG(777)
	var scene simdRefScene
	for j := range res + 1 {
		for i := range res + 1 {
			scene.verts = append(scene.verts, matrix.NewVec3(10*float32(i)/res, 10*float32(j)/res, 5+seed.next()))
		}
	}
	for j := range res {
		for i := range res {
			a := uint32(j*(res+1) + i)
			c := a + res + 1
			scene.indices = append(scene.indices, a, a+1, c, a+1, c+1, c)
		}
	}
	return scene
}

func simdRefTLAS(t *testing.T, mesh *BVH) *BVH {
	t.Helper()
	var inst [4]Instance
	for i := range inst {
		m := matrix.Mat4Identity()
		if i > 0 {
			u, v := i%3, (i+1)%3
			m[4*u+u], m[4*v+v] = 0, 0
			m[4*v+u], m[4*u+v] = -1, 1
			m[12+u] = 10
		}
		m[14] += matrix.Float(20 * i)
		inst[i] = Instance{BLAS: mesh, Transform: m}
	}
	top, err := NewTLAS(inst[:], Options{})
	if err != nil {
		t.Fatal(err)
	}
	return top
}

func simdRefCheck(t *testing.T, i int, got, want Hit) {
	// TinyBVH allows ties on different primitives. Compare barycentrics
	// only if both tests chose the same triangle.
	if (got.Prim == NoPrimitive) != (want.Prim == NoPrimitive) || got.Instance != want.Instance ||
		!(matrix.Abs(got.T-want.T) <= 2e-5) ||
		(want.Prim != NoPrimitive && got.Prim == want.Prim &&
			!(matrix.Abs(got.U-want.U) <= 1e-4 && matrix.Abs(got.V-want.V) <= 1e-4)) {
		t.Fatalf("ray %d: got %+v, scalar %+v", i, got, want)
	}
}

func simdRefCompare(t *testing.T, tree, ref *BVH, instances bool) {
	t.Helper()
	seed := simdRefRNG(0x9E3779B9)
	trace := simdRefTrace
	if instances {
		trace = simdRefTraceInstances
	}
	for i := range 20000 {
		o, d := seed.point(14, 2), seed.unit()
		if instances {
			o[2] += float32(i%4) * 20
		}
		if i&7 == 0 {
			d[i%3] = 0
			d = d.Normal()
		}
		r := Ray{Origin: simdRefWiden(o), Direction: simdRefWiden(d), Limit: matrix.FloatMax}
		expected := trace(ref, r)
		got, hit := tree.Intersect(r)
		if !hit {
			got = Hit{Prim: NoPrimitive, Instance: NoInstance, T: r.Limit}
		}
		simdRefCheck(t, i, got, expected)
		if tree.IsOccluded(r) != (expected.Prim != NoPrimitive) {
			t.Fatalf("ray %d: occlusion mismatch", i)
		}
		if hit {
			r.Limit = got.T * matrix.Float(float32(.99))
			if tree.IsOccluded(r) != (expected.T < r.Limit) {
				t.Fatalf("ray %d: short occlusion mismatch", i)
			}
		}
	}
}

// The upstream 16x16 SSE packet check is commented out at the pinned
// revision. Exercise the same rays with Kaiju's two bundle entry points.
func simdRefPackets(t *testing.T, tree, ref *BVH) {
	seed := simdRefRNG(0x1234567)
	for p := range 32 {
		z, y, x := seed.next(), seed.next(), seed.next()
		origin := matrix.NewVec3(x*10, y*10, -1-z*3)
		y, x = seed.next(), seed.next()
		corner := simdRefPoint{x * 10 * .8, y * 10 * .8, 0}
		size := .5 + seed.next()*2
		var rays [256]Ray
		var hits [256]Hit
		var blocked [256]bool
		for i := range rays {
			target := corner.Add(simdRefPoint{size * float32(i%16) / 15, size * float32(i/16) / 15, 0})
			rays[i] = Ray{Origin: origin, Direction: simdRefWiden(target).Subtract(origin), Limit: matrix.FloatMax}
		}
		n := tree.IntersectBundle(rays[:], hits[:])
		m := tree.IsOccludedBundle(rays[:], blocked[:])
		expectedCount := 0
		for i, r := range rays {
			expected := simdRefTrace(ref, r)
			simdRefCheck(t, p*256+i, hits[i], expected)
			if expected.Prim != NoPrimitive {
				expectedCount++
			}
			if blocked[i] != (expected.Prim != NoPrimitive) {
				t.Fatalf("packet %d ray %d: occlusion mismatch", p, i)
			}
		}
		if n != expectedCount || m != expectedCount {
			t.Fatalf("packet %d: counts %d,%d want %d", p, n, m, expectedCount)
		}
	}
}

func TestUpstreamSIMDReference(t *testing.T) {
	soup, grid := simdRefSoup(), simdRefGrid()
	ref := simdRefBuild(soup, false)
	indexed := simdRefBuild(grid, false)
	// Use the same scalar-built topology for both sides in the kernel tests.
	for _, layout := range []struct {
		name string
		id   Layout
	}{{"Wide4", Wide4}, {"Wide8", Wide8}} {
		for _, scene := range []struct {
			name      string
			tree      *BVH
			instances bool
		}{{"Soup", ref, false}, {"Grid", indexed, false}, {"TLAS", ref, true}} {
			t.Run(layout.name+"/"+scene.name, func(t *testing.T) {
				tree := *scene.tree
				if err := tree.SetLayout(layout.id); err != nil {
					t.Fatal(err)
				}
				target := &tree
				if scene.instances {
					target = simdRefTLAS(t, target)
				}
				simdRefCompare(t, target, scene.tree, scene.instances)
			})
		}
	}
	for _, build := range []struct {
		name string
		id   Builder
	}{{"SAH", SAH}, {"Bonsai", Bonsai}, {"BonsaiHQ", BonsaiHQ}, {"Spatial", Spatial}} {
		t.Run("Build/"+build.name, func(t *testing.T) {
			tree, err := New(soup.verts, nil, Options{Builder: build.id})
			if err != nil {
				t.Fatal(err)
			}
			oracle := ref
			if build.id == Spatial {
				oracle = simdRefBuild(soup, true)
			}
			if build.id == SAH || build.id == Spatial {
				got, want := tree.SAHCost(), oracle.SAHCost()
				if tree.NodeCount() != oracle.NodeCount() || !(matrix.Abs(got-want) <= 1e-3*got) {
					t.Fatalf("got %d nodes, SAH %g; scalar %d nodes, SAH %g", tree.NodeCount(), got, oracle.NodeCount(), want)
				}
			}
			simdRefCompare(t, tree, oracle, false)
		})
	}
	t.Run("Packets", func(t *testing.T) { simdRefPackets(t, ref, ref) })
}
