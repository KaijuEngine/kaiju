package material_workspace

import (
	"encoding/json"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
)

func TestVirtualTextureReloadProtectsUnrelatedEdits(t *testing.T) {
	state, err := ms.FromPreset("pbr")
	if err != nil {
		t.Fatal(err)
	}
	snapshot := func(texture string, streaming bool) []byte {
		program := map[string]any{}
		slots := []string{texture}
		if streaming {
			slots = append(slots, "page table", "atlas")
			program["VirtualTextures"] = []string{"streaming"}
		}
		raw, err := json.Marshal(map[string]any{"Studio": state, "Textures": slots, "Program": program})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	original := snapshot("stone", false)
	enabled := snapshot("stone", true)
	if !sameStudioSource(original, enabled) || !sameStudioSource(enabled, original) {
		t.Fatal("derived sampler change blocked Studio save")
	}
	if sameStudioSource(original, snapshot("grass", true)) {
		t.Fatal("ignored an external asset change")
	}
	state.Doc.Name = "Other graph"
	if sameStudioSource(original, snapshot("stone", true)) {
		t.Fatal("ignored an external Studio edit")
	}
}
