// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"testing"

	"kaijuengine.com/rendering/gpu_types"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestVulkanAnisotropyLimit(t *testing.T) {
	for _, tc := range []struct {
		limit           uint32
		deviceMax, want float32
		enabled         bool
	}{
		{0, 16, 16, true},
		{1, 16, 1, false},
		{2, 16, 2, true},
		{4, 16, 4, true},
		{8, 4, 4, true},
		{16, 16, 16, true},
	} {
		info := textureSamplerInfo(6, gpu_types.FilterLinear, tc.deviceMax, tc.limit)
		if info.MaxAnisotropy != tc.want || (info.AnisotropyEnable == vc.True) != tc.enabled ||
			info.MagFilter != vc.FilterLinear || info.MinFilter != vc.FilterLinear || info.MipmapMode != vc.SamplerMipmapModeLinear {
			t.Errorf("limit %d on device %g: %+v", tc.limit, tc.deviceMax, info)
		}
	}
	if textureSamplerInfo(6, gpu_types.FilterNearest, 16, 1) != textureSamplerInfo(6, gpu_types.FilterNearest, 16, 0) ||
		textureSamplerInfo(1, gpu_types.FilterLinear, 16, 1) != textureSamplerInfo(1, gpu_types.FilterLinear, 16, 0) {
		t.Fatal("anisotropy override changed nearest or single-level sampling")
	}
}
