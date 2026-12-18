package materialstudio

import (
	"os/exec"
	"testing"

	"kaijuengine.com/materials"
	"kaijuengine.com/rendering/materialbuild"
)

func TestSpriteCompanionSlot(t *testing.T) {
	state, err := FromPreset("sprite-mask")
	if err != nil {
		t.Fatal(err)
	}
	// A texture added before baseMap alphabetically should not take slot zero.
	Parameter(&state.Doc, "maskMap").ID = "alpha"
	for i, n := range state.Doc.Nodes {
		if n.Ref == "maskMap" {
			state.Doc.Nodes[i].Ref = "alpha"
		}
	}
	p, err := materials.Compile(state.Doc)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := p.RendererLayout()
	if err != nil || len(layout.Samplers) != 2 || layout.Samplers[0].Texture.Name != "baseMap" || layout.Samplers[1].Texture.Name != "alpha" {
		t.Fatal(layout, err)
	}
}

func TestSpritePresets(t *testing.T) {
	for _, preset := range spritePresets {
		t.Run(preset.ID, func(t *testing.T) {
			state, err := FromPreset(preset.ID)
			if err != nil {
				t.Fatal(err)
			}
			if err = validateResponses(state); err != nil {
				t.Fatal(err)
			}
			p, err := materials.Compile(state.Doc)
			if err != nil || !p.UsesSprite() {
				t.Fatal("sprite program", err)
			}
			layout, err := p.RendererLayout()
			if err != nil || len(layout.Samplers) == 0 || layout.Samplers[0].Texture.Name != "baseMap" {
				t.Fatal("bad source slot", layout, err)
			}
			if _, err := exec.LookPath("glslc"); err != nil {
				t.Skip("glslc unavailable")
			}
			asset, err := materialbuild.Build(t.Context(), state.Doc, materialbuild.Options{ID: preset.ID, IncludeDir: "../../editor_embedded_content/editor_content/renderer/src", Blend: state.Blend, Picking: true})
			if err != nil {
				t.Fatal(err)
			}
			if err = asset.ValidateProgram(); err != nil {
				t.Fatal(err)
			}
			if asset.RenderPass != "opaque.renderpass" || asset.ShaderPipeline != "sprite_ordered.shaderpipeline" || asset.Program.Picking == nil {
				t.Fatal("expected ordered color and picking")
			}
		})
	}
}
