//go:build !jungleprofile

package rendering

import (
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
)

const extraJungleQueries = 0

type jungleProfile struct{}

func (*jungleProfile) endCapture() {}

func (*GPUDevice) profileJungleDraw(*gpuDrawQueries, gpuDrawClass, vk.CommandBuffer, []DrawInstanceGroup, *Shader, unsafe.Pointer, RenderViewFrame, RenderLayerMask) bool {
	return false
}
func (*GPUDevice) copyJungleIDs(vk.CommandBuffer) {}
func (*gpuTimer) readJungleIDs(int)               {}
