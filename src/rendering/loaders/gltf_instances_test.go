// Copyright (c) 2015-present Brent Farris. MIT License.
package loaders

import (
	"encoding/json"
	"slices"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

func TestGLTFMeshInstances(t *testing.T) {
	b := gltfTestBuilder{}
	pos := b.addMorphAccessor([]matrix.Vec3{{}, {1, 0, 0}, {0, 1, 0}})
	// Two strided translations interleaved with custom unsigned IDs.
	data := append(vec3Bytes([]matrix.Vec3{{-1, 0, 0}}), u32Bytes(7)...)
	data = append(data, vec3Bytes([]matrix.Vec3{{2, 0, 0}})...)
	view := b.addBufferView(append(data, u32Bytes(42)...), 16)
	tr := b.addAccessor(view, 0, 5126, 2, "VEC3")
	id := b.addAccessor(view, 12, 5125, 2, "SCALAR")
	rv := b.addBufferView([]byte{0, 0, 0, 127, 0, 127, 0, 0}, 0)
	rot := b.addAccessor(rv, 0, 5120, 2, "VEC4")
	b.accessors[rot]["normalized"] = true
	attrs := map[string]int{"TRANSLATION": tr, "ROTATION": rot, "_ID": id}
	node := map[string]any{"mesh": 0, "translation": []int{9, 0, 0}, "extensions": map[string]any{"EXT_mesh_gpu_instancing": map[string]any{"attributes": attrs}}}
	doc := map[string]any{
		"asset":              map[string]any{"version": "2.0"},
		"extensionsRequired": []string{"EXT_mesh_gpu_instancing"},
		"extensionsUsed":     []string{"EXT_mesh_gpu_instancing"},
		"buffers":            []map[string]any{{"uri": "a.bin", "byteLength": len(b.data)}},
		"bufferViews":        b.bufferViews,
		"accessors":          b.accessors,
		"nodes":              []map[string]any{node},
		"meshes":             []map[string]any{{"primitives": []map[string]any{{"attributes": map[string]int{"POSITION": pos}}}}},
	}
	read := func(valid bool) {
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		result, err := GLTF("a.gltf", assets.NewMockDB(map[string][]byte{"a.gltf": raw, "a.bin": b.data}))
		if !valid {
			if err == nil {
				t.Fatal("accepted invalid instancing data")
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Meshes) != 1 || result.Meshes[0].Node != &result.Nodes[0] || result.Nodes[0].Position[0] != 9 {
			t.Fatal("duplicated geometry or lost source transform")
		}
		inst := result.Nodes[0].Instances
		if inst == nil || len(inst.Transforms) != 2 || inst.Transforms[0].Scale != matrix.Vec3One() ||
			inst.Transforms[1].Position[0] != 2 || inst.Transforms[1].Rotation.Y() != 1 ||
			!slices.Equal(inst.Attributes["_ID"].Data, u32Bytes(7, 42)) {
			t.Fatalf("instances %+v", inst)
		}
	}
	read(true)
	b.accessors[rot]["normalized"] = false
	read(false)
	b.accessors[rot]["normalized"] = true
	b.accessors[id]["count"] = 1
	read(false)
	b.accessors[id]["count"] = 2
	attrs["SCALE"] = rot
	read(false)
	delete(attrs, "SCALE")
	attrs["ROTATION"] = 100
	read(false)
	attrs["ROTATION"] = rot
	delete(node, "mesh")
	read(false)
}
