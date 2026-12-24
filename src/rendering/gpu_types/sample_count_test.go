package gpu_types

import "testing"

func TestVulkanSampleCountRoundTrip(t *testing.T) {
	for _, input := range append([]SampleCountFlags{0, SampleCount1Bit | SampleCount4Bit}, SampleCountFlagBits[:]...) {
		var result SampleCountFlags
		result.FromVulkan(input.ToVulkan())
		if result != input {
			t.Errorf("sample count %#x returned %#x", input, result)
		}
	}
}
