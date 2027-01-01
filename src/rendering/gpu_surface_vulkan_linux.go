//go:build linux && !android

/******************************************************************************/
/* vulkan.x11.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"fmt"
	"slices"

	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func (g *GPUSurface) createImpl(instance *GPUInstance, window RenderingContainer) error {
	var surface vk.Surface
	create := vk.XlibSurfaceCreateInfoKHRHelper
	if slices.Contains(window.GetInstanceExtensions(), "VK_KHR_wayland_surface\x00") {
		create = vk.WaylandSurfaceCreateInfoKHRHelper
	}
	result := create(
		window.PlatformWindow(), window.PlatformInstance(), vk.Instance(instance.handle), &surface)
	g.handle = uint64(surface)
	if result != vulkan_const.Success {
		return fmt.Errorf("failed to create the vulkan surface, result: %d", int(result))
	}
	return nil
}
