//go:build !surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

const surfaceRequestStores = false

func opaqueRelayCode() []byte { return nil }
func opaqueTileCode() []byte  { return nil }

type surfaceVisible struct{}

type surfaceTransfer struct{}

func (*chartDraw) pieceMeshCurrent(*skySurface) bool { return false }

func (*surfaceGPU) preparePieces(*GPUDevice, []charts.Placement, []*skySurface, int, surfaceBlockAllocator) error {
	return errors.New("piece lighting requires surfacegi")
}

func (*surfaceTransfer) destroy(*GPUDevice, bool) {}

func (*surfaceTransfer) exteriorSafe(*GlobalShaderData, *SurfaceSources) bool { return false }

func (*surfaceGPU) buildTransfer(*GPUDevice, []charts.Placement, []*skySurface, charts.Layout, int, int, surfaceBlockAllocator) error {
	return errors.New("surface transfer requires surfacegi")
}
func (*surfaceGPU) updateTransfer(*GPUDevice, SurfaceSources, surfaceBlockAllocator, *SurfaceGIStats, *GlobalShaderData) error {
	return errors.New("surface transfer requires surfacegi")
}
func (*surfaceGPU) recordTransfer(*GPUDevice, *CommandRecorder) {}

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
func (*surfaceVisible) record(*GPUDevice, *globalUniformBufferSet, *CommandRecorder, vk.Extent2D, RenderViewFrame) {
}
