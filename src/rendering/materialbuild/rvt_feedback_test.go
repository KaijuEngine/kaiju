package materialbuild

import (
	"os/exec"
	"testing"

	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// RVT-only receivers and receivers sharing the channel with streamed
// albedo both need a single writable buffer and a portable base variant.
func TestRVTFeedbackVariants(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	doc := testSurface()
	for _, p := range []materials.Parameter{
		{ID: "vt0Table", Type: materials.Texture2D, Asset: "table.png"},
		{ID: "vt1Atlas", Type: materials.Texture2D, Asset: "atlas.png"},
		{ID: "vtLookup", Type: materials.Sampler, Asset: "nearest"},
		{ID: "vtLinear", Type: materials.Sampler, Asset: "linear"},
	} {
		doc.Parameters = append(doc.Parameters, p)
		doc.Nodes = append(doc.Nodes, materials.Node{ID: p.ID, Op: "param", Ref: p.ID})
	}
	doc.Nodes = append(doc.Nodes,
		materials.Apply("point", "world_position"),
		materials.Apply("page", "rvt_sample", "vt0Table", "vtLookup", "vt1Atlas", "vtLinear", "point"),
		materials.Apply("surface", "rvt_attributes", "vt0Table", "vtLookup", "vt1Atlas", "vtLinear", "point"),
		materials.Apply("pageColor", "rgb", "page"),
		materials.Apply("wet", "z", "surface"))
	doc.Outputs["emission"], doc.Outputs["roughness"] = "pageColor", "wet"
	for _, stream := range []bool{false, true} {
		opt := Options{ID: "receiver", IncludeDir: renderer + "/src", PBR: true, Picking: true, CastShadows: true, Blend: "masked"}
		if stream {
			opt.VirtualTextures = map[string]materials.VirtualTexture{"square.png": {Width: 512, Height: 512, TextureID: 1}}
		}
		d, err := Build(t.Context(), doc, opt)
		if err != nil {
			t.Fatal(err)
		}
		if err := d.ValidateProgram(); err != nil {
			t.Fatal(err)
		}
		p := d.Program
		if p.VirtualFeedback == nil || (len(p.VirtualTextures) > 0) != stream {
			t.Fatal("wrong feedback variant or streaming bindings")
		}
		for _, mod := range []*rendering.MaterialModule{&p.Surface, p.VirtualFeedback, p.Shadow, p.Picking} {
			sd := mod.Shader.Compile()
			want := 0
			if mod == p.VirtualFeedback {
				want = 1
			}
			if got := sd.DescriptorCount(30, vc.DescriptorTypeStorageBuffer); got != want {
				t.Fatalf("binding 30 count %d, want %d", got, want)
			}
		}
		verifyModule(t, *p.VirtualFeedback, d.RenderPass, d.ShaderPipeline)
	}
}
