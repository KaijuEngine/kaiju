// Copyright (c) 2015-present Brent Farris. MIT License.

package content_database

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/authoring/materialcook"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/loaders"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/textures"
)

func TestBasisTextureImport(t *testing.T) {
	const ext = "KHR_texture_basisu"
	for _, mode := range []string{"glb", "data", "externalWithFallback"} {
		t.Run(mode, func(t *testing.T) {
			root, dir := newTexturedMeshImportFileSystem(t)
			src, bin := texturedGLTFFixture(t)
			doc, err := meshFastDecodeJSON([]byte(src))
			if err != nil {
				t.Fatal(err)
			}
			fixture := "basis_etc1s.ktx2"
			if mode == "glb" {
				fixture = "basis_uastc.ktx2"
			}
			ktx, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "rendering", "loaders", "gltfcodec", "testdata", fixture))
			if err != nil {
				t.Fatal(err)
			}
			doc["extensionsUsed"] = []string{ext}
			tex := gltfObject(doc, "textures", 0)
			image := map[string]any{"mimeType": "image/ktx2"}
			index := 0
			name := "textured.gltf"
			switch mode {
			case "glb":
				name = "textured.glb"
				views := doc["bufferViews"].([]any)
				image["bufferView"] = len(views)
				doc["bufferViews"] = append(views, map[string]any{"buffer": 0, "byteOffset": len(bin), "byteLength": len(ktx)})
				bin = append(bin, ktx...)
				doc["buffers"] = []any{map[string]any{"byteLength": len(bin)}}
			case "data":
				image["uri"] = "data:image/ktx2;base64," + base64.StdEncoding.EncodeToString(ktx)
			case "externalWithFallback":
				// The first image is the standard PNG fallback. Both the loader
				// and generated Studio graph must select the second image.
				index = 1
				image["uri"] = "color%20map.ktx2"
				if err := root.WriteFile(filepath.Join(dir, "color map.ktx2"), ktx, 0600); err != nil {
					t.Fatal(err)
				}
			}
			doc["images"] = append(doc["images"].([]any)[:index], image)
			tex["extensions"] = map[string]any{ext: map[string]any{"source": index}}
			if index == 0 {
				delete(tex, "source")
				doc["extensionsRequired"] = []string{ext}
			}
			var raw []byte
			if mode == "glb" {
				raw, err = meshFastEncodeGLB(doc, bin)
			} else {
				raw, err = json.Marshal(doc)
			}
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, name)
			if err = root.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err = PlanProjectImport(root, filepath.ToSlash(path), ""); err != nil {
				t.Fatal(err)
			}
			db, err := assets.NewFileDatabase(root.FullPath(dir))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			source, err := loaders.GLTF(name, db)
			if err != nil {
				t.Fatal(err)
			}
			key := source.Meshes[0].Textures["baseColor"]
			if index == 1 {
				if key != "color map.ktx2" {
					t.Fatalf("selected %q instead of Basis image", key)
				}
			} else if !bytes.Equal(source.TextureBytes[key], ktx) {
				t.Fatal("source loader discarded encoded mip levels")
			}
			cache := New()
			items, err := Import(root.FullPath(path), root, &cache, "")
			if err != nil {
				t.Fatal(err)
			}
			item := items[0]
			var originalID string
			for i := range 2 {
				if i == 1 {
					item, err = Reimport(item.Id, root, &cache)
					if err != nil {
						t.Fatal(err)
					}
				}
				raw, err = root.ReadFile(item.ContentPath().String())
				if err != nil {
					t.Fatal(err)
				}
				mesh, err := kaiju_mesh.Deserialize(raw)
				if err != nil {
					t.Fatal(err)
				}
				id := mesh.Textures["baseColor"]
				if i == 1 && id != originalID {
					t.Fatalf("texture identity changed from %q to %q", originalID, id)
				}
				originalID = id
				texture, err := cache.Read(id)
				if err != nil || !texture.IsTexture() {
					t.Fatalf("unresolved texture %q: %v", id, err)
				}
				if index == 0 {
					if err := ValidateTextureProduct(root, texture); err != nil {
						t.Fatal(err)
					}
				}
				data, err := root.ReadFile(texture.ContentPath())
				if err != nil || !bytes.Equal(data, ktx) {
					t.Fatalf("Basis product mismatch: %v", err)
				}
				pixels, err := textures.ReadImage(data, id)
				if err != nil || pixels.Width != 8 || pixels.Height != 8 || !pixels.HasBlocks() {
					t.Fatalf("expected GPU-ready 8x8 texture: %v", err)
				}
				mat, err := cache.Read(mesh.Material)
				if err != nil {
					t.Fatal(err)
				}
				checkBasisMaterial(t, root, mat, id)
			}
		})
	}
}

func checkBasisMaterial(t *testing.T, root *project_file_system.FileSystem, mat CachedContent, textureID string) {
	t.Helper()
	var batch materialcook.Batch
	defer batch.Close()
	filters := []string{"Linear", "Nearest", "Linear"}
	for step, filter := range filters {
		raw, err := root.ReadFile(mat.Path)
		if err != nil {
			t.Fatal(err)
		}
		state, err := ms.ReadSource(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err = ms.ValidateSource(state); err != nil {
			t.Fatal(err)
		}
		var bound, actual string
		for i, p := range state.Doc.Parameters {
			switch p.ID {
			case "baseMap":
				bound = p.Asset
			case "baseFilter":
				actual = p.Asset
				if step+1 < len(filters) {
					state.Doc.Parameters[i].Asset = filters[step+1]
				}
			}
		}
		if bound != textureID || actual != filter {
			t.Fatalf("Studio texture %q (%s), want %q (%s)", bound, actual, textureID, filter)
		}
		if step+1 == len(filters) {
			break
		}
		raw, err = cookGLTFMaterial(&batch, state, mat.Id())
		if err != nil {
			t.Fatal(err)
		}
		if err = root.WriteFile(mat.Path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBasisTextureRejectsInvalidSource(t *testing.T) {
	if err := validateImport("broken.ktx2", []byte("invalid")); err == nil {
		t.Fatal("accepted invalid KTX2")
	}
	for _, tc := range []struct {
		source  int
		payload string
	}{{-1, "AAAA"}, {0, "AAAA"}, {1, "AAAA"}, {0, "%"}} {
		doc := map[string]any{
			"images":   []any{map[string]any{"uri": "data:image/ktx2;base64," + tc.payload}},
			"textures": []any{map[string]any{"extensions": map[string]any{"KHR_texture_basisu": map[string]any{"source": tc.source}}}},
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := loaders.GLTF("bad.gltf", assets.NewMockDB(map[string][]byte{"bad.gltf": raw})); err == nil {
			t.Fatal("loader accepted invalid Basis source", tc)
		}
		if _, _, _, err := meshFastGLTFImageSources(doc, nil, "bad.gltf"); err == nil {
			t.Fatal("editor accepted invalid Basis source", tc)
		}
	}
}
