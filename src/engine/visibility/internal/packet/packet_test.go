package packet

import (
	"math"
	"math/rand/v2"
	"testing"
)

type mask2 func(*Rays2, float32, float32, float32, float32) uint8
type mask3 func(*Rays3, float32, float32, float32, float32, float32, float32) uint8

func TestMask(t *testing.T) { compareMasks(t, Mask2, Mask3) }

func compareMasks(t *testing.T, f2 mask2, f3 mask3) {
	rng := rand.New(rand.NewPCG(7291, 54))
	number := func() float32 {
		switch rng.IntN(16) {
		case 0, 1, 2:
			return 0
		case 3:
			return math.Float32frombits(1 << 31)
		case 4:
			return math.MaxFloat32
		case 5:
			return -math.MaxFloat32
		default:
			return float32(rng.IntN(21)-10) / 3
		}
	}
	for range 16000 {
		var p Rays3
		for i := range p.Limit {
			p.X[i], p.Y[i], p.Z[i] = number(), number(), number()
			p.Limit[i] = number()
		}
		var lo, hi [3]float32
		for i := range lo {
			a, b := number(), number()
			lo[i], hi[i] = min(a, b), max(a, b)
		}
		p2 := Rays2{p.X, p.Y, p.Limit}
		got := f2(&p2, lo[0], lo[1], hi[0], hi[1])
		if want := Scalar2(&p2, lo[0], lo[1], hi[0], hi[1]); got != want {
			t.Fatalf("Mask2(%+v,%v,%v)=%08b want %08b", p2, lo, hi, got, want)
		}
		ref := p
		got = f3(&p, lo[0], lo[1], lo[2], hi[0], hi[1], hi[2])
		if want := Scalar3(&ref, lo[0], lo[1], lo[2], hi[0], hi[1], hi[2]); got != want {
			t.Fatalf("Mask3(%+v,%v,%v)=%08b want %08b", p, lo, hi, got, want)
		}
		for i := range p.Limit {
			if got&(1<<i) != 0 && p.Near[i] != ref.Near[i] {
				t.Fatalf("lane %d near=%g want %g; %+v, bounds %v..%v", i, p.Near[i], ref.Near[i], p, lo, hi)
			}
		}
	}
}

func TestClosedSlabs(t *testing.T) {
	// Parallel at lower/upper faces, pointing away, tangent at limit, short
	// by one ULP, parallel outside, zero-length ray, disabled lane.
	p := Rays3{
		X:     [8]float32{0, 0, 1, 2, 2, 1, 0, 0},
		Y:     [8]float32{1, 2, -1, 1, 1, 0, 0, 1},
		Z:     [8]float32{0, 0, 1, -1, -1, 0, 0, 0},
		Limit: [8]float32{1, 2, 4, 1, math.Float32frombits(0x3f7fffff), 4, 0, -1},
	}
	if got := Mask3(&p, 0, 1, -1, .5, 2, 0); got != 0b1011 {
		t.Fatalf("3D got %08b", got)
	}
	p2 := Rays2{p.X, p.Y, p.Limit}
	if got := Mask2(&p2, 0, 1, .5, 2); got != 0b1011 {
		t.Fatalf("2D got %08b", got)
	}
	if got := Mask3(&p, 0, 0, 0, 0, 0, 0); got != 0x7f {
		t.Fatalf("zero box got %08b", got)
	}
}

func TestAllocation(t *testing.T) {
	if n := testing.AllocsPerRun(1000, func() {
		var p2 Rays2
		var p3 Rays3
		Mask2(&p2, -1, -1, 1, 1)
		Mask3(&p3, -1, -1, -1, 1, 1, 1)
	}); n != 0 {
		t.Fatalf("packet allocations: %v", n)
	}
}

func BenchmarkPacket(b *testing.B) {
	p := Rays3{
		X:     [8]float32{1, 2, 1.5, 0, -3, 2, 7, 1},
		Y:     [8]float32{-1, 0, -2, 2, 1, 2, 1.5, -1.5},
		Z:     [8]float32{2, 1.25, 1, 2, 1, 1, 2, -2},
		Limit: [8]float32{1, 8, 7, 10, 8, 8, 1, 10},
	}
	q := Rays2{p.X, p.Y, p.Limit}
	b.Run("Mask2", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			Mask2(&q, 1, -1, 3, 1)
		}
	})
	b.Run("Scalar2", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			Scalar2(&q, 1, -1, 3, 1)
		}
	})
	b.Run("Mask3", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			Mask3(&p, 1, -1, 0, 3, 1, 2)
		}
	})
	b.Run("Scalar3", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			Scalar3(&p, 1, -1, 0, 3, 1, 2)
		}
	})
}
