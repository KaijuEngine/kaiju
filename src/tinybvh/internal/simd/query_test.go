package simd

import (
	"math"
	"math/rand/v2"
	"testing"

	"kaijuengine.com/matrix"
)

type kernels struct {
	box       func(*Boxes, *Ray, *[8]Float) uint32
	tri       func(*Tris, *Ray, *Hits) uint32
	packetBox func(*Rays, *[2][3]Float, *[8]Float) uint32
	packetTri func(*Rays, *[3][3]Float, *Hits) uint32
}

var nativeQuery = kernels{Box, Triangle, PacketBox, PacketTriangle}
var scalarQuery = kernels{boxScalar, triangleScalar, packetBoxScalar, packetTriangleScalar}

func TestQueries(t *testing.T) { compareQueries(t, nativeQuery) }

func compareQueries(t *testing.T, fn kernels) {
	t.Helper()
	rng := rand.New(rand.NewPCG(437, 83))
	value := func() Float { return Float(rng.Float64())*2 - 1 }
	check := func(name string, got, want uint32, h, expected *Hits) {
		t.Helper()
		if got != want {
			t.Fatalf("%s mask = %08b, want %08b", name, got, want)
		}
		for i := range 8 {
			if want&(1<<i) != 0 && h.Det[i] != expected.Det[i] {
				t.Fatalf("%s lane %d determinant %g, want %g", name, i, h.Det[i], expected.Det[i])
			}
			if want&(1<<i) != 0 && (h.T[i] != expected.T[i] || h.U[i] != expected.U[i] || h.V[i] != expected.V[i]) {
				t.Fatalf("%s lane %d = (%g,%g,%g), want (%g,%g,%g)", name, i, h.T[i], h.U[i], h.V[i], expected.T[i], expected.U[i], expected.V[i])
			}
		}
	}
	for n := range 4096 {
		var b Boxes
		var tri Tris
		var rays Rays
		for i := range 8 {
			rays.Limit[i] = value() * 10
			for k := range 3 {
				tri.A[k][i], tri.E1[k][i], tri.E2[k][i] = value(), value(), value()
				a, c := value(), value()
				b.Min[k][i], b.Max[k][i] = min(a, c), max(a, c)
				rays.Origin[k][i], rays.Direction[k][i] = value(), value()
				if rng.IntN(4) == 0 {
					rays.Direction[k][i] = 0
				}
			}
		}
		i := n % 8
		r := rays.lane(i)
		var pair [16]Float
		for j := range 2 {
			for k := range 3 {
				pair[8*j+k] = b.Min[k][j]
				pair[8*j+k+4] = b.Max[k][j]
			}
			pair[8*j+3], pair[8*j+7] = Float(math.NaN()), Float(math.Inf(-1))
		}
		var gotNear, wantNear [2]Float
		wantMask := pairScalar(&pair, &r, &wantNear)
		gotMask := Pair(&pair, &r, &gotNear)
		if gotMask != wantMask || (gotMask&1 != 0 && gotNear[0] != wantNear[0]) || (gotMask&2 != 0 && gotNear[1] != wantNear[1]) {
			t.Fatalf("binary pair mask %02b near %v, want %02b near %v for %v ray %v", gotMask, gotNear, wantMask, wantNear, pair, r)
		}
		box := [2][3]Float{lane(&b.Min, i), lane(&b.Max, i)}
		face := [3][3]Float{lane(&tri.A, i), lane(&tri.E1, i), lane(&tri.E2, i)}
		var h, w Hits
		mask := boxScalar(&b, &r, &w.T)
		check("box", fn.box(&b, &r, &h.T), mask, &h, &w)
		h = Hits{}
		check("box4", Box4(&b, &r, &h.T), mask&15, &h, &w)
		h, w = Hits{}, Hits{}
		check("packet box", fn.packetBox(&rays, &box, &h.T), packetBoxScalar(&rays, &box, &w.T), &h, &w)
		h, w = Hits{}, Hits{}
		mask = triangleScalar(&tri, &r, &w)
		check("triangle", fn.tri(&tri, &r, &h), mask, &h, &w)
		h = Hits{}
		check("triangle4", Triangle4(&tri, &r, &h), mask&15, &h, &w)
		h, w = Hits{}, Hits{}
		check("packet triangle", fn.packetTri(&rays, &face, &h), packetTriangleScalar(&rays, &face, &w), &h, &w)
	}
}

func TestQueryLaneMasks(t *testing.T) {
	// Include all 256 masks, with backfacing triangles in odd lanes and
	// zero-area triangles in the inactive lanes. The origin is on a box face.
	r := Ray{Origin: [3]Float{0, .25, 1}, Direction: [3]Float{0, 0, -1}, Limit: Float(math.Inf(1))}
	for mask := range uint32(256) {
		var b Boxes
		var tri Tris
		for i := range 8 {
			b.Max[0][i], b.Max[1][i] = 1, 1
			if mask&(1<<i) == 0 {
				b.Min[0][i] = .125
				continue
			}
			tri.E1[i%2][i], tri.E2[1-i%2][i] = 1, 1
		}
		var h Hits
		if got := Box(&b, &r, &h.T); got != mask {
			t.Fatalf("Box got %08b, want %08b", got, mask)
		}
		if got := Triangle(&tri, &r, &h); got != mask {
			t.Fatalf("Triangle got %08b, want %08b", got, mask)
		}
		for i := 4; i < 8; i++ {
			h.T[i], h.U[i], h.V[i] = -2, -3, -4
		}
		if got := Box4(&b, &r, &h.T); got != mask&15 {
			t.Fatalf("Box4 got %08b, want %08b", got, mask&15)
		}
		if got := Triangle4(&tri, &r, &h); got != mask&15 {
			t.Fatalf("Triangle4 got %08b, want %08b", got, mask&15)
		}
		for i := 4; i < 8; i++ {
			if h.T[i] != -2 || h.U[i] != -3 || h.V[i] != -4 {
				t.Fatalf("four-wide kernel wrote lane %d", i)
			}
		}
	}
}

func TestQueryBoundaries(t *testing.T) {
	// Both windings, edge, vertex, origin, exact limit, parallel, outside.
	tri := [3][3]Float{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}
	box := [2][3]Float{{0, 0, 0}, {1, 1, 0}}
	rays := Rays{
		Origin:    Vec{{.25, .5, .5, 0, .25, .25, .25, 1.25}, {.25, .25, .5, 0, .25, .25, .25, .25}, {1, -1, 1, 1, 0, 1, 1, 1}},
		Direction: Vec{{Float(math.Copysign(0, -1))}, {}, {-2, 1, -1, -1, -1, -1, 0, -1}},
		Limit:     [8]Float{1, 2, 2, 2, 1, 1, 2, 2},
	}
	var h Hits
	if mask := PacketTriangle(&rays, &tri, &h); mask != 0x1f || h.T[0] != .5 || h.U[0] != .25 || h.V[0] != .25 || h.T[4] != 0 {
		t.Fatalf("triangle packet %#x, %+v", mask, h)
	}
	if mask := PacketBox(&rays, &box, &h.T); mask != 0x3f || h.T[0] != .5 || h.T[4] != 0 {
		t.Fatalf("box packet %#x, %+v", mask, h)
	}
	tiny := Float(matrix.FloatSmallestNonzero)
	for i := range 8 {
		rays.Origin[2][i] = tiny
		rays.Direction[2][i] = -tiny
	}
	if mask := PacketBox(&rays, &box, &h.T); mask != 0x7f || h.T[0] != 1 {
		t.Fatalf("subnormal packet %#x, %+v", mask, h)
	}
}

func BenchmarkQueries(b *testing.B) {
	var bounds Boxes
	var tri Tris
	var rays Rays
	for i := range 8 {
		bounds.Max[0][i], bounds.Max[1][i] = 1, 1
		tri.E1[0][i], tri.E2[1][i] = 1, 1
		rays.Origin[2][i] = 1
		rays.Direction[0][i], rays.Direction[1][i], rays.Direction[2][i] = Float(i)*.12, .25, -1
		rays.Limit[i] = 2
	}
	r := rays.lane(2)
	box := [2][3]Float{{0, 0, 0}, {1, 1, 0}}
	face := [3][3]Float{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}
	var h Hits
	b.Run(Backend()+"/box4", func(b *testing.B) {
		for b.Loop() {
			Box4(&bounds, &r, &h.T)
		}
	})
	b.Run(Backend()+"/triangle4", func(b *testing.B) {
		for b.Loop() {
			Triangle4(&tri, &r, &h)
		}
	})
	for _, run := range []struct {
		name string
		fn   kernels
	}{{Backend(), nativeQuery}, {"reference", scalarQuery}} {
		b.Run(run.name+"/box", func(b *testing.B) {
			for b.Loop() {
				run.fn.box(&bounds, &r, &h.T)
			}
		})
		b.Run(run.name+"/triangle", func(b *testing.B) {
			for b.Loop() {
				run.fn.tri(&tri, &r, &h)
			}
		})
		b.Run(run.name+"/packetBox", func(b *testing.B) {
			for b.Loop() {
				run.fn.packetBox(&rays, &box, &h.T)
			}
		})
		b.Run(run.name+"/packetTriangle", func(b *testing.B) {
			for b.Loop() {
				run.fn.packetTri(&rays, &face, &h)
			}
		})
	}
}

func BenchmarkPair(b *testing.B) {
	pair := [16]Float{-1, -1, 1, 3, 1, 1, 2, 1, -1, -1, 2, 1, 1, 1, 3, 1}
	r := Ray{Direction: [3]Float{.1, .2, 1}, Limit: 4}
	var near [2]Float
	b.Run(Backend(), func(b *testing.B) {
		for b.Loop() {
			Pair(&pair, &r, &near)
		}
	})
	b.Run("reference", func(b *testing.B) {
		for b.Loop() {
			pairScalar(&pair, &r, &near)
		}
	})
}
