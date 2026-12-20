package rendering

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func TestOptimizedSkinnedInstanceRecord(t *testing.T) {
	data, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/shaders/pbr_skinned.shader")
	if err != nil {
		t.Fatal(err)
	}
	var s ShaderData
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	sd := s.Compile()
	if err := sd.ValidateInstanceLayout(); err != nil {
		t.Fatal(err)
	}
	attrs := sd.ToAttributeDescription(baseVertexAttributeCount)
	// -O removed the input matrix, but the host still uploads it.
	want := [...]uint32{64, 80, 96, 100, 104, 108, 112}
	if sd.Stride() != 116 || len(attrs) != len(want) {
		t.Fatalf("stride %d, attributes %+v", sd.Stride(), attrs)
	}
	for i, a := range attrs {
		if a.Offset != want[i] || a.Location != uint32(12+i) || a.Binding != 1 {
			t.Fatalf("attribute %d: %+v", i, a)
		}
	}
	sd.InstanceLayout.Attributes[4].Offset = 0
	if sd.ValidateInstanceLayout() == nil {
		t.Fatal("accepted corrupt stock offset")
	}
}

func TestDrawResourcesUseOnlyDeclaredShadowSlots(t *testing.T) {
	var shadows drawShadowBindings
	shadows.fallback[1].Sampler = vk.Sampler(unsafe.Pointer(new(int)))
	shadows.images[1][0].Sampler = vk.Sampler(unsafe.Pointer(new(int)))
	for _, receive := range []bool{true, false} {
		var batch descriptorBatch
		batch.addDrawResources(nil, &DrawInstanceViewState{}, 0, &shadows, [2]int{0, 2}, receive)
		want := shadows.fallback[1]
		if receive {
			want = shadows.images[1][0]
		}
		if len(batch.writes) != 1 || batch.writes[0].DstBinding != 3 || len(batch.images) != 2 || batch.images[0] != want {
			t.Fatalf("unexpected descriptors for receive=%v: %+v", receive, batch)
		}
	}
}

func TestCustomInstanceLayoutPreservesGaps(t *testing.T) {
	shader := ShaderData{Name: "custom", LayoutGroups: []ShaderLayoutGroup{{Type: "Vertex", Layouts: []ShaderLayout{
		{Source: "in", Location: 8, Type: "mat4", Count: 2},
		{Source: "in", Location: 16, Type: "vec3"},
		{Source: "in", Location: 17, Type: "float"},
	}}}}
	if err := shader.ResolveInstanceLayout(); err != nil {
		t.Fatal(err)
	}
	sd := shader.Compile()
	attrs := sd.ToAttributeDescription(8)
	if sd.Stride() != 144 || len(attrs) != 10 || attrs[8].Offset != 128 || attrs[9].Offset != 140 {
		t.Fatalf("incorrect array or vec3 packing: %d, %+v", sd.Stride(), attrs)
	}
	shader.LayoutGroups[0].Layouts = shader.LayoutGroups[0].Layouts[2:]
	if err := shader.ResolveInstanceLayout(); err != nil {
		t.Fatal(err)
	}
	sd = shader.Compile()
	attrs = sd.ToAttributeDescription(8)
	if sd.Stride() != 144 || len(attrs) != 1 || attrs[0].Offset != 140 {
		t.Fatalf("repacked optimized attributes: %+v", attrs)
	}
	shader.LayoutGroups[0].Layouts[0].Type = "uint"
	if shader.ResolveInstanceLayout() == nil {
		t.Fatal("accepted change from float to uint")
	}
	shader.InstanceLayout = nil
	if shader.ResolveInstanceLayout() == nil {
		t.Fatal("guessed an unknown offset")
	}
	for _, bad := range []ShaderLayout{
		{Source: "in", Location: 12, Type: "mat4", Count: 1 << 30},
		{Source: "in", Location: 12, Type: "dvec3"},
		{Source: "in", Location: 5, Type: "vec4"},
		{Source: "in", Location: 8, Type: "uint"},
	} {
		shader.LayoutGroups[0].Layouts[0] = bad
		if shader.ResolveInstanceLayout() == nil {
			t.Fatalf("accepted invalid input %+v", bad)
		}
	}
}

type jointTestInstance struct {
	ShaderDataBase
	SkinnedShaderDataHeader
	updates int
}

func (i *jointTestInstance) Size() int { return int(ShaderBaseDataSize) }
func (i *jointTestInstance) SkinningHeader() *SkinnedShaderDataHeader {
	return &i.SkinnedShaderDataHeader
}
func (i *jointTestInstance) InstanceBoundDataSize() int       { return i.SkinNamedDataInstanceSize() }
func (i *jointTestInstance) BoundDataPointer() unsafe.Pointer { return i.SkinNamedDataPointer() }
func (i *jointTestInstance) UpdateBoundData() bool            { i.updates++; return true }

func TestSkinnedStorageUpload(t *testing.T) {
	data, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/shaders/basic_skinned.shader")
	if err != nil {
		t.Fatal(err)
	}
	var shader ShaderData
	if err = json.Unmarshal(data, &shader); err != nil {
		t.Fatal(err)
	}
	sd := shader.Compile()
	buf := sd.DrawBuffers()
	if len(buf) != 1 || buf[0].Binding != 4 || buf[0].Stride() != jointHeaderSize || buf[0].Capacity() != 0 {
		t.Fatalf("bad joint buffer metadata: %+v", buf)
	}
	member := &buf[0].Block.Type.Members[0]
	member.Type.Element.Element.Width = 16
	if err := validateDrawBinding("Vertex", sd.DrawInstanceDataName(), buf[0]); err == nil {
		t.Fatal("accepted wrong scalar width with the same record size")
	}
	member.Type.Element.Element.Width = 32
	group := NewDrawInstanceGroup(NewMesh("skin", testVerts(), []uint32{0, 1}), int(ShaderBaseDataSize), nil)
	group.MaterialInstance = &Material{Shader: NewShader(sd)}
	var instances [2]jointTestInstance
	for i := range instances {
		inst := &instances[i]
		inst.ShaderDataBase = NewShaderDataBase()
		inst.jointTransforms = make([]matrix.Mat4, 1+i*255)
		inst.jointTransforms[0][0] = matrix.Float(i + 1)
		inst.jointTransforms[len(inst.jointTransforms)-1][15] = matrix.Float(10 + i)
		group.AddInstance(inst)
	}
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
	state := group.viewStateForView(view.Key())
	var models [2]matrix.Mat4
	joints := make([]byte, 2*jointHeaderSize+257*mat4Size)
	state.generatedSets = true
	state.instanceCapacity.Commit(2)
	state.instanceBuffer.size = ShaderBaseDataSize
	state.rawData.byteMapping[0] = unsafe.Pointer(&models[0])
	state.boundBuffers = make([]ShaderBuffer, 5)
	state.boundBuffers[4] = ShaderBuffer{bindingId: 4, stride: jointHeaderSize, capacity: 2, size: uintptr(len(joints))}
	state.boundInstanceData[4].byteMapping[0] = unsafe.Pointer(&joints[0])
	for step := 1; step <= 2; step++ {
		clear(joints[:])
		if step == 2 {
			group.CaptureDataForView(LightsForRender{}, view)
		}
		group.UpdateDataForView(nil, 0, LightsForRender{}, view.Key())
		offset := 2 * jointHeaderSize
		for i := range instances {
			header := joints[i*jointHeaderSize:]
			want := instances[i].jointTransforms
			if int(binary.NativeEndian.Uint32(header))*16 != offset || int(binary.NativeEndian.Uint32(header[4:])) != len(want) {
				t.Fatalf("instance %d header %v", i, header[:jointHeaderSize])
			}
			got := appendMatrices(nil, unsafe.Slice((*gpuMat4)(unsafe.Pointer(&joints[offset])), len(want)))
			if instances[i].updates != step || !slices.Equal(got, want) {
				t.Fatalf("upload step %d instance %d, update count %d", step, i, instances[i].updates)
			}
			offset += len(want) * mat4Size
		}
	}
	var batch descriptorBatch
	batch.addDrawResources(nil, state, 0, nil, [2]int{}, false)
	if len(batch.writes) != 1 || batch.writes[0].DstBinding != 4 ||
		batch.writes[0].DescriptorType != vulkan_const.DescriptorTypeStorageBuffer || int(batch.buffers[0].Range) != len(joints) {
		t.Fatal("storage descriptor missing without a texture")
	}
	// Compact the first draw out. Capture owns the palette even when the
	// live instance switches rigs before its render-thread upload.
	instances[0].Deactivate()
	group.CaptureDataForView(LightsForRender{}, view)
	instances[1].SetSkinPalette(nil)
	group.UpdateDataForView(nil, 0, LightsForRender{}, view.Key())
	if state.visibleCount != 1 || binary.NativeEndian.Uint32(joints) != 1 || binary.NativeEndian.Uint32(joints[4:]) != 256 {
		t.Fatalf("compacted capture header = %v", joints[:16])
	}
	group.CaptureDataForView(LightsForRender{}, view)
	group.UpdateDataForView(nil, 0, LightsForRender{}, view.Key())
	if len(state.frameData.bound[jointBinding]) != jointHeaderSize || binary.NativeEndian.Uint32(joints[4:]) != 0 {
		t.Fatal("smaller rig retained access to previous joints")
	}
}

func TestJointBufferGrowthTracksPaletteBytes(t *testing.T) {
	inst := &jointTestInstance{}
	instances := []DrawInstance{inst}
	state := DrawInstanceViewState{boundInstanceData: make([]InstanceCopyData, jointBinding+1)}
	state.boundInstanceData[jointBinding].length = jointHeaderSize
	state.boundBuffers = make([]ShaderBuffer, jointBinding+1)
	buf := &state.boundBuffers[jointBinding]
	buf.size = uintptr(jointHeaderSize + 128*mat4Size)
	inst.SetSkinPalette(make([]matrix.Mat4, 129))
	const size = uint32(jointHeaderSize + 129*mat4Size)
	if _, _, err := state.jointAllocation(instances, size-1); err == nil {
		t.Fatal("accepted palette exceeding device range")
	}
	n, grow, err := state.jointAllocation(instances, size)
	if err != nil || !grow || n != uintptr(size) {
		t.Fatalf("growth at constant draw count = (%d, %t, %v)", n, grow, err)
	}
	buf.size = n
	if _, grow, err := state.jointAllocation(instances, size); err != nil || grow {
		t.Fatal("unnecessary reallocation for unchanged pose length")
	}
	if packJointBuffer(make([]byte, size-1), instances) {
		t.Fatal("accepted undersized destination")
	}
	state.frameData.ready = true
	state.frameData.bound = make([][]byte, jointBinding+1)
	state.frameData.bound[jointBinding] = make([]byte, size)
	inst.SetSkinPalette(make([]matrix.Mat4, 512))
	if _, grow, err := state.jointAllocation(instances, size); err != nil || grow {
		t.Fatal("captured allocation read the live rig")
	}
}
