// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"slices"
	"testing"
)

func TestShaderCacheReloadPreservesSurfaceGIReceiver(t *testing.T) {
	d := ShaderData{Name: "pbr", DrawInstanceData: "pbr"}
	if err := ReflectShader(&d, map[string][]byte{
		"Vertex": stockStage(t, "pbr.vert"), "Fragment": stockStage(t, "pbr.frag"),
	}); err != nil {
		t.Fatal(err)
	}
	full := d.Compile()
	if !full.surfaceGI || !full.surfaceGIVertex || full.uniformMaps {
		t.Fatal("expected the stock two-stage receiver")
	}
	for _, change := range []string{"Vertex", "Fragment", "uniformMaps"} {
		t.Run(change, func(t *testing.T) {
			other := d
			other.LayoutGroups = slices.Clone(d.LayoutGroups)
			if change == "uniformMaps" {
				other.uniformMaps = true
			} else {
				for i := range other.LayoutGroups {
					group := &other.LayoutGroups[i]
					if group.Type == change {
						group.Layouts = slices.DeleteFunc(slices.Clone(group.Layouts), func(l ShaderLayout) bool {
							return l.isSurfaceGI()
						})
					}
				}
			}
			edited := other.Compile()
			if err := edited.validateInterface(); err != nil {
				t.Fatal(err)
			}
			if !sameBufferRecords(full.DrawBuffers(), edited.DrawBuffers()) {
				t.Fatal("test changed instance-owned buffers")
			}
			check := func(old, next ShaderDataCompiled) {
				t.Helper()
				cache := NewShaderCache(nil, nil)
				live, _ := cache.Shader(old)
				next.Fragment = "rejected.spv"
				if cache.ValidateReload(next) == nil || cache.ReloadShaders(next) == nil {
					t.Fatal("accepted a receiver contract change")
				}
				if live.data.Fragment != old.Fragment || len(cache.reloads) != 0 {
					t.Fatal("failed reload changed the live or queued shader")
				}
				old.Fragment = "compatible.spv"
				if err := cache.ReloadShaders(old); err != nil || live.data.Fragment != old.Fragment {
					t.Fatalf("compatible reload failed: %v", err)
				}
			}
			check(full, edited)
			check(edited, full)
		})
	}
}
