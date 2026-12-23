package rendering

import (
	"errors"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// Vulkan types remain in shared renderer code, but no surface can be
// created in a browser. Keep this target free of native extensions.
const (
	vkGeometryShaderValid = vulkan_const.False
	vkInstanceFlags       = 0
	compositeAlpha        = 0
)

func preTransform(gpu_types.SwapChainSupportDetails) vk.SurfaceTransformFlags { return 0 }
func vkColorSpace(gpu_types.SurfaceFormat) vulkan_const.ColorSpace            { return 0 }
func vkInstanceExtensions() []string                                          { return nil }
func vkDeviceExtensions() []string                                            { return nil }

func (*GPUSurface) createImpl(*GPUInstance, RenderingContainer) error {
	return errors.ErrUnsupported
}
