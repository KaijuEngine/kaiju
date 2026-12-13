package content_database

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/loaders/load_result"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

func TestFoliageImportOptIn(t *testing.T) {
	root, dir := newConfigFS(t)
	src, bin := multiMeshGLTFFixture(t)
	var doc map[string]any
	if err := json.Unmarshal([]byte(src), &doc); err != nil {
		t.Fatal(err)
	}
	doc["buffers"] = []any{map[string]any{"byteLength": len(bin)}}
	doc["materials"] = []any{map[string]any{"alphaMode": "MASK", "alphaCutoff": .375, "doubleSided": true}, map[string]any{"alphaMode": "BLEND"}}
	for i, entry := range meshFastArrayField(doc, "meshes") {
		m, _ := meshFastMap(entry)
		p, _ := meshFastMap(meshFastArrayField(m, "primitives")[0])
		p["material"] = i
	}
	raw, err := meshFastEncodeGLB(doc, bin)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "Content/leaves.glb", raw)
	cache := New()
	build := func() CachedContent {
		t.Helper()
		if err := cache.Build(root); err != nil {
			t.Fatal(err)
		}
		cc, err := cache.Resolve("leaves.glb")
		if err != nil || cc.Config.Mesh == nil {
			t.Fatal(err)
		}
		return cc
	}
	cc := build()
	for _, enabled := range []bool{false, true, false} {
		cc.Config.Mesh.VirtualizedGeometry = "Enabled"
		cc.Config.Mesh.Foliage = enabled
		if err := WriteConfig(cc.Path, cc.Config, root); err != nil {
			t.Fatal(err)
		}
		cc = build()
		data, err := root.ReadFile(cc.Product)
		if err != nil {
			t.Fatal(err)
		}
		set, err := kaiju_mesh.DeserializeSet(data)
		if err != nil {
			t.Fatal(err)
		}
		if cc.Config.Mesh.Foliage != enabled || len(set.Meshes) != 2 || (set.Meshes[0].VirtualizedGeometry != nil) != enabled || set.Meshes[1].VirtualizedGeometry != nil {
			t.Fatalf("incorrect MASK/BLEND cooking with foliage=%t", enabled)
		}
		product, _, err := meshFastGLBChunks(data)
		if err != nil {
			t.Fatal(err)
		}
		materials := meshFastArrayField(product, "materials")
		mask, _ := meshFastMap(materials[0])
		blend, _ := meshFastMap(materials[1])
		cutoff, ok := meshFastFloat(mask["alphaCutoff"])
		if mask["alphaMode"] != "MASK" || !ok || cutoff != .375 || mask["doubleSided"] != true || blend["alphaMode"] != "BLEND" {
			t.Fatalf("changed alpha or two-sided material %+v", materials)
		}
	}
}

func TestFoliageImportExclusions(t *testing.T) {
	data := meshImportPostProcData{}
	for _, mode := range []string{"MASK", "BLEND", "MASK", "MASK", "MASK"} {
		data.meshes = append(data.meshes, load_result.Mesh{MaterialAlphaMode: mode, MaterialDoubleSided: true})
		data.set.Meshes = append(data.set.Meshes, kaiju_mesh.KaijuMesh{
			Verts:   []vg.Vertex{{}, {Position: matrix.Vec3{1, 0, 0}}, {Position: matrix.Vec3{0, 1, 0}}},
			Indexes: []uint32{0, 1, 2},
		})
	}
	data.isAnimated = []bool{false, false, true, false, false}
	data.set.Meshes[3].Verts[0].JointWeights[0] = 1
	data.set.Meshes[4].Verts[0].MorphTarget[0] = 1
	for _, enabled := range []bool{false, true} {
		if err := cookImportedGeometry(data, vg.DefaultSettings(), "Enabled", enabled); err != nil {
			t.Fatal(err)
		}
		for i, m := range data.set.Meshes {
			if (m.VirtualizedGeometry != nil) != (enabled && i == 0) {
				t.Fatalf("foliage=%t, unexpected cooking for mesh %d", enabled, i)
			}
		}
	}
}
