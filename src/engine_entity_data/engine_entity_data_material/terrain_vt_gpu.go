package engine_entity_data_material

import (
	"errors"

	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/terrainvt"
)

// The render thread snapshots the page inputs before returning. Its compute
// pass writes directly into the persistent atlas before receivers sample it.
func (v *terrainVolume) RenderRVTPages(pages []terrainvt.RenderPage) error {
	atlas := v.renderTarget
	if atlas == nil {
		return errors.New("RVT GPU writer needs an active projection")
	}
	err := errors.New("RVT GPU writer unavailable on this device")
	v.key.host.RunOnRenderThread(func(device *rendering.GPUDevice) {
		err = device.RenderRVTPages(pages, atlas)
	})
	return err
}
