// Copyright (c) 2015-present Brent Farris. MIT License.

package content_database

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring/materialcook"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// Exercise alternate encodings too. Only classify known decoder failures
// after actually trying the import. Graph or binding errors always fail.
func checkSampleError(t *testing.T, name string, err error) {
	t.Helper()
	if err == nil {
		return
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "unsupported KHR_texture_basisu") && strings.Contains(msg, "without fallback"):
	case strings.Contains(name, "KTX-BasisU") && strings.Contains(msg, ".ktx2"):
	case strings.Contains(name, "Meshopt") && strings.Contains(msg, "exceeds glb BIN chunk"):
	case strings.Contains(name, "Draco") && strings.Contains(msg, "invalid buffer view -1"):
	case (strings.Contains(name, "Quantized") || strings.Contains(name, "MeshoptCubeTest")) && strings.Contains(msg, "accessor must be VEC3/5126"):
	case strings.Contains(name, "PrimitiveMode") && strings.Contains(msg, "unsupported glTF primitive mode"):
	default:
		t.Fatal(err)
	}
	t.Skipf("unsupported encoding: %v", err)
}

// Use every published encoding, including embedded and binary assets. Each
// import gets its own empty project so no sample can reuse a previous result.
func TestKhronosMaterialSamples(t *testing.T) {
	root := os.Getenv("KAIJU_GLTF_SAMPLES")
	if root == "" {
		t.Skip("set KAIJU_GLTF_SAMPLES to glTF-Sample-Assets")
	}
	count := 0
	for _, ext := range []string{"*.gltf", "*.glb"} {
		files, err := filepath.Glob(filepath.Join(root, "Models", "*", "*", ext))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			count++
			rel, _ := filepath.Rel(filepath.Join(root, "Models"), file)
			t.Run(filepath.ToSlash(rel), func(t *testing.T) {
				fs, _ := newEmptyMeshImportProjectFileSystem(t, "sample")
				cache := New()
				result, err := Import(file, fs, &cache, "")
				checkSampleError(t, rel, err)
				raw, err := fs.ReadFile(result[0].ContentPath().String())
				if err != nil {
					t.Fatal(err)
				}
				mats := cache.ListByType("Material")
				if len(mats) == 0 {
					t.Fatal("missing materials")
				}
				ids := map[string]bool{}
				for _, entry := range mats {
					data, err := fs.ReadFile(entry.Path)
					if err != nil {
						t.Fatal(err)
					}
					state, err := ms.ReadSource(data)
					if err != nil {
						t.Fatal(err)
					}
					if err = ms.ValidateSource(state); err != nil {
						t.Fatal(err)
					}
					var product rendering.MaterialData
					if err = json.Unmarshal(data, &product); err != nil {
						t.Fatal(err)
					}
					if product.Program == nil {
						t.Fatal("missing program")
					}
					if err = product.ValidateProgram(); err != nil {
						t.Fatal(err)
					}
					for _, slot := range product.Textures {
						if cc, err := cache.Read(slot.Texture); err != nil || !cc.IsTexture() {
							t.Fatalf("unresolved texture %q", slot.Texture)
						}
					}
					ids[entry.Id()] = true
				}
				t.Logf("editable materials %d/%d", len(ids), len(mats))
				set, err := km.DeserializeSet(raw)
				checkSampleError(t, rel, err)
				for _, mesh := range set.Meshes {
					if !ids[mesh.Material] {
						t.Fatalf("missing base binding %q", mesh.Material)
					}
					for name, id := range mesh.MaterialVariants {
						if !ids[id] || mesh.MaterialForVariant(name) != id {
							t.Fatal("missing variant", name)
						}
					}
					if strings.HasPrefix(filepath.Base(file), "MaterialsVariantsShoe.") && len(mesh.MaterialVariants) != 3 {
						t.Fatal(mesh.MaterialVariants)
					}
				}
			})
		}
	}
	if count == 0 {
		t.Fatal("no sample files")
	}
}

func TestGLTFMaterialVariantAndUVRoundTrip(t *testing.T) {
	fs, dir := newTexturedMeshImportFileSystem(t)
	src, _ := texturedGLTFFixture(t)
	doc, err := meshFastDecodeJSON([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	const ext = "KHR_materials_variants"
	doc["extensions"] = map[string]any{ext: map[string]any{"variants": []any{map[string]any{"name": "Red"}}}}
	mat := gltfObject(doc, "materials", 0)
	mat["normalTexture"] = map[string]any{"index": 0, "texCoord": 1}
	mat["pbrMetallicRoughness"].(map[string]any)["baseColorFactor"] = []float32{.25, .5, .75, 1}
	doc["materials"] = append(doc["materials"].([]any), map[string]any{"alphaMode": "BLEND", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float32{1, 0, 0, .25}}})
	prim := gltfObject(gltfObject(doc, "meshes", 0), "primitives", 0)
	prim["extensions"] = map[string]any{ext: map[string]any{"mappings": []any{map[string]any{"material": 1, "variants": []int{0}}}}}
	prim["attributes"].(map[string]any)["TEXCOORD_1"] = 2
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "textured.gltf")
	if err = fs.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	cache := New()
	imported, err := Import(fs.FullPath(path), fs, &cache, "")
	if err != nil {
		t.Fatal(err)
	}
	result := imported[0]
	var variant string
	for i := range 2 {
		if i > 0 {
			result, err = Reimport(result.Id, fs, &cache)
			if err != nil {
				t.Fatal(err)
			}
		}
		raw, err := fs.ReadFile(result.ContentPath().String())
		if err != nil {
			t.Fatal(err)
		}
		mesh, err := km.Deserialize(raw)
		if err != nil {
			t.Fatal(err)
		}
		id := mesh.MaterialForVariant("Red")
		if id == "" || id == mesh.Material || mesh.MaterialForVariant("unknown") != mesh.Material || i == 1 && id != variant {
			t.Fatal("incorrect variant bindings", mesh.MaterialVariants)
		}
		variant = id
		if referenced, err := km.GLBReferencesAsset(raw, variant); err != nil || !referenced {
			t.Fatalf("variant missing from asset dependencies: %v", err)
		}
		cc, err := cache.Read(id)
		if err != nil {
			t.Fatal(err)
		}
		raw, err = fs.ReadFile(cc.Path)
		if err != nil {
			t.Fatal(err)
		}
		s, err := ms.ReadSource(raw)
		if err != nil || s.Blend != "transparent" || s.Shadows {
			t.Fatalf("variant: %v %v", s.Blend, err)
		}
		if !mesh.HasUV1 || mesh.Verts[1].UV1() != (matrix.Vec2{1, 0}) || mesh.Verts[1].Tangent != (matrix.Vec4{1, 0, 0, 1}) || mesh.Verts[0].Color != matrix.ColorWhite() {
			t.Fatalf("vertex: %+v", mesh.Verts[1])
		}
		raw, err = mesh.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		reopened, err := km.Deserialize(raw)
		if err != nil || len(reopened.MorphTargets) != 0 || !reopened.HasUV1 || reopened.Verts[1].UV1() != mesh.Verts[1].UV1() || reopened.MaterialForVariant("Red") != variant {
			t.Fatalf("GLB round trip: %v", err)
		}
	}
	// An older manifest has no StudioFactors flag. A retained native
	// material still needs the original tint after the cache is rebuilt.
	entry, err := cache.Read(result.Id)
	if err != nil {
		t.Fatal(err)
	}
	part := &entry.Config.Mesh.Submeshes[0]
	if !part.StudioFactors {
		t.Fatal("lost Studio assignment on reimport")
	}
	part.StudioFactors = false
	part.Material = "basic.material"
	if err := WriteConfig(entry.Path, entry.Config, fs); err != nil {
		t.Fatal(err)
	}
	cache.IndexCachedContent(entry)
	result, err = Reimport(result.Id, fs, &cache)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := fs.ReadFile(result.ContentPath().String())
	if err != nil {
		t.Fatal(err)
	}
	mesh, err := km.Deserialize(raw)
	if err != nil {
		t.Fatal(err)
	}
	if mesh.Material != "basic.material" || mesh.Verts[0].Color != (matrix.Color{.25, .5, .75, 1}) {
		t.Fatalf("lost legacy tint: %v %v", mesh.Material, mesh.Verts[0].Color)
	}
}

func TestGLTFStudioChannels(t *testing.T) {
	doc, err := meshFastDecodeJSON([]byte(`{
 "textures":[{"source":0,"sampler":0},{"source":1}],
 "samplers":[{"magFilter":9728,"wrapS":33648,"wrapT":33071}],
 "materials":[{"alphaMode":"MASK","alphaCutoff":0.31,"doubleSided":true,
 "emissiveFactor":[0.25,0.5,1],"emissiveTexture":{"index":0},
 "pbrMetallicRoughness":{"baseColorFactor":[0.5,1,1,0.75],"baseColorTexture":{"index":0},
 "metallicFactor":0,"roughnessFactor":0.25,"metallicRoughnessTexture":{"index":1}},
 "normalTexture":{"index":1,"scale":0.3,"extensions":{"KHR_texture_transform":{"texCoord":1,"scale":[2,3],"offset":[0.5,0],"rotation":1}}},
 "occlusionTexture":{"index":1,"strength":0.125}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	mat := gltfObject(doc, "materials", 0)
	s, err := gltfStudioMaterial(doc, mat, true, func(i int) string { return []string{"color.png", "data.png"}[i] })
	if err != nil {
		t.Fatal(err)
	}
	if !s.Skinned || !s.TwoSided || !s.PBR || s.Blend != "masked" || s.Cutoff != .31 {
		t.Fatal(s)
	}
	ops := map[string]string{}
	for _, n := range s.Doc.Nodes {
		ops[n.ID] = n.Op
	}
	for id, want := range map[string]string{
		"metalChannel": "z", "roughChannel": "y", "occlusionR": "x",
		"linearBase": "srgb_to_linear", "linearLight": "srgb_to_linear", "baseAlpha": "w",
		"normalUV": "transform_uv", "scaledNormal": "scale_normal_map",
		"basexMirror": "one_minus", "baseyClamp": "saturate",
	} {
		if ops[id] != want {
			t.Errorf("%s operation = %q, want %q", id, ops[id], want)
		}
	}
	params := map[string][]matrix.Float{}
	for _, p := range s.Doc.Parameters {
		params[p.ID] = p.Default
	}
	for id, want := range map[string][]matrix.Float{"metallic": {0}, "roughness": {.25}, "opacity": {.75}, "emissive": {.25, .5, 1}, "normal_scale": {2, 3}, "strength": {.125}, "normalScale": {.3}} {
		if !reflect.DeepEqual(params[id], want) {
			t.Errorf("%s: %v", id, params[id])
		}
	}
	var batch materialcook.Batch
	defer batch.Close()
	for _, roughness := range []matrix.Float{.25, .75, .25} {
		for i, p := range s.Doc.Parameters {
			if p.ID == "roughness" {
				s.Doc.Parameters[i].Default = []matrix.Float{roughness}
			}
		}
		raw, err := cookGLTFMaterial(&batch, s, "test")
		if err != nil {
			t.Fatal(err)
		}
		var product rendering.MaterialData
		if err := json.Unmarshal(raw, &product); err != nil {
			t.Fatal(err)
		}
		if !product.TwoSided || !product.CastsShadows || product.Program.Shadow == nil || product.ShaderPipeline != "pbr_masked.shaderpipeline" {
			t.Fatal("incorrect masked surface or shadow pipeline")
		}
		filters := map[string]string{}
		for _, tex := range product.Textures {
			filters[tex.Texture] = tex.Filter
		}
		if filters["color.png"] != "Nearest" || filters["data.png"] != "Linear" {
			t.Fatalf("unexpected texture filters: %v", filters)
		}
		got, err := ms.ReadSource(raw)
		if err != nil || !reflect.DeepEqual(s, got) {
			t.Fatalf("reopen changed source: %v", err)
		}
		s = got
	}
}

func TestGLTFStudioDefaultsAndUnlit(t *testing.T) {
	s, err := gltfStudioMaterial(nil, nil, false, nil)
	if err != nil || !s.PBR || s.TwoSided || s.Blend != "opaque" || s.Doc.Outputs["opacity"] != "" {
		t.Fatalf("default material: %v %v", s.Blend, err)
	}
	for _, p := range s.Doc.Parameters {
		if (p.ID == "metallic" || p.ID == "roughness") && p.Default[0] != 1 {
			t.Errorf("wrong default for %s", p.ID)
		}
	}
	doc, err := meshFastDecodeJSON([]byte(`{"materials":[{"extensions":{"KHR_materials_unlit":{}},"alphaMode":"MASK","pbrMetallicRoughness":{"baseColorTexture":{"index":0}}}],"textures":[{"source":0,"extensions":{"EXT_texture_webp":{"source":1}}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	mat := gltfObject(doc, "materials", 0)
	s, err = gltfStudioMaterial(doc, mat, false, func(i int) string {
		if i != 1 {
			t.Errorf("expected WebP source, got %d", i)
		}
		return "image.webp"
	})
	if err != nil || s.PBR || s.Blend != "masked" || s.Cutoff != .5 || s.Doc.Outputs["metallic"] != "" || s.Doc.Outputs["opacity"] == "" {
		t.Fatalf("unlit material: %v %v", s.Blend, err)
	}
	gltfObject(doc, "textures", 0)["extensions"] = map[string]any{}
	if source, ok := meshFastGLTFTextureImage(doc, 0); !ok || source != 0 {
		t.Fatal("missing core image fallback")
	}
}
