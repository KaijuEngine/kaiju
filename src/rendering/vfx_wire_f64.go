//go:build F64

package rendering

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// The compute kernels consume 32-bit words even for a double-precision
// simulation. Preserve serials, flags and counts as exact integers.
type gpuStyle struct {
	Color         matrix.Color
	Width, Height float32
	Reserved      [2]float32
}

type gpuMotion struct {
	Kind                                uint32
	Gain, Frequency, Speed              float32
	Axis                                [3]float32
	Inward                              float32
	Seed, PointOffset, PointCount, Side uint32
}

type gpuTick struct {
	Origin       [3]float32
	First        uint32
	Acceleration [3]float32
	Count        uint32
}

func (h *vfxLayerHeader) packStyleAndMotion(p *vfx.GPUPlan) {
	for i, v := range p.Curve {
		h.curve[i] = gpuStyle{v.Color, float32(v.Width), float32(v.Height), [2]float32{float32(v.Reserved[0]), float32(v.Reserved[1])}}
	}
	for i, v := range p.Motion {
		h.motion[i] = gpuMotion{v.Kind, float32(v.Gain), float32(v.Frequency), float32(v.Speed), vfxVec3(v.Axis), float32(v.Inward), v.Seed, v.PointOffset, v.PointCount, v.Side}
	}
}

func copyTicks(dst []gpuTick, src []vfx.GPUTick) {
	for i, t := range src {
		dst[i] = gpuTick{vfxVec3(t.Origin), t.First, vfxVec3(t.Acceleration), t.Count}
	}
}

func packEventTicks(s *vfx.GPUStream, dst []gpuTick) int {
	return s.WriteEventTicks(func(at int, src []vfx.GPUTick) {
		copyTicks(dst[at:], src)
	}, func(at int, seed, offset, count uint32) {
		dst[at].First = seed
		dst[at+1].First, dst[at+1].Count = offset, count
	})
}
