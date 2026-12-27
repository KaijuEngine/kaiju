package engine_entity_data_material

import (
	"errors"

	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/terrainvt"
)

// The render thread owns Vulkan commands and the GPU staging buffers.
// Host.RunOnRenderThread completes synchronously, keeping participant
// geometry stable until the entire batch has reached the CPU page cache.
func (v *terrainVolume) RenderRVTPages(pages []terrainvt.RenderPage) error {
	err := errors.New("RVT GPU writer unavailable on this device")
	v.key.host.RunOnRenderThread(func(device *rendering.GPUDevice) {
		err = device.RenderRVTPages(pages)
	})
	return err
}
