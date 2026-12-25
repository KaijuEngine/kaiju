// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/json"
	"os"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

type shadowProofFixture struct {
	g      *GPUDevice
	p      *RenderPass
	view   RenderViewFrame
	u      *globalUniformBufferSet
	global *GlobalShaderData
	draws  []ShaderDraw
	mats   []*Material
	active []bool
	clears []vk.ClearValue
}

func newShadowProofFixture(t *testing.T, count int) *shadowProofFixture {
	t.Helper()
	if narrowGPUFloats {
		t.Skip("stationary proofs are disabled for narrow uploads")
	}
	read := func(path string) []byte {
		b, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/" + path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	g := new(GPUDevice)
	g.PhysicalDevice.Properties.Limits.MinUniformBufferOffsetAlignment = 256
	rp, err := NewRenderPassData(string(read("passes/light_depth.renderpass")))
	if err != nil {
		t.Fatal(err)
	}
	p := &RenderPass{Handle: vk.RenderPass(unsafe.Pointer(new(int))), construction: rp.Compile(g)}
	var sd ShaderData
	var pipeline ShaderPipelineData
	if err := json.Unmarshal(read("shaders/light_depth.shader"), &sd); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(read("pipelines/light_depth.shaderpipeline"), &pipeline); err != nil {
		t.Fatal(err)
	}
	info := pipeline.Compile(&g.PhysicalDevice)
	shader := NewShader(sd.Compile())
	shader.DriverData.setup(&shader.data)
	shader.pipelineInfo = &info
	shader.RenderId.graphicsPipeline.Handle = unsafe.Pointer(new(int))
	shader.RenderId.descriptorSetLayout.Handle = unsafe.Pointer(new(int))
	shader.RenderId.stationary, shader.RenderId.stationaryShadow = stationaryPipeline(shader,
		read("spv/"+shader.data.Vertex), read("spv/"+shader.data.Fragment))
	if !stationaryDepthProgram(shader) {
		t.Fatal("ordinary depth program rejected")
	}
	m := &Material{Shader: shader, renderPass: p}
	view := RenderViewFrame{View: new(RenderView), Enabled: true}
	view.Options.pointShadows = true
	owner := new(pointShadowView)
	owner.plan.count = count
	u := &globalUniformBufferSet{points: owner}
	global := new(GlobalShaderData)
	g.globalUniforms = map[*RenderView]*globalUniformBufferSet{view.View: u}
	for i := range count {
		light := 2*i + 1 // separate the light index from its shadow slot
		owner.plan.slots[i].light = int32(light)
		global.LightInfos[light] = GPULightInfo{Type: int32(LightTypePoint), ShadowIndex: int32(i)}
		c := &owner.cubes[i]
		c.depth = TextureId{Width: pointShadowSize, Height: pointShadowSize, LayerCount: cubeMapSides,
			Layout: gpu_types.ImageLayoutShaderReadOnlyOptimal, Format: gpu_types.FormatD16Unorm,
			Samples: gpu_types.SampleCount1Bit, MipLevels: 1}
		c.depth.Image.Handle, c.depth.Memory.Handle = unsafe.Pointer(new(int)), unsafe.Pointer(new(int))
		c.depth.Sampler.Handle, c.depth.View.Handle = unsafe.Pointer(new(int)), unsafe.Pointer(new(int))
		for j := range cubeMapSides {
			c.faces[j].Handle, c.buffers[j].Handle = unsafe.Pointer(new(int)), unsafe.Pointer(new(int))
		}
		owner.sampled[i] = c.depth
	}
	mesh := &Mesh{}
	mesh.MeshId.vertexBuffer.Handle, mesh.MeshId.indexBuffer.Handle = unsafe.Pointer(new(int)), unsafe.Pointer(new(int))
	mesh.MeshId.indexCount, mesh.MeshId.vertexCount = 6, 4
	size := (LightShadowShaderData{}).Size()
	group := NewDrawInstanceGroup(mesh, size, nil)
	group.Instances, group.MaterialInstance = make([]DrawInstance, 2), m
	state := group.viewStateForView(view.View)
	state.generatedSets = true
	state.descriptorLayout = shader.RenderId.descriptorSetLayout
	state.visibleCount = 2
	state.frameData = DrawInstanceFrameData{ready: true, visibleCount: 2, raw: make([]byte, size*2)}
	state.instanceCapacity.Commit(4)
	state.instanceBuffer.size, state.instanceBuffer.bindingId = 256, 1
	for frame := range 2 {
		u.mapped[frame] = unsafe.Pointer(global)
		u.buffers[frame].Handle = unsafe.Pointer(new(int))
		state.descriptorSets[frame].Handle = unsafe.Pointer(new(int))
		state.instanceBuffer.buffers[frame].Handle = unsafe.Pointer(new(int))
		state.instanceBuffer.memories[frame].Handle = unsafe.Pointer(new(int))
		state.rawData.byteMapping[frame] = unsafe.Pointer(&make([]byte, 4*256)[0])
		if !group.uploadCapturedInstances(frame, state) {
			t.Fatal("failed to upload")
		}
		sig := descriptorSignatureForDrawGroup(m, &group, state, frame, g.descriptorGeneration, state.descriptorSets[frame],
			u.buffers[frame], nil, NewDescriptorWriteSignature())
		state.descriptorCache.ShouldWrite(frame, sig)
	}
	f := &shadowProofFixture{g: g, p: p, view: view, u: u, global: global, draws: []ShaderDraw{{material: m, instanceGroups: []DrawInstanceGroup{group}}},
		mats: []*Material{m}, active: []bool{true}, clears: make([]vk.ClearValue, 1)}
	f.clears[0].SetDepthStencil(1, 0)
	return f
}

func (f *shadowProofFixture) face(s *stationaryShadows, i int) bool {
	slot, face := i/cubeMapSides, i%cubeMapSides
	v := f.view
	v.pointFace = (int(f.u.points.plan.slots[slot].light)+1)<<3 | face
	f.p.Buffer = f.u.points.cubes[slot].buffers[face]
	ext := vk.Extent2D{Width: pointShadowSize, Height: pointShadowSize}
	return s.record(f.g, f.p, v, v.LayerMask(), f.draws, f.mats, f.active, ext, f.clears)
}

func (f *shadowProofFixture) snapshot(s *stationaryShadows) bool {
	*s = stationaryShadows{}
	for i := range f.u.points.plan.count * cubeMapSides {
		if !f.face(s, i) {
			return false
		}
	}
	return s.accepts(f.g, nil, f.view)
}

func TestStationaryShadowSnapshot(t *testing.T) {
	f := newShadowProofFixture(t, 2)
	var a, b stationaryShadows
	if a.equal(&b) || !f.snapshot(&a) || a.count != 1 || a.used != 2*(LightShadowShaderData{}).Size() || a.faces != 12 {
		t.Fatal("incomplete or duplicated caster stream")
	}
	f.g.Painter.currentFrame = 1
	if !f.snapshot(&b) || !a.equal(&b) || !b.equal(&a) {
		t.Fatal("rotating equivalent slots changed the key")
	}
	if n := testing.AllocsPerRun(20, func() {
		if !f.snapshot(&b) || !a.equal(&b) {
			panic("changed capture")
		}
	}); n != 0 {
		t.Fatalf("allocated %f times per snapshot", n)
	}
	t.Logf("%d bytes for up to %d point cubes", unsafe.Sizeof(a), len(a.cubes))
	group := &f.draws[0].instanceGroups[0]
	state := group.viewStates[f.view.View]
	state.frameData.raw[group.instanceSize]++
	state.upload.add(1, 2)
	if f.snapshot(&b) || !group.uploadCapturedInstances(1, state) || !f.snapshot(&b) || a.equal(&b) {
		t.Fatal("pending or changed second instance missed")
	}
	a = b
	group.Mesh.geometryRevision++
	if !f.snapshot(&b) || a.equal(&b) {
		t.Fatal("changed geometry retained")
	}
	a = b
	f.mats[0].Shader.RenderId.stationary++
	if !f.snapshot(&b) || a.equal(&b) {
		t.Fatal("reloaded pipeline retained")
	}
	a = b
	f.u.points.cubes[1].faces[4].Handle = unsafe.Pointer(new(int))
	if !f.snapshot(&b) || a.equal(&b) {
		t.Fatal("replacement cube face retained")
	}
	c := &f.u.points.cubes[1]
	var sample Texture
	sample.View = c.faces[3]
	if !b.aliases(&sample) {
		t.Fatal("cube face exposed as an ordinary input")
	}
	sample.View.Handle = unsafe.Pointer(new(int))
	if b.aliases(&sample) {
		t.Fatal("independent texture rejected")
	}
	sample.Memory = c.depth.Memory
	if !b.aliases(&sample) {
		t.Fatal("cube allocation exposed as an ordinary input")
	}
}

func TestStationaryShadowOriginal(t *testing.T) {
	f := newShadowProofFixture(t, 1)
	group := &f.draws[0].instanceGroups[0]
	state := group.viewStates[f.view.View]
	source := &Mesh{MeshId: group.Mesh.MeshId}
	group.Mesh.virtual = &virtualMesh{original: source}
	var a, b stationaryShadows
	if f.snapshot(&a) {
		t.Fatal("missing original accepted")
	}
	state.geometry.original = source
	if !f.snapshot(&a) || a.draws[0].mesh.Value() != source {
		t.Fatal("complete original rejected")
	}
	source.geometryRevision++
	if !f.snapshot(&b) || a.equal(&b) {
		t.Fatal("changed original retained")
	}
	group.Mesh.virtual.original = &Mesh{MeshId: source.MeshId}
	if f.snapshot(&b) {
		t.Fatal("stale original accepted")
	}
}

func TestStationaryShadowReject(t *testing.T) {
	for name, alter := range map[string]func(*shadowProofFixture, *DrawInstanceViewState){
		"stale buffer": func(f *shadowProofFixture, s *DrawInstanceViewState) {
			*(*byte)(unsafe.Add(s.rawData.byteMapping[0], 256)) = 1
		},
		"slot":            func(f *shadowProofFixture, s *DrawInstanceViewState) { s.instanceBuffer.size = 128 },
		"missing binding": func(f *shadowProofFixture, s *DrawInstanceViewState) { s.descriptorCache.Invalidate() },
		"changed globals": func(f *shadowProofFixture, s *DrawInstanceViewState) {
			f.u.buffers[0].Handle = unsafe.Pointer(new(int))
		},
		"changed activation": func(f *shadowProofFixture, s *DrawInstanceViewState) { f.active[0] = false },
		"unsupported shader": func(f *shadowProofFixture, s *DrawInstanceViewState) { f.mats[0].Shader.RenderId.stationary = 0 },
		"opaque shader": func(f *shadowProofFixture, s *DrawInstanceViewState) {
			f.mats[0].Shader.RenderId.stationaryShadow = false
		},
		"extra descriptor": func(f *shadowProofFixture, s *DrawInstanceViewState) {
			s.imageInfos = make([]gpu_types.DescriptorImageInfo, 1)
		},
		"indirect": func(f *shadowProofFixture, s *DrawInstanceViewState) { s.geometry.indirect = []geometryIndirect{{}} },
		"mesh": func(f *shadowProofFixture, s *DrawInstanceViewState) {
			f.draws[0].instanceGroups[0].Mesh.dynamic = true
		},
		"patch": func(f *shadowProofFixture, s *DrawInstanceViewState) { f.g.passes.shadowUpdate.w = 1 },
		"alias": func(f *shadowProofFixture, s *DrawInstanceViewState) {
			c := &f.u.points.cubes[1]
			c.depth.Memory = f.u.points.cubes[0].depth.Memory
			f.u.points.sampled[1] = c.depth
		},
		"shared framebuffer": func(f *shadowProofFixture, s *DrawInstanceViewState) {
			f.u.points.cubes[1].buffers[0] = f.u.points.cubes[0].buffers[2]
		},
		"missing descriptor": func(f *shadowProofFixture, s *DrawInstanceViewState) { f.u.points.sampled[0] = TextureId{} },
		"wrong cube":         func(f *shadowProofFixture, s *DrawInstanceViewState) { f.u.points.sampled[0] = f.u.points.sampled[1] },
		"invalid light":      func(f *shadowProofFixture, s *DrawInstanceViewState) { f.global.LightInfos[1].ShadowIndex = -1 },
		"overflow":           func(f *shadowProofFixture, s *DrawInstanceViewState) { f.u.points.plan.overflow = 1 },
		"missing frame":      func(f *shadowProofFixture, s *DrawInstanceViewState) { f.g.Painter.currentFrame = maxFramesInFlight },
	} {
		t.Run(name, func(t *testing.T) {
			f := newShadowProofFixture(t, 2)
			alter(f, f.draws[0].instanceGroups[0].viewStates[f.view.View])
			var s stationaryShadows
			if f.snapshot(&s) || s.equal(&s) {
				t.Fatal("unsupported shadow retained")
			}
		})
	}
}

func TestStationaryShadowSequence(t *testing.T) {
	f := newShadowProofFixture(t, 1)
	var s stationaryShadows
	if !f.face(&s, 0) || f.face(&s, 0) || f.face(&s, 1) {
		t.Fatal("duplicate face or recovery across rejection")
	}
	s = stationaryShadows{}
	if !f.face(&s, 0) || s.accepts(f.g, nil, f.view) {
		t.Fatal("partial cube")
	}
	s = stationaryShadows{}
	if !f.face(&s, 0) {
		t.Fatal("first face")
	}
	f.draws[0].instanceGroups[0].Mesh.topologyRevision++
	if f.face(&s, 1) {
		t.Fatal("changed caster between faces")
	}
	f = newShadowProofFixture(t, 0)
	if !f.snapshot(&s) {
		t.Fatal("no active shadow map")
	}
	var off stationaryShadows
	f.u.points = nil
	f.view.Options.pointShadows = false
	if !off.accepts(f.g, nil, f.view) || off.equal(&s) {
		t.Fatal("disabled point shadow state did not produce a distinct valid record")
	}
	s = stationaryShadows{}
	var d TextureId
	d.Image.Handle = unsafe.Pointer(new(int))
	if s.accepts(f.g, []TextureId{d}, f.view) {
		t.Fatal("directional cache is outside this proof")
	}
}

func TestStationaryShadowLimits(t *testing.T) {
	f := newShadowProofFixture(t, 1)
	var s stationaryShadows
	g := f.draws[0].instanceGroups[0]
	for len(f.draws[0].instanceGroups) < len(s.draws) {
		f.draws[0].instanceGroups = append(f.draws[0].instanceGroups, g)
	}
	if !f.snapshot(&s) || s.count != len(s.draws) {
		t.Fatal("exact group limit rejected")
	}
	f.draws[0].instanceGroups = append(f.draws[0].instanceGroups, g)
	if f.snapshot(&s) {
		t.Fatal("oversized caster stream")
	}
	f.draws[0].instanceGroups = f.draws[0].instanceGroups[:1]
	n := 1 + len(s.raw)/g.instanceSize
	st := g.viewStates[f.view.View]
	f.draws[0].instanceGroups[0].Instances = make([]DrawInstance, n)
	st.visibleCount, st.frameData.visibleCount = n, n
	st.frameData.raw = make([]byte, n*g.instanceSize)
	if f.snapshot(&s) {
		t.Fatal("oversized instance stream")
	}
}
