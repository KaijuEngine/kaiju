//go:build (windows || linux || darwin) && !android && !ios

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"strings"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
)

func TestVulkanGPUSelection(t *testing.T) {
	integrated := GPUPhysicalDevice{
		handle:         unsafe.Pointer(new(byte)),
		Properties:     GPUPhysicalDeviceProperties{VendorID: 1, DeviceID: 2, DeviceType: gpu_types.PhysicalDeviceTypeIntegratedGpu},
		Features:       GPUPhysicalDeviceFeatures{SamplerAnisotropy: true},
		QueueFamilies:  []GPUQueueFamily{{IsGraphics: true, HasPresentSupport: true}},
		SurfaceFormats: []gpu_types.SurfaceFormat{{}},
		PresentModes:   []gpu_types.PresentMode{0},
	}
	for _, name := range requiredDeviceExtensions() {
		integrated.Extensions = append(integrated.Extensions, GPUPhysicalDeviceExtension{Name: strings.TrimRight(name, "\x00")})
	}
	discrete := integrated
	discrete.Properties.VendorID = 3
	discrete.Properties.DeviceType = gpu_types.PhysicalDeviceTypeDiscreteGpu
	unsupported := integrated
	unsupported.PresentModes = nil
	cpu := integrated
	cpu.Properties.DeviceType = gpu_types.PhysicalDeviceTypeCpu
	for _, tc := range []struct {
		id      string
		options []GPUPhysicalDevice
		want    int
	}{
		{"", []GPUPhysicalDevice{integrated, discrete, unsupported}, 1},
		{"0001:0002", []GPUPhysicalDevice{discrete, unsupported, integrated, integrated}, 2},
		{"3:2", []GPUPhysicalDevice{integrated, discrete}, 1},
		{"1:2", []GPUPhysicalDevice{discrete, unsupported, cpu}, -1},
		{"1:3", []GPUPhysicalDevice{integrated, discrete}, -1},
		{"broken", []GPUPhysicalDevice{integrated, discrete}, -1},
	} {
		t.Setenv("KAIJU_GPU_ID", tc.id)
		got, err := selectVulkanDevice(tc.options)
		if got != tc.want || (err != nil) != (tc.want < 0) || (err != nil && !strings.Contains(err.Error(), "KAIJU_GPU_ID")) {
			t.Errorf("KAIJU_GPU_ID=%q returned %d, %v, want index %d", tc.id, got, err, tc.want)
		}
	}
}
