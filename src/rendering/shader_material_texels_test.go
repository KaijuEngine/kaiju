// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"slices"
	"testing"

	"kaijuengine.com/rendering/spirv"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func materialTexelsShader(t *testing.T, optimization string) ShaderData {
	t.Helper()
	compiler, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("requires glslc")
	}
	cmd := exec.Command(compiler, optimization, "-DKAIJU_OPAQUE", "pbr.frag", "-o", "-")
	cmd.Dir = "../editor/editor_embedded_content/editor_content/renderer/src"
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	fragment, err := cmd.Output()
	if err != nil {
		t.Fatalf("glslc: %v: %s", err, stderr.String())
	}
	d := ShaderData{Name: "pbr_opaque", DrawInstanceData: "pbr"}
	if err := ReflectShader(&d, map[string][]byte{
		"Vertex": stockStage(t, "pbr.vert"), "Fragment": fragment,
	}); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestMaterialTexelsLayout(t *testing.T) {
	for _, opt := range []string{"-O0", "-O"} {
		t.Run(opt, func(t *testing.T) {
			d := materialTexelsShader(t, opt)
			saved, err := json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			var reloaded ShaderData
			if err := json.Unmarshal(saved, &reloaded); err != nil {
				t.Fatal(err)
			}
			active := reloaded.Compile()
			if err := active.validateInterface(); err != nil {
				t.Fatal(err)
			}
			if !active.materialTexels || !active.surfaceGIAtlas ||
				active.DescriptorCount(14, vc.DescriptorTypeStorageBuffer) != 1 ||
				active.DescriptorCount(1, vc.DescriptorTypeCombinedImageSampler) != 4 ||
				len(active.DrawBuffers()) != 0 {
				t.Fatal("missing material storage or changed ordinary draw resources")
			}
			for _, b := range active.ToDescriptorSetLayoutStructure().Types {
				if b.Binding == 14 && (b.Set != 0 || b.Flags != vc.ShaderStageFragmentBit) {
					t.Fatal("wrong material storage visibility")
				}
			}
			frag := &d.LayoutGroups[1]
			frag.Layouts = slices.DeleteFunc(frag.Layouts, func(l ShaderLayout) bool { return l.Binding == 14 })
			old := d.Compile()
			if err := old.validateInterface(); err != nil {
				t.Fatal(err)
			}
			if old.materialTexels || old.compatibleDrawRecord(&active) || active.compatibleDrawRecord(&old) {
				t.Fatal("hot reload allowed stale material storage ownership")
			}
		})
	}
}

func TestMaterialTexelsInvalidLayout(t *testing.T) {
	d := materialTexelsShader(t, "-O")
	ls := d.LayoutGroups[1].Layouts
	i := slices.IndexFunc(ls, func(l ShaderLayout) bool { return l.Binding == 14 })
	j := slices.IndexFunc(ls, func(l ShaderLayout) bool { return l.Binding == 1 })
	if i < 0 || j < 0 {
		t.Fatal("missing material bindings")
	}
	// Test the pair in isolation so unrelated pipeline checks cannot mask
	// acceptance of an incompatible resource, even in legacy metadata.
	pair, err := json.Marshal(ShaderLayoutGroup{Type: "Fragment", Layouts: []ShaderLayout{ls[i], ls[j]}})
	if err != nil {
		t.Fatal(err)
	}
	for name, corrupt := range map[string]func(*ShaderLayout, *ShaderLayout){
		"set":          func(l, _ *ShaderLayout) { l.Set = 1 },
		"implicit":     func(l, _ *ShaderLayout) { l.Set = -1 },
		"legacy":       func(l, _ *ShaderLayout) { l.Kind, l.Name = "", "materialTexels" },
		"count":        func(l, _ *ShaderLayout) { l.Count = 2 },
		"array":        func(l, _ *ShaderLayout) { l.Dimensions = []uint32{1} },
		"writable":     func(l, _ *ShaderLayout) { l.NonWritable = false },
		"unreadable":   func(l, _ *ShaderLayout) { l.NonReadable = true },
		"uniform":      func(l, _ *ShaderLayout) { l.Kind = spirv.UniformBuffer },
		"no block":     func(l, _ *ShaderLayout) { l.Block = nil },
		"offset":       func(l, _ *ShaderLayout) { l.Block.RuntimeOffset = 16 },
		"stride":       func(l, _ *ShaderLayout) { l.Block.RuntimeStride = 8 },
		"fixed":        func(l, _ *ShaderLayout) { l.Block.Type.Members[0].Type.Length.Runtime = false },
		"signed":       func(l, _ *ShaderLayout) { l.Block.Type.Members[0].Type.Element.Kind = spirv.Int },
		"missing maps": func(_, m *ShaderLayout) { m.Binding = -1 },
		"map count":    func(_, m *ShaderLayout) { m.Count = 3 },
		"map shape":    func(_, m *ShaderLayout) { m.Dimensions = []uint32{2, 2} },
		"cube":         func(_, m *ShaderLayout) { m.Image.Dim = "Cube" },
	} {
		t.Run(name, func(t *testing.T) {
			var g ShaderLayoutGroup
			if err := json.Unmarshal(pair, &g); err != nil {
				t.Fatal(err)
			}
			corrupt(&g.Layouts[0], &g.Layouts[1])
			if _, err := mergeDescriptorLayouts([]ShaderLayoutGroup{g}); err == nil {
				t.Fatal("accepted invalid material storage")
			}
		})
	}
	for _, stage := range []string{"Vertex", "Compute", "Fragment"} {
		alias := ShaderLayoutGroup{Type: stage, Layouts: []ShaderLayout{ls[i]}}
		if _, err := mergeDescriptorLayouts([]ShaderLayoutGroup{d.LayoutGroups[1], alias}); err == nil {
			t.Fatal("accepted conflicting declaration in", stage)
		}
	}
	if _, err := mergeDescriptorLayouts([]ShaderLayoutGroup{
		{Type: "Fragment", Layouts: []ShaderLayout{ls[j]}},
		{Type: "Fragment", Layouts: []ShaderLayout{ls[i]}},
	}); err == nil {
		t.Fatal("accepted material storage hidden in a second fragment group")
	}
}
