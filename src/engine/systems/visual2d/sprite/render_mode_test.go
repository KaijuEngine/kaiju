package sprite

import (
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/registry/shader_data_registry"
)

func TestRenderMode(t *testing.T) {
	const outline = shader_data_registry.ShaderDataStandardFlagOutline | 7<<shader_data_registry.ShaderDataStandardOutlineGroupShift
	sd := &shader_data_registry.ShaderDataUnlit{Flags: outline}
	for _, c := range []struct {
		mode     RenderMode
		material string
		flags    uint32
	}{
		{Opaque, assets.MaterialDefinitionUnlit, flagOpaque},
		{AlphaCutout, assets.MaterialDefinitionUnlit, flagCutout},
		{Transparent, assets.MaterialDefinitionUnlitTransparent, 0},
		{"", assets.MaterialDefinitionUnlitTransparent, 0},
	} {
		c.mode.Apply(sd)
		if c.mode != "" && (c.mode.materialForTint(true) != c.material || c.mode.materialForTint(false) != c.material) {
			t.Errorf("tint changed explicit mode %q", c.mode)
		}
		if c.mode.Material() != c.material || sd.Flags != outline|c.flags {
			t.Errorf("mode %q: material %s flags %x", c.mode, c.mode.Material(), sd.Flags)
		}
	}
	var legacy RenderMode
	if legacy.materialForTint(false) != assets.MaterialDefinitionUnlit || legacy.materialForTint(true) != assets.MaterialDefinitionUnlitTransparent {
		t.Error("legacy tint no longer selects blending")
	}
}
