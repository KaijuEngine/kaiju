package rendering

import (
	"testing"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

func TestVulkanSampleCountFlags(t *testing.T) {
	// Image metadata and physical device limits should agree for every
	// combination of the Vulkan sample bits, from 1 through 64.
	var samples gpu_types.SampleCountFlags
	for mask := range vk.SampleCountFlags(gpu_types.SampleSwapChainCount) {
		samples.FromVulkan(mask)
		if want := mapSampleCountFlags(mask); samples != want {
			t.Fatalf("FromVulkan(%#x) = %#x, want %#x", mask, samples, want)
		}
		if got := samples.ToVulkan(); got != mask {
			t.Fatalf("sample count mask %#x round trip = %#x", mask, got)
		}
	}
	if got := gpu_types.SampleSwapChainCount.ToVulkan(); got != 0 {
		t.Errorf("swapchain placeholder contributed Vulkan flags %#x", got)
	}
}
