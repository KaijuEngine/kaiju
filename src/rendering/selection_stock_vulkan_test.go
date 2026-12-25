// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"testing"
	"unsafe"

	vc "kaijuengine.com/rendering/vulkan_const"
)

func stockSelectionFixture(t *testing.T) (*Shader, []byte, []byte, stockSelectionProof) {
	t.Helper()
	read := func(path string) []byte {
		b, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/" + path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var modules ShaderData
	var pipeline ShaderPipelineData
	if err := json.Unmarshal(read("shaders/pbr_opaque.shader"), &modules); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(read("pipelines/pbr_opaque.shaderpipeline"), &pipeline); err != nil {
		t.Fatal(err)
	}
	var device GPUPhysicalDevice
	device.Properties.Limits.MinUniformBufferOffsetAlignment = 256
	p := pipeline.Compile(&device)
	s := NewShader(modules.Compile())
	s.pipelineInfo = &p
	s.DriverData.setup(&s.data)
	s.RenderId.graphicsPipeline.Handle = unsafe.Pointer(new(int))
	s.RenderId.descriptorSetLayout.Handle = unsafe.Pointer(new(int))
	v, f := read("spv/"+s.data.Vertex), read("spv/"+s.data.Fragment)
	proof := proveStockSelection(s, v, f, device.instanceVertexStride(s))
	if proof.pipeline != s.RenderId.graphicsPipeline || proof.stride != 256 {
		t.Fatal("review the installed rigid opaque PBR modules, reflected digests and instance layout")
	}
	return s, v, f, proof
}

func TestStockSelectionModules(t *testing.T) {
	for name, alter := range map[string]func(*Shader, []byte, []byte){
		"vertex replacement":   func(_ *Shader, v, _ []byte) { v[len(v)-1] ^= 1 },
		"fragment replacement": func(_ *Shader, _, f []byte) { f[len(f)-1] ^= 1 },
		"reflected digest":     func(s *Shader, _, _ []byte) { s.data.SelectLayout("Vertex").SHA256 = "" },
		"skin":                 func(s *Shader, _, _ []byte) { s.data.DrawInstanceData = "pbr_skinned" },
		"additional stage":     func(s *Shader, _, _ []byte) { s.data.Geometry = "custom" },
		"blend":                func(s *Shader, _, _ []byte) { s.pipelineInfo.ColorBlendAttachments[1].BlendEnable = true },
		"mask":                 func(s *Shader, _, _ []byte) { s.pipelineInfo.ColorBlendAttachments[1].ColorWriteMask = 0 },
		"alpha":                func(s *Shader, _, _ []byte) { s.pipelineInfo.Multisample.AlphaToOneEnable = true },
		"logic":                func(s *Shader, _, _ []byte) { s.pipelineInfo.ColorBlend.LogicOpEnable = true },
		"stride":               func(s *Shader, _, _ []byte) { s.DriverData.Stride++ },
		"flag location":        func(s *Shader, _, _ []byte) { s.DriverData.AttributeDescriptions[6].Location++ },
		"flag offset":          func(s *Shader, _, _ []byte) { s.DriverData.AttributeDescriptions[6].Offset++ },
		"flag binding":         func(s *Shader, _, _ []byte) { s.DriverData.AttributeDescriptions[6].Binding = 0 },
		"flag type":            func(s *Shader, _, _ []byte) { s.DriverData.AttributeDescriptions[6].Format = vc.FormatR32Sint },
	} {
		t.Run(name, func(t *testing.T) {
			s, v, f, _ := stockSelectionFixture(t)
			alter(s, v, f)
			if proof := proveStockSelection(s, v, f, 256); proof.pipeline.IsValid() {
				t.Fatal("changed pipeline retained the proof")
			}
		})
	}
}

func stockSelectionGroup(t *testing.T, s *Shader, view *RenderView, frame int) DrawInstanceGroup {
	t.Helper()
	mesh := &Mesh{}
	mesh.MeshId.vertexBuffer.Handle = unsafe.Pointer(new(int))
	mesh.MeshId.indexBuffer.Handle = unsafe.Pointer(new(int))
	g := NewDrawInstanceGroup(mesh, stockInstanceBytes, nil)
	g.Instances = make([]DrawInstance, 2)
	st := g.viewStateForView(view)
	st.generatedSets = true
	st.descriptorLayout = s.RenderId.descriptorSetLayout
	st.descriptorSets[frame].Handle = unsafe.Pointer(new(int))
	st.instanceCapacity.Commit(4)
	st.instanceBuffer.size, st.instanceBuffer.bindingId = 256, 1
	st.instanceBuffer.buffers[frame].Handle = unsafe.Pointer(new(int))
	st.instanceBuffer.memories[frame].Handle = unsafe.Pointer(new(int))
	st.rawData.byteMapping[frame] = unsafe.Pointer(&make([]byte, 4*256)[0])
	st.visibleCount = 2
	st.frameData = DrawInstanceFrameData{raw: make([]byte, 2*stockInstanceBytes), ready: true, visibleCount: 2}
	if !g.uploadCapturedInstances(frame, st) {
		t.Fatal("failed to upload")
	}
	return g
}

func TestStockSelectionFlags(t *testing.T) {
	s, _, _, proof := stockSelectionFixture(t)
	view := &RenderView{}
	const frame = 1
	groups := []DrawInstanceGroup{stockSelectionGroup(t, s, view, frame), stockSelectionGroup(t, s, view, frame)}
	ok := func() bool { return proof.permits(s, groups, view, RenderLayerWorld, frame) }
	if !ok() || proof.permits(s, groups, &RenderView{}, RenderLayerWorld, frame) ||
		proof.permits(s, groups, view, RenderLayerWorld, 0) {
		t.Fatal("proof must be specific to the view and frame slot")
	}
	g := &groups[1]
	st := g.viewStates[view]
	data := unsafe.Slice((*byte)(st.rawData.byteMapping[frame]), 4*256)
	for _, flags := range []uint32{1, 1 << 8, 1 << 22, 2, 1<<8 | 1, 1 << 31} {
		raw := st.frameData.raw[stockInstanceBytes+stockFlagsOffset:]
		binary.LittleEndian.PutUint32(raw, flags)
		st.upload.add(1, 2)
		if ok() || !g.uploadCapturedInstances(frame, st) || ok() {
			t.Fatalf("accepted selected, grouped, transmitted or unknown flags %x", flags)
		}
		binary.LittleEndian.PutUint32(raw, 0)
		if ok() {
			t.Fatal("CPU edit hid the flags still in the submitted record")
		}
		st.upload.add(1, 2)
		if !g.uploadCapturedInstances(frame, st) || !ok() {
			t.Fatal("restoring the uploaded flags did not restore eligibility")
		}
	}
	data[stockFlagsOffset] = 1
	if ok() {
		t.Fatal("first record selected in a mixed draw")
	}
	st.geometry.culled = true
	if !ok() {
		t.Fatal("culled record should not contribute")
	}
	st.geometry.culled = false
	data[stockFlagsOffset] = 0
	data[2*256+stockFlagsOffset] = 1 // unused capacity
	if !ok() || testing.AllocsPerRun(50, func() { _ = ok() }) != 0 {
		t.Fatal("visible flag scan read unused capacity or allocated")
	}
	s.RenderId.graphicsPipeline.Handle = unsafe.Pointer(new(int))
	if ok() {
		t.Fatal("shader replacement retained proof")
	}
}

func TestStockSelectionMixedScene(t *testing.T) {
	s, _, _, proof := stockSelectionFixture(t)
	s.RenderId.stockSelection = proof
	view := &RenderView{}
	studio := &Shader{RenderId: ShaderId{selectionFree: true}}
	active := []bool{true, true}
	materials := []*Material{{Shader: studio}, {Shader: s}}
	draws := []ShaderDraw{{}, {instanceGroups: []DrawInstanceGroup{stockSelectionGroup(t, s, view, 0)}}}
	check := func() bool { return selectionFreeDraws(active, materials, draws, view, RenderLayerWorld, 0) }
	if !check() {
		t.Fatal("mixed unselected stock and Studio scene rejected")
	}
	st := draws[1].instanceGroups[0].viewStates[view]
	*(*byte)(unsafe.Add(st.rawData.byteMapping[0], stockFlagsOffset)) = 1
	if check() {
		t.Fatal("mixed draw hid the selected instance")
	}
	active[1] = false
	if !check() {
		t.Fatal("inactive draws changed the combine")
	}
	active[1] = true
	*(*byte)(unsafe.Add(st.rawData.byteMapping[0], stockFlagsOffset)) = 0
	studio.RenderId.selectionFree = false
	if check() {
		t.Fatal("unknown writer accepted")
	}
	studio.RenderId.selectionFree = true
	s.RenderId.stockSelection = stockSelectionProof{}
	if check() || selectionFreeDraws(active, materials, draws[:1], view, RenderLayerWorld, 0) {
		t.Fatal("replacement or incomplete draw stream inherited eligibility")
	}
}

func TestStockSelectionStreams(t *testing.T) {
	s, _, _, proof := stockSelectionFixture(t)
	view := &RenderView{}
	const frame = 2
	groups := []DrawInstanceGroup{stockSelectionGroup(t, s, view, frame)}
	g := &groups[0]
	st := g.viewStates[view]
	ok := func() bool { return proof.permits(s, groups, view, RenderLayerWorld, frame) }
	span := &st.instanceStream
	span.offset = 64
	span.size = maxFramesInFlight * 4 * 256
	span.block = &geometryBlock{buffer: st.instanceBuffer.buffers[frame], mapped: make([]byte, span.size+64)}
	if ok() {
		t.Fatal("accepted a mapping for a replaced buffer")
	}
	st.rawData.byteMapping[frame] = unsafe.Pointer(&span.block.mapped[st.instanceOffset(frame)])
	if !ok() {
		t.Fatal("valid shared instance slab rejected")
	}
	span.size--
	if ok() {
		t.Fatal("truncated slab")
	}
	span.size++
	for _, change := range []func(){
		func() { st.instanceBuffer.size-- }, func() { st.instanceBuffer.bindingId++ },
		func() { st.geometry.debug = true }, func() { st.geometry.indirect = []geometryIndirect{{}} },
		func() { st.static = &staticInstanceView{} }, func() { st.visibleCount++ },
		func() { st.generatedSets = false }, func() { st.boundBuffers = []ShaderBuffer{{}} },
	} {
		before := *st
		change()
		if ok() {
			t.Fatal("accepted unknown instance source")
		}
		*st = before
	}
}
