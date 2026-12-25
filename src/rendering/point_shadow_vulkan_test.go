// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestPointShadowPassContract(t *testing.T) {
	src, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/passes/light_depth.renderpass")
	if err != nil {
		t.Fatal(err)
	}
	data, err := NewRenderPassData(string(src))
	if err != nil {
		t.Fatal(err)
	}
	var device GPUDevice
	pass := data.Compile(&device)
	if !pointShadowPass(&pass) {
		t.Fatalf("stock depth pass rejected: %+v", pass)
	}
	for name, change := range map[string]func(*RenderPassDataCompiled){
		"missing attachment": func(p *RenderPassDataCompiled) { p.AttachmentDescriptions = nil },
		"missing depth":      func(p *RenderPassDataCompiled) { p.SubpassDescriptions[0].DepthStencilAttachment = nil },
		"format":             func(p *RenderPassDataCompiled) { p.AttachmentDescriptions[0].Format = gpu_types.FormatD32Sfloat },
		"samples":            func(p *RenderPassDataCompiled) { p.AttachmentDescriptions[0].Samples = gpu_types.SampleCount2Bit },
		"load":               func(p *RenderPassDataCompiled) { p.AttachmentDescriptions[0].LoadOp = gpu_types.AttachmentLoadOpLoad },
		"discard": func(p *RenderPassDataCompiled) {
			p.AttachmentDescriptions[0].StoreOp = gpu_types.AttachmentStoreOpDontCare
		},
		"clear": func(p *RenderPassDataCompiled) { p.ImageClears[0].Depth = 0 },
		"layout": func(p *RenderPassDataCompiled) {
			p.AttachmentDescriptions[0].FinalLayout = gpu_types.ImageLayoutUndefined
		},
		"no reader wait": func(p *RenderPassDataCompiled) { p.SubpassDependencies[0].SrcAccessMask = 0 },
		"no writer wait": func(p *RenderPassDataCompiled) {
			p.SubpassDependencies[1].SrcStageMask = gpu_types.PipelineStageEarlyFragmentTestsBit
		},
		"region local":       func(p *RenderPassDataCompiled) { p.SubpassDependencies[1].DependencyFlags = 1 },
		"missing dependency": func(p *RenderPassDataCompiled) { p.SubpassDependencies = p.SubpassDependencies[:1] },
	} {
		p := data.Compile(&device)
		change(&p)
		if pointShadowPass(&p) {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestPointShadowImage(t *testing.T) {
	limits := GPUPhysicalDeviceLimits{
		MaxImageDimensionCube: 1024, MaxImageDimension2D: 2048, MaxImageArrayLayers: 6,
		MaxFramebufferWidth: 1024, MaxFramebufferHeight: 1024, MaxViewportDimensions: [2]uint32{1024, 1024},
	}
	req, err := pointShadowImage(512, &limits)
	if err != nil {
		t.Fatal(err)
	}
	if req.ImageType != gpu_types.ImageType2d || req.Extent != (matrix.Vec3i{512, 512, 1}) ||
		req.Flags.ToVulkan() != vk.ImageCreateFlags(vc.ImageCreateCubeCompatibleBit) ||
		req.ArrayLayers != 6 || req.MipLevels != 1 || req.Format != gpu_types.FormatD16Unorm ||
		req.Tiling != gpu_types.ImageTilingOptimal || req.Samples != gpu_types.SampleCount1Bit ||
		req.Usage.ToVulkan() != vk.ImageUsageFlags(vc.ImageUsageSampledBit|vc.ImageUsageDepthStencilAttachmentBit) {
		t.Fatalf("unexpected cube image request: %+v", req)
	}
	id := TextureId{Format: req.Format, MipLevels: req.MipLevels, LayerCount: int(req.ArrayLayers)}
	for layer := range id.LayerCount {
		face := pointShadowFace(&id, layer)
		want := vk.ImageSubresourceRange{AspectMask: vk.ImageAspectFlags(vc.ImageAspectDepthBit),
			BaseArrayLayer: uint32(layer), LayerCount: 1, LevelCount: 1}
		if face.ViewType != vc.ImageViewType2d || face.Format != vc.FormatD16Unorm || face.SubresourceRange != want {
			t.Fatalf("layer %d: %+v", layer, face)
		}
	}
	for _, size := range []int{-1, 0, 1025, math.MaxInt} {
		if _, err := pointShadowImage(size, &limits); err == nil {
			t.Errorf("accepted invalid side %d", size)
		}
	}
	for _, field := range []*uint32{&limits.MaxImageDimensionCube, &limits.MaxImageDimension2D, &limits.MaxImageArrayLayers,
		&limits.MaxFramebufferWidth, &limits.MaxFramebufferHeight, &limits.MaxViewportDimensions[0], &limits.MaxViewportDimensions[1]} {
		old := *field
		*field = 5
		if _, err := pointShadowImage(512, &limits); err == nil {
			t.Error("ignored device limit")
		}
		*field = old
	}
}

func TestPointShadowCubeDisabled(t *testing.T) {
	var cube pointShadowCube
	for _, g := range []*GPUDevice{nil, {}} {
		if err := cube.prepare(g, nil, 512); err == nil || cube.depth.IsValid() || cube.bytes != 0 {
			t.Fatal("published cube on an inactive device")
		}
		cube.destroy(g)
	}
}
