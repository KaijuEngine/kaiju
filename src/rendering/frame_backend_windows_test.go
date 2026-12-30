//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/internal/d3d12"
)

func TestDirectSelectionRequiresWorldResolve(t *testing.T) {
	// The basic material packs color between the model and flags. Even
	// without a sky or editor ID pass, selected instances need compositing.
	shader := &Shader{data: ShaderDataCompiled{
		InstanceLayout: stockInstanceLayout("basic"),
		LayoutGroups: []ShaderLayoutGroup{{Type: "Vertex", Layouts: []ShaderLayout{
			{Location: 13, Name: "flags", Type: "uint", Source: "in"},
		}}},
	}}
	view := newRenderViewFrame(newRenderView(RenderViewOptions{LayerMask: RenderLayerWorld}, 0))
	stride := int(shader.data.InstanceLayout.Stride)
	state := &DrawInstanceViewState{}
	frame := &state.frameData
	frame.raw, frame.visibleCount = make([]byte, 2*stride), 2
	group := DrawInstanceGroup{instanceSize: stride, Layer: RenderLayerWorld,
		viewStates: map[*RenderView]*DrawInstanceViewState{view.Key(): state}}
	pass := RenderPassGroup{draws: []ShaderDraw{{
		material: &Material{Shader: shader}, instanceGroups: []DrawInstanceGroup{group},
	}}}
	frame.raw[stride-4] = 2
	frame.raw[2*stride-1] = 0x40
	if pass.hasSelectionOutline(view) {
		t.Fatal("unselected material forced an extra resolve")
	}
	frame.raw[2*stride-4] = 1
	if !pass.hasSelectionOutline(view) {
		t.Fatal("missed second selected instance")
	}
	frame.visibleCount = 1
	if pass.hasSelectionOutline(view) {
		t.Fatal("stale instance forced a resolve")
	}
	frame.visibleCount = 2
	pass.draws[0].instanceGroups[0].Layer = RenderLayerUI
	if pass.hasSelectionOutline(view) {
		t.Fatal("selection leaked across view layers")
	}
}

func TestDirectProgramKeepsOptimizedInstanceOffsets(t *testing.T) {
	// A removed model and color must not shift the remaining attribute.
	shader := Shader{data: ShaderDataCompiled{
		Vertex: "test.vert.spv", Fragment: "test.frag.spv",
		InstanceLayout: modelRecord("vec4", "float"),
		LayoutGroups: []ShaderLayoutGroup{{Type: "Vertex", Layouts: []ShaderLayout{
			{Location: 5, Type: "ivec4", Source: "in", Count: 1},
			{Location: 13, Type: "float", Source: "in", Count: 1},
		}}},
	}}
	if err := shader.setFrameProgram([]byte{1}, []byte{2}); err != nil {
		t.Fatal(err)
	}
	want := []d3d12.Input{
		{Location: 5, Format: 4, Offset: uint32(unsafe.Offsetof(d3d12.Vertex{}.JointIds))},
		{Location: 13, Format: 41, Offset: 80, Slot: 1},
	}
	if got := shader.frameProgram.inputs; !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	old := shader.frameProgram
	shader.data.LayoutGroups = nil
	if err := shader.setFrameProgram([]byte{3}, []byte{4}); err == nil || old != shader.frameProgram {
		t.Fatal("invalid layout replaced the last working shader")
	}
}

func TestDirectPlacementsPreservePrototype(t *testing.T) {
	models := []matrix.Mat4{matrix.Mat4Identity(), matrix.Mat4Identity()}
	models[1][12] = 7
	prototype := bytes.Repeat([]byte{0x5a}, mat4Size+vec4Size)
	cache := directStatic{field: &StaticInstances{models: models}, stride: len(prototype)}
	got := cache.placements(directVisibilityKey{}, prototype)
	if len(got) != 2*len(prototype) {
		t.Fatalf("placement bytes %d", len(got))
	}
	for i, want := range models {
		record := got[i*len(prototype) : (i+1)*len(prototype)]
		if readMat4(record) != want || !bytes.Equal(record[mat4Size:], prototype[mat4Size:]) {
			t.Fatalf("incorrect instance %d", i)
		}
	}
	if prototype[0] != 0x5a {
		t.Fatal("modified shared instance template")
	}
}

func TestDirectTextureWritesOwnPatchesUntilSubmission(t *testing.T) {
	b := new(direct3D)
	tex := &Texture{TextureId: TextureId{native: new(d3d12.Texture)}}
	pixels := []byte{1, 2, 3, 4}
	req := GPUImageWriteRequest{Region: matrix.Vec4i{0, 0, 1, 1}, Pixels: pixels}
	if err := b.writeTexture(tex, []GPUImageWriteRequest{req}); err != nil {
		t.Fatal(err)
	}
	pixels[0] = 77
	if got := b.writes.queued[0].patches[0].Pixels[0]; got != 1 {
		t.Fatalf("queued patch borrowed caller memory: %d", got)
	}
	// Replacing the resource cancels the pending write. This must never
	// submit the stale patch to the old or the replacement device image.
	tex.native = new(d3d12.Texture)
	if err := b.flushWrites(); err != nil {
		t.Fatal(err)
	}
	if tex.contentRevision != 0 || len(b.writes.queued) != 0 || len(b.writes.batch) != 0 {
		t.Fatal("stale texture edit survived replacement")
	}
}

func TestDirectOpaqueDepthInput(t *testing.T) {
	mat := &Material{renderPass: &RenderPass{}}
	p := &mat.renderPass.construction
	p.AttachmentDescriptions = make([]RenderPassAttachmentDescriptionCompiled, 2)
	p.AttachmentDescriptions[0].Image.ExistingImage = "opaque.color"
	p.AttachmentDescriptions[1].Image.ExistingImage = "opaque.depth"
	p.SubpassDescriptions = []RenderPassSubpassDescriptionCompiled{
		{InputAttachmentReferences: []RenderPassAttachmentReferenceCompiled{{Attachment: 0}}},
		{InputAttachmentReferences: []RenderPassAttachmentReferenceCompiled{{Attachment: 1}, {Attachment: 2}}},
	}
	if directOpaqueDepthInput(mat, 0) {
		t.Fatal("color input treated as opaque depth")
	}
	mat.pipelineInfo.GraphicsPipeline.Subpass = 1
	if !directOpaqueDepthInput(mat, 0) {
		t.Fatal("failed to resolve opaque depth in the selected subpass")
	}
	for _, index := range []int{-1, 1, 2} {
		if directOpaqueDepthInput(mat, index) {
			t.Errorf("accepted invalid input %d", index)
		}
	}
	mat.pipelineInfo.GraphicsPipeline.Subpass = 2
	if directOpaqueDepthInput(mat, 0) {
		t.Fatal("accepted missing subpass")
	}
}

func TestDirectProgramTranslucentVariants(t *testing.T) {
	mat := &Material{Shader: &Shader{frameProgram: &frameProgram{}}, renderPass: &RenderPass{}}
	for _, tc := range []struct {
		pass                 string
		oit, additive, blend bool
	}{
		{"transparent", true, false, false},
		{"vfx_additive", false, true, true},
		{"gizmo_overlay", false, false, true},
		{"opaque", false, false, false},
	} {
		mat.renderPass.construction.Name = tc.pass
		p := directProgram(mat, false, -1)
		if p.OIT != tc.oit || p.Additive != tc.additive || p.Blend != tc.blend || p.DepthOnly {
			t.Errorf("%s produced unexpected world program %+v", tc.pass, p)
		}
	}
}
