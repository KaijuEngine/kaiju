/******************************************************************************/
/* gpu_device_image.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
)

func (g *GPUDevice) CreateImage(id *TextureId, properties gpu_types.MemoryPropertyFlags, req GPUImageCreateRequest) error {
	defer tracing.NewRegion("GPUDevice.CreateImage").End()
	return g.createImageImpl(id, properties, req)
}

func (g *GPUDevice) CreateTextureSampler(mipLevels uint32, filter gpu_types.Filter) (gpu_types.Sampler, error) {
	defer tracing.NewRegion("GPULogicalDevice.CreateTextureSampler").End()
	return g.createTextureSamplerImpl(mipLevels, filter)
}

func (g *GPUDevice) TransitionImageLayout(vt *TextureId, newLayout gpu_types.ImageLayout, aspectMask gpu_types.ImageAspectFlags, newAccess gpu_types.AccessFlags, cmd *CommandRecorder) {
	defer tracing.NewRegion("GPUDevice.TransitionImageLayout").End()
	g.transitionImageLayoutImpl(vt, newLayout, aspectMask, newAccess, cmd)
}

func (g *GPUDevice) noteRawImageWrite(image gpu_types.Image) {
	// Handle-only writes may bypass the originating Texture's revision.
	g.stationary.writes.Add(1)
	g.LogicalDevice.materialTexels.invalidate(image)
	g.LogicalDevice.surfaceImages.invalidate(image)
	if CookUniformMaps {
		invalidateUniformMaps()
	}
}

func (g *GPUDevice) CopyBufferToImage(buffer gpu_types.Buffer, image gpu_types.Image, width, height uint32, layerCount int) {
	defer tracing.NewRegion("GPUDevice.CopyBufferToImage").End()
	if width > 0 && height > 0 && layerCount > 0 {
		g.noteRawImageWrite(image)
	}
	g.copyBufferToImageImpl(buffer, image, width, height, layerCount)
}

func (g *GPUDevice) WriteBufferToImageRegion(image gpu_types.Image, requests []GPUImageWriteRequest) error {
	defer tracing.NewRegion("GPUDevice.WriteBufferToImageRegion").End()
	if len(requests) > 0 {
		g.noteRawImageWrite(image)
	}
	return g.writeBufferToImageRegionImpl(image, requests)
}
