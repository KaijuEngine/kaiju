// Copyright (c) 2015-present Brent Farris. MIT License.
package loaders

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/gltf"
)

func TestGLTFSceneSelection(t *testing.T) {
	source := `{"asset":{"version":"2.0"},"scene":1,"scenes":[{"name":"A","nodes":[0]},{"name":"B","nodes":[1]}],
 "nodes":[{"camera":0},{"children":[2],"matrix":[0,2,0,0,3,0,0,0,0,0,1,0,7,8,9,1]},
 {"camera":1,"extensions":{"KHR_lights_punctual":{"light":0}}}],
 "extensionsRequired":["KHR_lights_punctual"],"extensionsUsed":["KHR_lights_punctual"],
 "extensions":{"KHR_lights_punctual":{"lights":[{"type":"spot","spot":{}}]}},
 "cameras":[{"type":"orthographic","orthographic":{"xmag":4,"ymag":2,"znear":0,"zfar":50}},
 {"type":"perspective","perspective":{"yfov":1,"znear":0.1}}]}`
	read := func(s string, o GLTFLoadOptions) error {
		_, err := GLTFWithOptions("view.gltf", assets.NewMockDB(map[string][]byte{"view.gltf": []byte(s)}), o)
		return err
	}
	db := assets.NewMockDB(map[string][]byte{"view.gltf": []byte(source)})
	r, err := GLTF("view.gltf", db)
	if err != nil {
		t.Fatal(err)
	}
	if !r.IsValid() || r.Nodes[0].InScene || !r.Nodes[2].InScene || r.Nodes[2].Parent != 1 || r.Nodes[2].Camera.Perspective.YFov != 1 || r.Nodes[2].Light.Intensity != 1 || r.Nodes[2].Light.Color != matrix.Vec3One() {
		t.Fatalf("bad scene: %+v", r)
	}
	n := r.Nodes[1]
	if n.Position != (matrix.Vec3{7, 8, 9}) || n.Scale != (matrix.Vec3{2, -3, 1}) {
		t.Fatal(n)
	}
	i := 0
	r, err = GLTFWithOptions("view.gltf", db, GLTFLoadOptions{Scene: &i})
	if err != nil || !r.Nodes[0].InScene || r.Nodes[1].InScene || r.Nodes[0].Camera.Orthographic.XMag != 4 {
		t.Fatalf("override: %+v %v", r, err)
	}
	i = 2
	if read(source, GLTFLoadOptions{Scene: &i}) == nil {
		t.Fatal("invalid scene accepted")
	}
	for _, v := range [][2]string{{`"extensionsRequired":["KHR_lights_punctual"]`, `"extensionsRequired":["UNKNOWN_required"]`}, {`"camera":1`, `"camera":5`}, {`"children":[2]`, `"children":[1]`}, {`"light":0`, `"light":2`}, {`"matrix":`, `"scale":[1,1,1],"matrix":`}} {
		if err := read(strings.Replace(source, v[0], v[1], 1), GLTFLoadOptions{}); err == nil {
			t.Fatal("accepted", v)
		}
	}
}

func TestGLTFListModes(t *testing.T) {
	for mode, want := range [][]uint32{{0, 1, 2, 3}, {0, 1, 2, 3}, {0, 1, 1, 2, 2, 3, 3, 0}, {0, 1, 1, 2, 2, 3}, {0, 1, 2}, {0, 1, 2, 2, 1, 3}, {0, 1, 2, 0, 2, 3}} {
		b := gltfTestBuilder{}
		count := 4
		if mode == 4 {
			count = 3
		}
		pos, nml, _, _ := b.addTightPrimitiveAccessors(testGLTFGeneratedVertices(count, 0), nil)
		r, err := b.loadPrimitive(t, map[string]any{"mode": mode, "attributes": map[string]int{"POSITION": pos, "NORMAL": nml}})
		if err != nil {
			t.Fatal(mode, err)
		}
		if !slices.Equal(r.Meshes[0].Indexes, want) || r.Meshes[0].Topology != []string{"Points", "Lines", "Lines", "Lines", "", "", ""}[mode] {
			t.Fatalf("mode %d: %+v", mode, r.Meshes[0])
		}
	}
}

func TestGLTFSparsePositionAndIndices(t *testing.T) {
	b := gltfTestBuilder{}
	pos, nml, _, idx := b.addInterleavedPrimitiveAccessors(testGLTFGeneratedVertices(3, 0), []byte{0, 1, 2})
	for _, i := range []int{pos, idx} {
		values := vec3Bytes([]matrix.Vec3{{8, 9, 10}})
		if i == idx {
			values = []byte{2}
		}
		b.accessors[i]["sparse"] = map[string]any{"count": 1,
			"indices": map[string]any{"componentType": 5123, "bufferView": b.addBufferView(u16Bytes(1), 0)},
			"values":  map[string]any{"bufferView": b.addBufferView(values, 0)}}
	}
	r, err := b.loadPrimitive(t, map[string]any{"attributes": map[string]int{"POSITION": pos, "NORMAL": nml}, "indices": idx})
	if err != nil {
		t.Fatal(err)
	}
	m := r.Meshes[0]
	if m.Verts[1].Position != (matrix.Vec3{8, 9, 10}) || m.Verts[2].Position != (matrix.Vec3{2, 3, 0}) || m.Indexes[1] != 2 {
		t.Fatal(m)
	}
}

// Exercise the direct SDK loader independently of the editor's GLB repacking.
func TestKhronosSceneSamples(t *testing.T) {
	root := os.Getenv("KAIJU_GLTF_SAMPLES")
	if root == "" {
		t.Skip("set KAIJU_GLTF_SAMPLES to glTF-Sample-Assets")
	}
	count := 0
	err := filepath.WalkDir(filepath.Join(root, "Models"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		ext := filepath.Ext(path)
		if ext != ".glb" && ext != ".gltf" {
			return nil
		}
		count++
		rel, _ := filepath.Rel(root, path)
		t.Run(filepath.ToSlash(rel), func(t *testing.T) {
			db, err := assets.NewFileDatabase(filepath.Dir(path))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if ext == ".glb" {
				raw = raw[20 : 20+binary.LittleEndian.Uint32(raw[12:])]
			}
			var doc gltf.GLTF
			if err = json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			for i := range max(1, len(doc.Scenes)) {
				opt := GLTFLoadOptions{}
				if len(doc.Scenes) > 0 {
					opt.Scene = &i
				}
				r, err := GLTFWithOptions(filepath.Base(path), db, opt)
				for _, required := range doc.ExtensionsRequired {
					switch required {
					case "KHR_materials_unlit", "KHR_materials_variants", "KHR_lights_punctual", "KHR_texture_transform",
						"KHR_mesh_quantization", "EXT_meshopt_compression", "KHR_meshopt_compression",
						"KHR_draco_mesh_compression", "KHR_texture_basisu", "EXT_mesh_gpu_instancing":
						continue
					}
					if err == nil || !strings.Contains(err.Error(), "unsupported required glTF extension") || !strings.Contains(err.Error(), required) {
						t.Fatalf("expected rejection of %s, got %v", required, err)
					}
					t.Log("expected rejection", required)
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				expected := 0
				var check func(int32)
				check = func(id int32) {
					n := doc.Nodes[id]
					got := r.Nodes[id]
					if !got.InScene || (got.Camera != nil) != (n.Camera != nil) || (got.Light != nil) != (n.Extensions.Light != nil) {
						t.Fatalf("lost node %d", id)
					}
					if n.Mesh != nil {
						expected += len(doc.Meshes[*n.Mesh].Primitives)
					}
					if n.Extensions.Instances != nil {
						for name, index := range n.Extensions.Instances.Attributes {
							if got.Instances == nil || len(got.Instances.Transforms) != int(doc.Accessors[index].Count) {
								t.Fatalf("node %d: lost instances for %s", id, name)
							}
						}
					}
					for _, child := range n.Children {
						check(child)
					}
				}
				if len(doc.Scenes) > 0 {
					for _, id := range doc.Scenes[i].Nodes {
						check(id)
					}
				} else {
					for _, id := range r.SceneRoots {
						check(id)
					}
				}
				if len(r.Meshes) != expected {
					t.Fatalf("scene %d: want %d meshes, got %d", i, expected, len(r.Meshes))
				}
				for _, m := range r.Meshes {
					if !m.Node.InScene {
						t.Fatalf("mesh outside scene %d", i)
					}
					for _, j := range m.Indexes {
						if int(j) >= len(m.Verts) {
							t.Fatal("invalid output index", j)
						}
					}
				}
			}
		})
		return nil
	})
	if err != nil || count == 0 {
		t.Fatalf("sample count %d: %v", count, err)
	}
}
