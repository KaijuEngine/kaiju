//go:build F64

package packet

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestDoublePackets(t *testing.T) {
	r := rand.New(rand.NewPCG(7291, 54))
	number := func() float64 {
		switch r.IntN(16) {
		case 0, 1:
			return 0
		case 2:
			return math.Copysign(0, -1)
		case 3:
			return math.MaxFloat64
		case 4:
			return -math.MaxFloat64
		default:
			return float64(r.IntN(21)-10) / 3
		}
	}
	for range 16000 {
		var p ViewRays
		for i := range p.Limit {
			p.X[i], p.Y[i], p.Z[i], p.Limit[i] = number(), number(), number(), number()
		}
		var lo, hi [3]float64
		for i := range lo {
			a, b := number(), number()
			lo[i], hi[i] = min(a, b), max(a, b)
		}
		ref := p
		got := p.Mask(lo[0], lo[1], lo[2], hi[0], hi[1], hi[2])
		want := scalar64(&ref, lo[0], lo[1], lo[2], hi[0], hi[1], hi[2])
		if got != want {
			t.Fatalf("Mask(%+v,%v,%v)=%08b want %08b", p, lo, hi, got, want)
		}
		for i := range p.Limit {
			if got&(1<<i) != 0 && p.Near[i] != ref.Near[i] {
				t.Fatalf("lane %d near=%g want %g", i, p.Near[i], ref.Near[i])
			}
		}
	}
}
