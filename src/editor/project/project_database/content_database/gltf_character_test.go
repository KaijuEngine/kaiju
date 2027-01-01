// Copyright (c) 2015-present Brent Farris. MIT License.

package content_database

import (
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSkinDetectionIndependentOfClips(t *testing.T) {
	doc := map[string]any{
		"nodes":      []any{map[string]any{"mesh": 0, "skin": 0}, map[string]any{"mesh": 0}},
		"meshes":     []any{map[string]any{"primitives": []any{map[string]any{}}}},
		"animations": []any{map[string]any{"channels": []any{map[string]any{"target": map[string]any{"node": 1, "path": "weights"}}}}},
	}
	parts, err := meshFastGLTFSubmeshes(doc, nil)
	if err != nil || len(parts) != 2 || !parts[0].Skinned || parts[1].Skinned || parts[0].IsAnimated || !parts[1].IsAnimated {
		t.Fatalf("skin detection: %+v %v", parts, err)
	}
	for _, p := range parts {
		mat := meshMaterialData(nil, p.Skinned, nil)
		if (mat.Shader == "basic_skinned.shader") != p.Skinned {
			t.Fatal(mat.Shader)
		}
	}
}

// Optional corpus test. Point KAIJU_GLTF_SAMPLES at the root of a local
// Khronos glTF-Sample-Assets checkout. No downloads during normal tests.
func TestKhronosCharacterSamples(t *testing.T) {
	root := os.Getenv("KAIJU_GLTF_SAMPLES")
	if root == "" {
		t.Skip("set KAIJU_GLTF_SAMPLES to glTF-Sample-Assets")
	}
	for _, name := range []string{"AnimatedMorphCube", "MorphPrimitivesTest", "MorphStressTest", "SimpleMorph", "SimpleSkin", "RiggedFigure", "RiggedSimple", "CesiumMan", "Fox", "BrainStem"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(root, "Models", name)
			path := filepath.Join(dir, "glTF-Binary", name+".glb")
			if _, err := os.Stat(path); err != nil {
				path = filepath.Join(dir, "glTF", name+".gltf")
			}
			product, err := (Mesh{}).Import(path, nil)
			if err != nil {
				t.Fatal(err)
			}
			src, err := kaiju_mesh.DeserializeSet(product.Variants[0].Data)
			if err != nil {
				t.Fatal(err)
			}
			data, err := src.Serialize()
			if err != nil {
				t.Fatal(err)
			}
			out, err := kaiju_mesh.DeserializeSet(data)
			if err != nil || len(src.Meshes) != len(out.Meshes) {
				t.Fatalf("reopen: %v", err)
			}
			var targets, joints, tracks int
			for i, m := range out.Meshes {
				original := src.Meshes[i]
				if !reflect.DeepEqual(m.MorphTargets, original.MorphTargets) || len(m.Joints) != len(original.Joints) || len(m.Animations) != len(original.Animations) {
					t.Fatalf("changed mesh %d", i)
				}
				for j, b := range m.Joints {
					old := original.Joints[j]
					if b.Name != old.Name || b.Id != old.Id || b.Parent != old.Parent || b.Skin != old.Skin {
						t.Fatalf("changed joint %d", j)
					}
				}
				targets += len(m.MorphTargets)
				joints += len(m.Joints)
				for _, clip := range m.Animations {
					for _, track := range clip.Tracks() {
						if track.PathType != kaiju_mesh.AnimPathWeights {
							continue
						}
						tracks++
						weights := track.SampleWeights(nil, .37)
						if len(weights) != len(m.MorphTargets) {
							t.Fatal("wrong channel width")
						}
						if _, err := m.MorphedVertices(weights); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			t.Logf("%d parts, %d joints, %d targets, %d weight channels", len(out.Meshes), joints, targets, tracks)
			if targets+joints == 0 || name == "AnimatedMorphCube" && tracks == 0 {
				t.Fatal("lost character data")
			}
		})
	}
}
