// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"os"
	"testing"

	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/internal/texfilter"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestDirectionalShadowSamplers(t *testing.T) {
	// The cascade shaders gather raw depths and filter the comparisons.
	// Ring scrolling also needs repeat addressing across the physical seam.
	for _, name := range materialShadowPasses {
		data, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/passes/" + name)
		if err != nil {
			t.Fatal(err)
		}
		pass, err := NewRenderPassData(string(data))
		if err != nil {
			t.Fatal(err)
		}
		img := pass.Compile(&GPUDevice{}).AttachmentDescriptions[0].Image
		info := textureSamplerInfo(img.MipLevels, img.Filter, 16, 0)
		if info.AnisotropyEnable != vc.False || info.AddressModeU != vc.SamplerAddressModeRepeat ||
			info.AddressModeV != vc.SamplerAddressModeRepeat {
			t.Errorf("%s: expected an isotropic repeat sampler, got %+v", name, info)
		}
	}
}

func TestMaterialAnisotropy(t *testing.T) {
	var view RenderViewFrame
	var pass RenderPass
	var group DrawInstanceGroup
	view.Options.Lighting.MaxAnisotropy = 4
	for _, tc := range []struct {
		name  string
		layer RenderLayerMask
		want  int
	}{
		{"opaque", RenderLayerWorld, 4},
		{"transparent", RenderLayerMaterialPreview, 4},
		{"opaque", RenderLayerUI, 0},
		{"ui_css", RenderLayerWorld, 0},
		{"gizmo_overlay", RenderLayerEditor, 0},
		{"editor_pick", RenderLayerEditorPicking, 0},
		{"light_offscreen", RenderLayerWorld, 0},
	} {
		group.Layer, pass.construction.Name = tc.layer, tc.name
		if got := view.materialAnisotropy(&pass, &group); got != tc.want {
			t.Errorf("pass %q layer %d got %d, want %d", tc.name, tc.layer, got, tc.want)
		}
	}
}

func TestCompositeColorSampler(t *testing.T) {
	want := textureSamplerInfo(1, gpu_types.FilterLinear, 16, 0)
	want.AnisotropyEnable = vc.False
	for _, name := range []string{"opaque.color", "ui_opaque.color", "ui_css.color"} {
		img := RenderPassAttachmentImageCompiled{Name: name, Filter: gpu_types.FilterLinear, MipLevels: 1}
		if got := img.samplerInfo(16); got != want {
			t.Errorf("%s must keep bilinear filtering without anisotropy: %+v", name, got)
		}
		img.MipLevels = 4
		if img.samplerInfo(16) != textureSamplerInfo(4, img.Filter, 16, 0) {
			t.Errorf("changed mipmapped sampling for %s", name)
		}
		img.MipLevels, img.Filter = 1, gpu_types.FilterCubicImg
		if img.samplerInfo(16) != textureSamplerInfo(1, img.Filter, 16, 0) {
			t.Errorf("changed cubic sampling for %s", name)
		}
	}
	img := RenderPassAttachmentImageCompiled{Name: "custom.color", Filter: gpu_types.FilterLinear, MipLevels: 1}
	if img.samplerInfo(16) != textureSamplerInfo(1, img.Filter, 16, 0) {
		t.Fatal("changed an unrelated attachment")
	}
}

func TestProfileSampler(t *testing.T) {
	var g GPUDevice
	var original, trilinear gpu_types.Sampler
	original.Handle, trilinear.Handle = 1, 2
	var tex Texture
	tex.MipLevels, tex.Sampler, tex.profileFilter = 6, original, true
	g.LogicalDevice.profileSamplers = map[profileSamplerKey]gpu_types.Sampler{
		{mips: 6, limit: 1}: trilinear,
	}
	want := trilinear
	if texfilter.MaxAnisotropy() == 1 {
		want = original
	}
	if g.materialSampler(&tex, 1) != want || g.materialSampler(&tex, 0) != original || tex.Sampler != original {
		t.Fatal("view-specific sampler selection affected a shared texture")
	}
	tex.profileFilter = false
	if g.materialSampler(&tex, 1) != original {
		t.Fatal("profile applied to an ineligible texture")
	}
}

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
