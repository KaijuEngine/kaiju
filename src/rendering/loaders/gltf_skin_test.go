// Copyright (c) 2015-present Brent Farris. MIT License.

package loaders

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

func TestGLTFPerNodeSkinsAndQuantizedInfluences(t *testing.T) {
	b := gltfTestBuilder{}
	pos := b.addMorphAccessor([]matrix.Vec3{{}, {1, 0, 0}, {0, 1, 0}})
	ids := b.addFloatAccessor([]byte{0, 1, 2, 3, 0, 1, 2, 3, 0, 1, 2, 3}, 0, 5121, 3, "VEC4")
	weights := b.addFloatAccessor([]byte{51, 51, 51, 51, 51, 51, 51, 51, 51, 51, 51, 51}, 0, 5121, 3, "VEC4")
	b.accessors[weights]["normalized"] = true
	extraIDs := b.addFloatAccessor([]byte{4, 0, 0, 0, 4, 0, 0, 0, 4, 0, 0, 0}, 0, 5121, 3, "VEC4")
	extraWeights := b.addFloatAccessor(u16Bytes(13107, 0, 0, 0, 13107, 0, 0, 0, 13107, 0, 0, 0), 0, 5123, 3, "VEC4")
	b.accessors[extraWeights]["normalized"] = true
	attrs := map[string]int{"POSITION": pos, "JOINTS_0": ids, "WEIGHTS_0": weights, "JOINTS_1": extraIDs, "WEIGHTS_1": extraWeights}
	nodes := []map[string]any{{"mesh": 0, "skin": 1}, {"mesh": 0, "skin": 0}, {"mesh": 0}, {"name": "Rig", "children": []int{4}}, {"name": "Hip", "children": []int{5}}, {"name": "Helper", "children": []int{6}}, {"name": "Arm"}, {}, {}, {}}
	doc := map[string]any{"asset": map[string]string{"version": "2.0"},
		"buffers":     []map[string]any{{"uri": "rig.bin", "byteLength": len(b.data)}},
		"bufferViews": b.bufferViews, "accessors": b.accessors,
		"meshes": []map[string]any{{"primitives": []map[string]any{{"attributes": attrs}}}},
		"skins":  []map[string]any{{"name": "body", "joints": []int{4, 6, 7, 8, 9}}, {"name": "other", "joints": []int{9, 8, 7, 6, 4}}},
		"nodes":  nodes}
	load := func() error {
		data, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		result, err := GLTF("rig.gltf", assets.NewMockDB(map[string][]byte{"rig.gltf": data, "rig.bin": b.data}))
		if err != nil {
			return err
		}
		a, c, prop := result.Meshes[0], result.Meshes[1], result.Meshes[2]
		if a.Skin.Name != "other" || a.Skin.Joints[0].Id != 9 || c.Skin.Joints[0].Id != 4 || prop.Skin != nil || len(result.Joints) != 0 {
			t.Fatal("wrong per-node skins")
		}
		if len(c.Skin.Joints) != 7 || !c.Skin.Joints[5].Helper || c.Skin.Joints[0].Skin != matrix.Mat4Identity() {
			t.Fatal("missing ancestors or identity bind")
		}
		if a.AdditionalWeights[0][0].IDs[0] != 4 || !matrix.Approx(a.AdditionalWeights[0][0].Weights[0], .2) || !matrix.Approx(a.Verts[0].JointWeights[3], .2) {
			t.Fatal("influence sets normalized separately")
		}
		return nil
	}
	if err := load(); err != nil {
		t.Fatal(err)
	}
	nodes[0]["skin"] = 5
	if load() == nil {
		t.Fatal("invalid skin accepted")
	}
	nodes[0]["skin"] = 1
	b.accessors[extraWeights]["normalized"] = false
	if load() == nil {
		t.Fatal("unnormalized integer weights accepted")
	}
	b.accessors[extraWeights]["normalized"] = true
	delete(attrs, "WEIGHTS_1")
	if load() == nil {
		t.Fatal("unpaired influence set accepted")
	}
}
