//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"math"
	"os"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestSurfaceRequestsResources(t *testing.T) {
	var o surfaceRequests
	if o.prepare(nil, 1, 1, gpu_types.FormatD32Sfloat, nil, nil, nil, nil, nil) == nil ||
		o.record(vk.NullCommandBuffer, matrix.Mat4Identity(), matrix.Mat4Identity(), nil) == nil {
		t.Fatal("accepted unprepared request pass")
	}
	o.destroy(nil)
	var g GPUDevice
	data := &geometryBlock{capacity: 4096}
	data.buffer.Handle = unsafe.Pointer(new(int))
	l := &g.PhysicalDevice.Properties.Limits
	*l = GPUPhysicalDeviceLimits{MaxStorageBufferRange: 1 << 24, MaxFragmentCombinedOutputResources: 1,
		MaxDescriptorSetStorageBuffers: 1, MaxPerStageDescriptorStorageBuffers: 1,
		MaxFramebufferWidth: 4096, MaxFramebufferHeight: 4096, MaxViewportDimensions: [2]uint32{4096, 4096},
		MaxImageDimension2D: 4096, MaxPushConstantsSize: 128, MaxVertexInputAttributes: 5,
		MaxVertexInputBindings: 2, MaxVertexInputBindingStride: 64, MaxVertexInputAttributeOffset: 48}
	if _, err := requestResources(&g, gpu_types.FormatD32Sfloat, data); err == nil {
		t.Fatal("accepted unsupported fragment stores")
	}
	g.PhysicalDevice.Features.FragmentStoresAndAtomics = true
	for _, depth := range depthFormatCandidates() {
		f, err := requestResources(&g, depth, data)
		if err != nil || !formatHasStencil(f) || f != opaqueStencilFormat(depth) {
			t.Fatal(depth, f, err)
		}
		if _, err := requestExtent(1280, 720, f, l); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := requestResources(&g, gpu_types.FormatR32Uint, data); err == nil {
		t.Fatal("accepted color depth")
	}
	for _, size := range []int{0, -4, 13, 1<<24 + 4} {
		data.capacity = size
		if _, err := requestResources(&g, gpu_types.FormatD32Sfloat, data); err == nil {
			t.Fatal("accepted invalid storage", size)
		}
	}
	for _, dims := range [][2]int{{0, 1}, {1, 0}, {1025, 1024}, {1920, 1080}, {math.MaxInt, math.MaxInt}} {
		if _, err := requestExtent(dims[0], dims[1], gpu_types.FormatD32SfloatS8Uint, l); err == nil {
			t.Fatal("accepted invalid pixel range", dims)
		}
	}
}

func TestSurfaceRequestsDepthTies(t *testing.T) {
	p := requestPassInfo(gpu_types.FormatD24UnormS8Uint)
	d, sub, dep := p.PAttachments, p.PSubpasses, p.PDependencies
	if p.AttachmentCount != 1 || p.SubpassCount != 1 || p.DependencyCount != 1 || sub.ColorAttachmentCount != 0 ||
		sub.PDepthStencilAttachment.Attachment != 0 || d.Format != vc.FormatD24UnormS8Uint || d.LoadOp != vc.AttachmentLoadOpClear ||
		d.StencilLoadOp != vc.AttachmentLoadOpClear || d.StoreOp != vc.AttachmentStoreOpDontCare || d.StencilStoreOp != vc.AttachmentStoreOpDontCare ||
		dep.SrcSubpass != vc.SubpassExternal || dep.DstSubpass != 0 || dep.SrcAccessMask&vk.AccessFlags(vc.AccessDepthStencilAttachmentWriteBit) == 0 {
		t.Fatal("request target or reuse dependency")
	}
	extent := vk.Extent2D{Width: 1280, Height: 720}
	infos := requestPipelineInfo(extent, nil, nil, nil, nil)
	base := ownershipPipelineInfo(extent, nil, nil, nil, nil)
	// TestOpaqueDepthFirstWinner exhaustively enumerates all ties and
	// clear-plane samples in these two states. Compare the actual states.
	write, mark := opaqueDepthStates(*base.PDepthStencilState)
	for i, info := range infos {
		want := [2]vk.PipelineDepthStencilStateCreateInfo{write, mark}[i]
		if info.StageCount != uint32(i+1) || info.PColorBlendState.AttachmentCount != 0 || info.PColorBlendState.PAttachments != nil ||
			*info.PDepthStencilState != want || *info.PRasterizationState != *base.PRasterizationState ||
			*info.PViewportState.PViewports != *base.PViewportState.PViewports || info.PMultisampleState.RasterizationSamples != vc.SampleCount1Bit {
			t.Fatal("invalid request draw", i)
		}
	}
}

func TestSurfaceRequestsModules(t *testing.T) {
	path := ownershipRenderer + "spv/firsthit_"
	code, err := os.ReadFile(path + "request.frag.spv")
	if err != nil {
		t.Fatal(err)
	}
	if !requestFragmentModule(code) || requestFragmentModule(code[:8]) || requestFragmentModule(code[1:]) {
		t.Fatal("request module interface")
	}
	for _, file := range []string{"owner.frag.spv", "owner.vert.spv"} {
		wrong, err := os.ReadFile(path + file)
		if err != nil || requestFragmentModule(wrong) {
			t.Fatal("accepted non-request module", file, err)
		}
	}
	m, err := spirv.Parse(code)
	if err != nil {
		t.Fatal(err)
	}
	for name, alter := range map[string]func(*spirv.Interface){
		"missing early tests": func(s *spirv.Interface) { s.ExecutionModes = []spirv.ExecutionMode{{Mode: 7}} },
		"depth replacement":   func(s *spirv.Interface) { s.ExecutionModes = append(s.ExecutionModes, spirv.ExecutionMode{Mode: 12}) },
		"output":              func(s *spirv.Interface) { s.Outputs = s.Inputs },
		"interpolated":        func(s *spirv.Interface) { s.Inputs[0].Flat = false },
		"wrong builtin":       func(s *spirv.Interface) { s.Inputs[1].BuiltIn = nil },
		"wrong binding":       func(s *spirv.Interface) { s.Descriptors[0].Binding = 1 },
		"readonly":            func(s *spirv.Interface) { s.Descriptors[0].NonWritable = true },
		"missing words":       func(s *spirv.Interface) { s.Descriptors[0].Block = nil },
		"wrong stride":        func(s *spirv.Interface) { s.Descriptors[0].Block.RuntimeStride = 8 },
		"wrong type":          func(s *spirv.Interface) { s.Descriptors[0].Block.Type.Members[0].Type.Element.Kind = spirv.Float },
	} {
		s, err := m.Reflect("main", spirv.Fragment)
		if err != nil {
			t.Fatal(err)
		}
		alter(s)
		if requestFragmentInterface(s) {
			t.Errorf("accepted %s", name)
		}
	}
}
