//go:build !surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

const surfaceRequestStores = false

type surfaceVisible struct{}

func (*surfaceVisible) completed(int, *SurfaceGIStats) {}

func (g *GPUDevice) prepareVisible(state *globalUniformBufferSet, view RenderViewFrame, src SurfaceSources) SurfaceGIStats {
	g.releaseSurfaceGI(state, true)
	return SurfaceGIStats{Fallback: "visible receivers require surfacegi"}
}
func (*surfaceVisible) destroy(*GPUDevice) {}
func (*surfaceVisible) binding(*DrawInstanceViewState, *skySurface, int) (gpu_types.Buffer, int, int) {
	return gpu_types.Buffer{}, 0, 0
}
func (*surfaceVisible) orderDraws(RenderViewFrame, RenderLayerMask, []ShaderDraw, []*Material, []bool) {
}
func (*surfaceVisible) record(*GPUDevice, *globalUniformBufferSet, vk.CommandBuffer, vk.Extent2D, RenderViewFrame) {
}
