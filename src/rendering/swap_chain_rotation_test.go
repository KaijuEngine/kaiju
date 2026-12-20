package rendering

import (
	"runtime"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/vulkan_const"
)

func TestRetainedDescriptorSlotsAfterResize(t *testing.T) {
	var state DrawInstanceViewState
	if state.missingDescriptorSlots(3) {
		t.Fatal("fresh groups have no allocation to retire")
	}
	state.generatedSets = true
	for i := range 3 {
		state.descriptorSets[i] = testDescriptorSetHandle(i + 1)
	}
	for _, n := range []int{0, 2, 3} {
		if state.missingDescriptorSlots(n) {
			t.Fatalf("lost usable descriptor sets at image count %d", n)
		}
	}
	if !state.missingDescriptorSlots(4) {
		t.Fatal("rotation exposed a null set in the fourth slot")
	}
	state.descriptorSets[3] = testDescriptorSetHandle(4)
	if state.missingDescriptorSlots(4) {
		t.Fatal("new allocation still marked for retirement")
	}
}

func TestSwapChainPreTransform(t *testing.T) {
	c := gpu_types.SurfaceCapabilities{
		CurrentTransform:    gpu_types.SurfaceTransformRotate270Bit,
		SupportedTransforms: gpu_types.SurfaceTransformRotate270Bit,
	}
	if swapChainPreTransform(c) != vulkan_const.SurfaceTransformRotate270Bit {
		t.Fatal("selected a transform the surface cannot present")
	}
	c.SupportedTransforms |= gpu_types.SurfaceTransformIdentityBit
	want := vulkan_const.SurfaceTransformFlagBits(vulkan_const.SurfaceTransformRotate270Bit)
	switch runtime.GOOS {
	case "android", "darwin", "ios":
		want = vulkan_const.SurfaceTransformIdentityBit
	}
	if got := swapChainPreTransform(c); got != want {
		t.Fatalf("swap chain transform %v, want %v", got, want)
	}
}

func TestMaterialFormatDuringWindowReplacement(t *testing.T) {
	d := new(GPUDevice)
	sc := &d.LogicalDevice.SwapChain
	size := matrix.Vec2i{1812, 2176}
	sc.Extent = size
	sc.Images = []TextureId{{Format: gpu_types.FormatB8g8r8a8Unorm}}
	old := sc.CopyAndReset()
	old.Images[0] = TextureId{}
	if sc.IsValid() || len(sc.Images) != 0 || sc.Extent != size {
		t.Fatal("detached surface retained images or lost its dimensions")
	}
	desc := RenderPassAttachmentDescription{Format: swapChainFormatKey}
	if got := desc.FormatToGpu(d); got != gpu_types.FormatB8g8r8a8Unorm {
		t.Fatalf("material format during suspension = %v", got)
	}
	sc.Images = []TextureId{{Format: gpu_types.FormatR8g8b8a8Unorm}}
	if got := desc.FormatToGpu(d); got != gpu_types.FormatR8g8b8a8Unorm {
		t.Fatalf("stale format after resume = %v", got)
	}
}
