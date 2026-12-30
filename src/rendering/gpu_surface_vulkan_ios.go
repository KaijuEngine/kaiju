package rendering

import (
	"fmt"

	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func (g *GPUSurface) createImpl(instance *GPUInstance, window RenderingContainer) error {
	var surface vk.Surface
	result := vk.CreateWindowSurface(vk.Instance(instance.handle), window.PlatformWindow(), nil, &surface)
	if result != vulkan_const.Success {
		return fmt.Errorf("vkCreateMetalSurfaceEXT: %d", result)
	}
	g.handle = uint64(surface)
	return nil
}
