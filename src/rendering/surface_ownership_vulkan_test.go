//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"slices"
	"testing"
	"unsafe"
	"weak"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

const ownershipRenderer = "../editor/editor_embedded_content/editor_content/renderer/"

func TestSurfaceOwnershipEligibility(t *testing.T) {
	read := func(path string, v any) {
		t.Helper()
		b, err := os.ReadFile(ownershipRenderer + path)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	var shader ShaderData
	read("shaders/pbr_opaque.shader", &shader)
	fixture := func(studio bool) (*RenderPass, *Material) {
		t.Helper()
		p := selectionPassFixture(t, "opaque")
		s := NewShader(shader.Compile())
		s.RenderId.graphicsPipeline.Handle = unsafe.Pointer(new(int))
		s.RenderId.visibleCompatible = true
		s.DriverData.setup(&s.data)
		s.renderPass = weak.Make(p)
		pipeline := "pbr_opaque"
		if studio {
			// Simulate a bound property program with the same model columns
			// and atlas interface, using the real stock Studio blend state.
			s.data.modules = &materialModules{}
			s.data.PropertyVersion = ShaderPropertyVersion
			s.data.DrawInstanceData = "material/example"
			pipeline = "basic"
		}
		var raw ShaderPipelineData
		read("pipelines/"+pipeline+".shaderpipeline", &raw)
		cfg := raw.Compile(&GPUPhysicalDevice{})
		s.pipelineInfo = &cfg
		m := &Material{Shader: s, renderPass: p, pipelineInfo: cfg, shaderInfo: s.data}
		if !ownershipEligible(p, m) {
			t.Fatalf("rejected %s with model inputs %+v", pipeline, s.DriverData.AttributeDescriptions)
		}
		return p, m
	}
	p, m := fixture(false)
	if ownershipEligible(nil, m) || ownershipEligible(p, nil) || ownershipEligible(p, &Material{}) {
		t.Fatal("accepted missing pass or shader")
	}
	for _, studio := range []bool{false, true} {
		uncheckedPass, unverified := fixture(studio)
		unverified.Shader.RenderId.visibleCompatible = false
		if ownershipEligible(uncheckedPass, unverified) {
			t.Fatal("accepted shader without verified surface layout")
		}
		for name, mutate := range map[string]func(*ShaderPipelineDataCompiled){
			"topology": func(q *ShaderPipelineDataCompiled) {
				q.InputAssembly.Topology = gpu_enums.PrimitiveTopologyTriangleStrip
			},
			"restart":      func(q *ShaderPipelineDataCompiled) { q.InputAssembly.PrimitiveRestart = true },
			"front":        func(q *ShaderPipelineDataCompiled) { q.Rasterization.FrontFace = gpu_enums.FrontFaceClockwise },
			"two sided":    func(q *ShaderPipelineDataCompiled) { q.Rasterization.CullMode = 0 },
			"displacement": func(q *ShaderPipelineDataCompiled) { q.Rasterization.DepthBiasEnable = true },
			"clamp":        func(q *ShaderPipelineDataCompiled) { q.Rasterization.DepthClampEnable = true },
			"depth ties":   func(q *ShaderPipelineDataCompiled) { q.DepthStencil.DepthCompareOp = gpu_enums.CompareOpLessOrEqual },
			"depth write":  func(q *ShaderPipelineDataCompiled) { q.DepthStencil.DepthWriteEnable = false },
			"depth test":   func(q *ShaderPipelineDataCompiled) { q.DepthStencil.DepthTestEnable = false },
			"stencil":      func(q *ShaderPipelineDataCompiled) { q.DepthStencil.StencilTestEnable = true },
			"sample count": func(q *ShaderPipelineDataCompiled) { q.Multisample.RasterizationSamples = gpu_types.SampleCount2Bit },
			"alpha":        func(q *ShaderPipelineDataCompiled) { q.Multisample.AlphaToCoverageEnable = true },
			"blend": func(q *ShaderPipelineDataCompiled) {
				q.ColorBlendAttachments[0].BlendEnable = true
				q.ColorBlendAttachments[0].SrcColorBlendFactor = gpu_enums.BlendFactorZero
			},
			"mask": func(q *ShaderPipelineDataCompiled) { q.ColorBlendAttachments[0].ColorWriteMask = 0 },
		} {
			pass, mat := fixture(studio)
			mutate(mat.Shader.pipelineInfo)
			if ownershipEligible(pass, mat) {
				t.Errorf("accepted %s change, Studio=%v", name, studio)
			}
		}
	}
	for name, mutate := range map[string]func(*RenderPass, *Shader){
		"depth clear":        func(p *RenderPass, _ *Shader) { p.construction.ImageClears[3].Depth = 0 },
		"no depth":           func(p *RenderPass, _ *Shader) { p.textures[3].Image.Reset() },
		"wrong pass":         func(_ *RenderPass, s *Shader) { s.renderPass = weak.Make(new(RenderPass)) },
		"shader replacement": func(_ *RenderPass, s *Shader) { s.RenderId.graphicsPipeline.Reset() },
		"geometry":           func(_ *RenderPass, s *Shader) { s.data.Geometry = "other.geom" },
		"tessellation":       func(_ *RenderPass, s *Shader) { s.RenderId.teseModule.Handle = unsafe.Pointer(new(int)) },
		"model":              func(_ *RenderPass, s *Shader) { s.DriverData.AttributeDescriptions[2].Offset = 64 },
		"atlas":              func(_ *RenderPass, s *Shader) { s.data.surfaceGIAtlas = false },
		"skin":               func(_ *RenderPass, s *Shader) { s.data.DrawInstanceData = "skinned" },
	} {
		pass, mat := fixture(false)
		mutate(pass, mat.Shader)
		if ownershipEligible(pass, mat) {
			t.Errorf("accepted %s mismatch", name)
		}
	}
}

func TestSurfaceOwnershipModules(t *testing.T) {
	for _, tool := range []string{"glslc", "spirv-val"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not available", tool)
		}
	}
	for _, stage := range []spirv.ExecutionModel{spirv.Vertex, spirv.Fragment} {
		suffix, other := ".vert", spirv.Fragment
		if stage == spirv.Fragment {
			suffix, other = ".frag", spirv.Vertex
		}
		for _, opt := range []string{"-O0", "-O"} {
			cmd := exec.Command("glslc", opt, ownershipRenderer+"src/firsthit_owner"+suffix, "-o", "-")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			code, err := cmd.Output()
			if err != nil {
				t.Fatalf("%s %s: %s: %v", suffix, opt, stderr.String(), err)
			}
			validate := exec.Command("spirv-val", "--target-env", "vulkan1.0", "-")
			validate.Stdin = bytes.NewReader(code)
			if out, err := validate.CombinedOutput(); err != nil {
				t.Fatalf("%s %s: %s: %v", suffix, opt, out, err)
			}
			if !ownershipModule(code, stage) || ownershipModule(code, other) || ownershipModule(code[:8], stage) {
				t.Errorf("bad ownership module validation %s %s", suffix, opt)
			}
		}
	}
}

func TestSurfaceOwnershipPack(t *testing.T) {
	corners := make([]matrix.Vec3, 9)
	for i := range corners {
		corners[i] = matrix.Vec3{matrix.Float(i), -2, 3}
	}
	a, b := matrix.Mat4Identity(), matrix.Mat4Identity()
	a.Translate(matrix.Vec3{2, -3, 4})
	ordered := []ownershipPlacement{{2, 1, a}, {0, 2, b}}
	offset, err := ownershipInput(corners, ordered)
	if err != nil || offset != 112 {
		t.Fatalf("model offset %d: %v", offset, err)
	}
	data := make([]byte, offset+64*len(ordered))
	o := surfaceOwnership{modelOffset: vk.DeviceSize(offset), input: &geometryBlock{mapped: data}}
	o.pack(corners, ordered)
	if !slices.Equal(o.draws, []ownershipDraw{{6, 3}, {0, 6}}) {
		t.Fatalf("original face numbering lost: %v", o.draws)
	}
	for i, v := range unsafe.Slice((*[3]float32)(unsafe.Pointer(&data[0])), len(corners)) {
		if v != [3]float32{float32(i), -2, 3} {
			t.Fatalf("changed corner %d: %v", i, v)
		}
	}
	ordered[0].Model = b
	if got := *(*[2]gpuMat4)(unsafe.Pointer(&data[offset])); got != [2]gpuMat4{packMat4(a), packMat4(b)} {
		t.Fatalf("bad model stream: %v", got)
	}
	if !ownershipOrder(nil, 2) || !ownershipOrder([]uint32{}, 2) || !ownershipOrder([]uint32{1}, 2) ||
		!ownershipOrder([]uint32{1, 0}, 2) || !ownershipOrder([]uint32{4095, 0, 63, 64}, 4096) ||
		ownershipOrder([]uint32{0, 0}, 2) || ownershipOrder([]uint32{2}, 2) || ownershipOrder([]uint32{64, 0, 64}, 65) ||
		ownershipOrder(nil, 4097) || ownershipOrder(nil, 0) {
		t.Fatal("invalid placement subset handling")
	}
}

func TestSurfaceOwnershipInvalid(t *testing.T) {
	corners := make([]matrix.Vec3, 9)
	m := matrix.Mat4Identity()
	bad := m
	bad[8] = matrix.Float(math.NaN())
	for i, list := range [][]ownershipPlacement{
		nil, {{0, 1, m}}, {{0, 2, m}, {1, 1, m}}, {{0, 3, m}, {1, 0, m}}, {{0, 3, bad}},
		{{math.MaxUint32, 1, m}}, {{1, math.MaxUint32, m}}, make([]ownershipPlacement, 4097),
	} {
		if _, err := ownershipInput(corners, list); err == nil {
			t.Errorf("accepted malformed placement case %d", i)
		}
	}
	full := make([]matrix.Vec3, 65536*3)
	if _, err := ownershipInput(full, []ownershipPlacement{{0, 65536, m}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ownershipInput(append(full, corners[:3]...), []ownershipPlacement{{0, 65537, m}}); err == nil {
		t.Fatal("accepted too many faces")
	}
	corners[8][1] = matrix.Float(math.Inf(1))
	for _, p := range [][]matrix.Vec3{nil, corners[:8], corners} {
		if _, err := ownershipInput(p, []ownershipPlacement{{0, 3, m}}); err == nil {
			t.Error("accepted malformed corners")
		}
	}
	var o surfaceOwnership
	o.destroy(nil)
	if o.prepare(nil, 1, 1, gpu_types.FormatD32Sfloat, nil, nil, nil, nil) == nil || o.record(vk.NullCommandBuffer, m, m, gpu_types.Buffer{}, 0, 4, nil) == nil {
		t.Fatal("accepted missing device or command buffer")
	}
}

func TestSurfaceOwnershipRange(t *testing.T) {
	limits := GPUPhysicalDeviceLimits{MaxImageDimension2D: 4096, MaxFramebufferWidth: 4096, MaxFramebufferHeight: 4096,
		MaxViewportDimensions: [2]uint32{4096, 4096}, MaxStorageBufferRange: 1280 * 720 * 4, MaxPushConstantsSize: 128,
		MaxVertexInputAttributes: 5, MaxVertexInputBindings: 2, MaxVertexInputAttributeOffset: 48, MaxVertexInputBindingStride: 64}
	extent := vk.Extent2D{Width: 1280, Height: 720}
	for _, depth := range depthFormatCandidates() {
		if got, err := ownershipExtent(1280, 720, depth, &limits); err != nil || got != extent {
			t.Fatalf("%v: %v %v", depth, got, err)
		}
	}
	if _, err := ownershipExtent(1280, 720, gpu_types.FormatR32Uint, &limits); err == nil {
		t.Fatal("accepted color as depth")
	}
	for _, pair := range [][2]int{{0, 1}, {1, -1}, {4097, 1}, {1, 4097}, {1281, 720}} {
		if _, err := ownershipExtent(pair[0], pair[1], gpu_types.FormatD32Sfloat, &limits); err == nil {
			t.Errorf("accepted extent %v", pair)
		}
	}
	const size = 1280 * 720 * 4
	r, ok := ownershipCopy(extent, 12, size+12)
	if !ok || r.BufferOffset != 12 || r.BufferRowLength != 0 || r.BufferImageHeight != 0 || r.ImageExtent != (vk.Extent3D{Width: 1280, Height: 720, Depth: 1}) ||
		r.ImageSubresource != (vk.ImageSubresourceLayers{AspectMask: vk.ImageAspectFlags(vc.ImageAspectColorBit), LayerCount: 1}) {
		t.Fatalf("bad copy: %+v", r)
	}
	for _, pair := range [][2]uint64{{1, size + 12}, {12, size + 11}, {12, 4}, {math.MaxUint64 - 3, math.MaxUint64}} {
		if _, ok := ownershipCopy(extent, pair[0], pair[1]); ok {
			t.Errorf("accepted range %v", pair)
		}
	}
}

func TestSurfaceOwnershipVertexABI(t *testing.T) {
	p := ownershipPipelineInfo(vk.Extent2D{Width: 1, Height: 1}, nil, nil, nil, nil)
	stages := unsafe.Slice(p.PStages, p.StageCount)
	if len(stages) != 2 || stages[0].Stage != vc.ShaderStageVertexBit || stages[1].Stage != vc.ShaderStageFragmentBit ||
		p.PInputAssemblyState.Topology != vc.PrimitiveTopologyTriangleList || p.PInputAssemblyState.PrimitiveRestartEnable != vc.False ||
		p.PMultisampleState.RasterizationSamples != vc.SampleCount1Bit {
		t.Fatal("ownership must use a single-sample triangle list without a geometry shader")
	}
	v := p.PVertexInputState
	bindings := unsafe.Slice(v.PVertexBindingDescriptions, v.VertexBindingDescriptionCount)
	if len(bindings) != 2 || bindings[0] != (vk.VertexInputBindingDescription{Binding: 0, Stride: 12, InputRate: vc.VertexInputRateVertex}) ||
		bindings[1] != (vk.VertexInputBindingDescription{Binding: 1, Stride: 64, InputRate: vc.VertexInputRateInstance}) || unsafe.Sizeof(gpuMat4{}) != 64 {
		t.Fatalf("mismatched vertex and instance stride: %v", bindings)
	}
	attrs := unsafe.Slice(v.PVertexAttributeDescriptions, v.VertexAttributeDescriptionCount)
	if len(attrs) != 5 || attrs[0] != (vk.VertexInputAttributeDescription{Format: vc.FormatR32g32b32Sfloat}) {
		t.Fatalf("expected one FP32 xyz and four model columns: %v", attrs)
	}
	for i, a := range attrs[1:] {
		if a != (vk.VertexInputAttributeDescription{Binding: 1, Location: uint32(i + 1), Offset: uint32(i * 16), Format: vc.FormatR32g32b32a32Sfloat}) {
			t.Fatalf("bad matrix column %d: %+v", i, a)
		}
	}
}

func TestSurfaceOwnershipRaster(t *testing.T) {
	depth := gpu_types.FormatD24UnormS8Uint
	r := ownershipPassInfo(depth)
	a := unsafe.Slice(r.PAttachments, r.AttachmentCount)
	if len(a) != 2 || a[0].Format != vc.FormatR32Uint || a[0].LoadOp != vc.AttachmentLoadOpClear || a[0].StoreOp != vc.AttachmentStoreOpStore ||
		a[0].FinalLayout != vc.ImageLayoutTransferSrcOptimal || a[1].Format != depth.ToVulkan() || a[1].LoadOp != vc.AttachmentLoadOpClear ||
		a[1].StoreOp != vc.AttachmentStoreOpDontCare || r.PSubpasses.PDepthStencilAttachment.Attachment != 1 {
		t.Fatalf("bad owner/depth pair: %+v", a)
	}
	deps := unsafe.Slice(r.PDependencies, r.DependencyCount)
	if len(deps) != 2 || deps[0].SrcAccessMask&vk.AccessFlags(vc.AccessTransferReadBit) == 0 || deps[0].SrcAccessMask&vk.AccessFlags(vc.AccessDepthStencilAttachmentWriteBit) == 0 ||
		deps[1].DstAccessMask&vk.AccessFlags(vc.AccessTransferReadBit) == 0 {
		t.Fatalf("missing transfer dependency: %v", deps)
	}
	e := vk.Extent2D{Width: 800, Height: 600}
	p := ownershipPipelineInfo(e, nil, nil, nil, nil)
	if p.PViewportState.PScissors.Extent != e || *p.PViewportState.PViewports != (vk.Viewport{Width: 800, Height: 600, MaxDepth: 1}) ||
		p.PColorBlendState.AttachmentCount != 1 || p.PColorBlendState.PAttachments.ColorWriteMask != vk.ColorComponentFlags(vc.ColorComponentRBit) ||
		p.PColorBlendState.PAttachments.BlendEnable != vc.False || p.PDepthStencilState.DepthCompareOp != vc.CompareOpLess {
		t.Fatal("incorrect ID raster state")
	}
	for _, name := range []string{"basic", "pbr_opaque"} {
		data, err := os.ReadFile(ownershipRenderer + "pipelines/" + name + ".shaderpipeline")
		if err != nil {
			t.Fatal(err)
		}
		var raw ShaderPipelineData
		if err = json.Unmarshal(data, &raw); err != nil {
			t.Fatal(err)
		}
		s := raw.Compile(&GPUPhysicalDevice{})
		rast, d := p.PRasterizationState, p.PDepthStencilState
		if s.Rasterization.FrontFace.ToVulkan() != rast.FrontFace || s.Rasterization.CullMode.ToVulkan() != rast.CullMode ||
			s.Rasterization.DepthBiasEnable || s.Rasterization.DepthClampEnable || s.Rasterization.DiscardEnable ||
			s.Multisample.RasterizationSamples != gpu_types.SampleCount1Bit || s.Multisample.AlphaToCoverageEnable ||
			s.DepthStencil.DepthCompareOp.ToVulkan() != d.DepthCompareOp || !s.DepthStencil.DepthTestEnable || !s.DepthStencil.DepthWriteEnable ||
			s.DepthStencil.StencilTestEnable || d.DepthTestEnable != vc.True || d.DepthWriteEnable != vc.True {
			t.Errorf("raster drift from %s", name)
		}
	}
}
