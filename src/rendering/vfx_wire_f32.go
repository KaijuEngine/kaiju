//go:build !F64

package rendering

import "kaijuengine.com/vfx"

type gpuStyle = vfx.GPUStyle
type gpuMotion = vfx.GPUMotion
type gpuTick = vfx.GPUTick

func (h *vfxLayerHeader) packStyleAndMotion(p *vfx.GPUPlan) {
	h.curve = p.Curve
	copy(h.motion[:], p.Motion)
}

func copyTicks(dst []gpuTick, src []vfx.GPUTick)         { copy(dst, src) }
func packEventTicks(s *vfx.GPUStream, dst []gpuTick) int { return s.PackEvents(dst) }
