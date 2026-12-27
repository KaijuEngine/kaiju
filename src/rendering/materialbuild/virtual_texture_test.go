package materialbuild

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
)

func TestStudioStreamingTextureBuild(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	doc := testSurface()
	doc.Parameters = append(doc.Parameters, materials.Parameter{ID: "height", Type: materials.Texture2D, Asset: "elevation.png"})
	doc.Nodes = append(doc.Nodes,
		materials.Node{ID: "height", Op: "param", Ref: "height"},
		materials.Apply("pos", "position"), materials.Constant("lod", materials.Float, 1),
		materials.Apply("elevation", "sample_level", "height", "filter", "uv", "lod"),
		materials.Apply("offset", "xyz", "elevation"), materials.Apply("moved", "add", "pos", "offset"))
	doc.Outputs["position"] = "moved"
	opt := Options{ID: "test-stream", IncludeDir: renderer + "/src", CastShadows: true, PBR: true, Picking: true, Blend: "masked",
		VirtualTextures: map[string]materials.VirtualTexture{"square.png": {Width: 1042, Height: 747, TextureID: 6, UDIMCols: 2, UDIMRows: 3}, "elevation.png": {Width: 512, Height: 512, TextureID: 7}}}
	d, err := Build(t.Context(), doc, opt)
	if err != nil {
		t.Fatal(err)
	}
	expected := []rendering.VirtualTextureBinding{{Slot: 0, Table: 2, Atlas: 3, Width: 1042, Height: 747, TextureID: 6, UDIMCols: 2, UDIMRows: 3}}
	if !slices.Equal(d.Program.VirtualTextures, expected) || len(d.Textures) != 4 || d.Textures[2].Filter != "Nearest" || d.Textures[3].Filter != "Linear" {
		t.Fatalf("incorrect binding layout %v: %v", d.Program.VirtualTextures, d.Textures)
	}
	for _, mod := range []*rendering.MaterialModule{&d.Program.Surface, d.Program.VirtualFeedback, d.Program.Shadow, d.Program.Motion, d.Program.Picking} {
		if mod == nil || !slices.Equal(mod.Shader.SamplerLabels, []string{"albedo", "height", "albedo:vtTable", "albedo:vtAtlas"}) {
			t.Fatal("variant lost streaming layout")
		}
	}
	verifyModule(t, d.Program.Surface, d.RenderPass, d.ShaderPipeline)
	verifyModule(t, *d.Program.VirtualFeedback, d.RenderPass, d.ShaderPipeline)
	opt.Textures = map[string]string{"albedo": "regular.png"}
	regular, err := Build(t.Context(), doc, opt)
	if err != nil {
		t.Fatal(err)
	}
	if len(regular.Textures) != 2 || regular.Program.VirtualFeedback != nil || len(regular.Program.VirtualTextures) > 0 {
		t.Fatal("ordinary override retained private bindings")
	}
	// Sampling a slot from both stages must not displace geometry as fragment
	// pages arrive. Keep this pair fully resident, including in shadow passes.
	opt.Textures = nil
	for i := range doc.Nodes {
		if doc.Nodes[i].ID == "elevation" {
			doc.Nodes[i] = materials.Apply("elevation", "sample_level", "albedo", "filter", "uv", "lod")
		}
	}
	merged, err := Build(t.Context(), doc, opt)
	if err != nil {
		t.Fatal(err)
	}
	if merged.Program.VirtualFeedback != nil || len(merged.Program.VirtualTextures) != 1 || !merged.Program.VirtualTextures[0].Resident {
		t.Fatal("UDIM vertex displacement needs the complete merged grid with no page feedback")
	}
	graph, err := materials.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err = rendering.CookWebMaterial(merged.Program, graph, materials.MeshWGSL{PBR: true, Blend: "masked"}); err != nil {
		t.Fatal(err)
	}
	for _, shader := range []rendering.ShaderData{merged.Program.Surface.Shader, merged.Program.Shadow.Shader} {
		if strings.Count(shader.WGSL, "textureDimensions(tex1, 0).x > 1u") < 2 || !strings.Contains(shader.WGSL, "vec2f(2.0, 3.0)") {
			t.Fatal("WebGPU vertex or fragment read lost the UDIM grid or the ordinary override path")
		}
	}
	opt.VirtualTextures["square.png"] = materials.VirtualTexture{Width: 512, Height: 512, TextureID: 6}
	mixed, err := Build(t.Context(), doc, opt)
	if err != nil {
		t.Fatal(err)
	}
	if mixed.Program.VirtualFeedback != nil || len(mixed.Program.VirtualTextures) > 0 {
		t.Fatal("shared vertex/fragment slot must remain fully resident")
	}
}
