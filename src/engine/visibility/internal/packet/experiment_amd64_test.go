//go:build goexperiment.simd && amd64 && !purego

package packet_test

import (
	"simd/archsimd"
	"testing"

	"kaijuengine.com/engine/visibility/internal/packet"
)

// Match the assembly kernel's eight-lane inclusive slab tests, including
// parallel directions on a box face. Keep the experiment out of game builds.
func experimentalMask(p *packet.Rays3, x0, y0, z0, x1, y1, z1 float32) uint8 {
	zero := archsimd.Float32x8{}
	near := zero
	far := archsimd.LoadFloat32x8(p.Limit[:])
	pos := archsimd.BroadcastFloat32x8(0x1.fffffep127)
	neg := archsimd.BroadcastFloat32x8(-0x1.fffffep127)
	{
		inv := archsimd.LoadFloat32x8(p.X[:])
		lo, hi := archsimd.BroadcastFloat32x8(x0), archsimd.BroadcastFloat32x8(x1)
		a, b := inv.Mul(lo), inv.Mul(hi)
		parallel := neg.IfElse(lo.Greater(zero).Or(hi.Less(zero)), pos)
		near = near.Max(a.Min(b))
		far = far.Min(parallel.IfElse(inv.Equal(zero), a.Max(b)))
	}
	{
		inv := archsimd.LoadFloat32x8(p.Y[:])
		lo, hi := archsimd.BroadcastFloat32x8(y0), archsimd.BroadcastFloat32x8(y1)
		a, b := inv.Mul(lo), inv.Mul(hi)
		parallel := neg.IfElse(lo.Greater(zero).Or(hi.Less(zero)), pos)
		near = near.Max(a.Min(b))
		far = far.Min(parallel.IfElse(inv.Equal(zero), a.Max(b)))
	}
	{
		inv := archsimd.LoadFloat32x8(p.Z[:])
		lo, hi := archsimd.BroadcastFloat32x8(z0), archsimd.BroadcastFloat32x8(z1)
		a, b := inv.Mul(lo), inv.Mul(hi)
		parallel := neg.IfElse(lo.Greater(zero).Or(hi.Less(zero)), pos)
		near = near.Max(a.Min(b))
		far = far.Min(parallel.IfElse(inv.Equal(zero), a.Max(b)))
	}
	near.Store(p.Near[:])
	mask := near.LessEqual(far).ToBits()
	archsimd.ClearAVXUpperBits()
	return mask
}

func BenchmarkComparePacket3D(b *testing.B) {
	if !archsimd.X86.AVX2() {
		b.Skip("requires AVX2")
	}
	for _, impl := range []struct {
		name string
		mask func(*packet.Rays3, float32, float32, float32, float32, float32, float32) uint8
	}{{"Scalar", packet.Scalar3}, {"Experimental", experimentalMask}, {"Assembly", packet.Mask3}} {
		b.Run(impl.name, func(b *testing.B) {
			p := packet.Rays3{X: [8]float32{-1, -2, -4, -8, 0, 8, 4, 2}, Y: [8]float32{-2, 0, 2, 2, -2, 4, 0, -2}}
			for i := range p.Limit {
				p.Limit[i] = 16
				p.Z[i] = 1
			}
			ref := p
			for x := float32(-10); x < 10; x++ {
				got := impl.mask(&p, x, -3, 2, x+3, 4, 8)
				want := packet.Scalar3(&ref, x, -3, 2, x+3, 4, 8)
				if got != want {
					b.Fatalf("x=%v mask %x != %x", x, got, want)
				}
				for i := range p.Near {
					if got&(1<<i) != 0 && p.Near[i] != ref.Near[i] {
						b.Fatal("entry distance mismatch")
					}
				}
			}
			b.ReportAllocs()
			x := float32(-10)
			// Call each implementation directly as traversal does. Passing a
			// Go assembly function indirectly adds an extra ABI wrapper.
			switch impl.name {
			case "Scalar":
				for b.Loop() {
					packet.Scalar3(&p, x, -3, 2, x+3, 4, 8)
					x = nextX(x)
				}
			case "Experimental":
				for b.Loop() {
					experimentalMask(&p, x, -3, 2, x+3, 4, 8)
					x = nextX(x)
				}
			case "Assembly":
				for b.Loop() {
					packet.Mask3(&p, x, -3, 2, x+3, 4, 8)
					x = nextX(x)
				}
			}
		})
	}
}

func nextX(x float32) float32 {
	if x == 9 {
		return -10
	}
	return x + 1
}
