// Copyright (c) 2015-present Brent Farris. MIT License.

// Package coordinates describes the raster boundary shared by Kaiju's renderers.
// Cameras and assets stay right-handed and Y-up. The common projection already
// maps +Y to the top of a positive-height Vulkan viewport. Direct3D applies
// the opposite viewport Y mapping, so compensate once in its vertex compiler.
// Neither adapter reflects world Z or changes a material's front face.
package coordinates

const (
	MinDepth        = 0
	MaxDepth        = 1
	Direct3DVertexY = "--flip-vert-y"
)

// Direct3DViewport returns the native D3D12_VIEWPORT layout.
func Direct3DViewport(width, height float32) [6]float32 {
	return [6]float32{0, 0, width, height, MinDepth, MaxDepth}
}

// Direct3DFrontCCW accounts for the native pipeline's fixed back-face cull.
// Front culling is implemented by swapping which face counts as front.
func Direct3DFrontCCW(counterClockwise, cullFront bool) bool {
	return counterClockwise != cullFront
}
