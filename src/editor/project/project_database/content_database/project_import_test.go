package content_database

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestReadImportedEmbeddedTexture(t *testing.T) {
	t.Run("inline", func(t *testing.T) { checkImportedTexture(t, false) })
	t.Run("companion", func(t *testing.T) { checkImportedTexture(t, true) })
}

func checkImportedTexture(t *testing.T, companion bool) {
	root, dir := newEmptyMeshImportProjectFileSystem(t, "model_import")
	writeFile(t, root.Name(), pfs.ProjectConfigFile, []byte("{}"))
	data, _ := embeddedTextureGLBFixture(t)
	extra := []byte{0, 1, 2, 3}
	if companion {
		doc, bin, err := meshFastGLBChunks(data)
		if err != nil {
			t.Fatal(err)
		}
		doc["buffers"] = append(meshFastArrayField(doc, "buffers"), map[string]any{"byteLength": len(extra), "uri": "other.bin"})
		data, err = meshFastEncodeGLB(doc, bin)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, root.Name(), path.Join(dir, "other.bin"), extra)
	}
	src := path.Join(dir, "embedded.glb")
	writeFile(t, root.Name(), src, data)
	plan, err := PlanProjectImport(root, src, "Content/Models/embedded.glb")
	if err != nil {
		t.Fatal(err)
	}
	cache := New()
	entries, err := plan.Commit(t.Context(), &cache)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(entries, func(e CachedContent) bool { return e.Virtual })
	if index < 0 {
		t.Fatal("missing virtual texture")
	}
	model, tex := entries[0], entries[index]
	check := func(want bool) {
		t.Helper()
		fresh, err := ReadSources(root)
		if err != nil {
			t.Fatal(err)
		}
		if m, err := fresh.Read(model.Id()); err != nil || m.ContentPath() != model.Path {
			t.Fatal("model should still use original source", m, err)
		}
		image, err := fresh.Read(tex.Id())
		if (err == nil) != want || want && (!image.Virtual || image.ContentPath() != tex.Product) {
			t.Fatalf("expected texture present=%v, got %v %v", want, image, err)
		}
	}
	check(true)
	if companion {
		writeFile(t, root.Name(), "Content/Models/other.bin", []byte{1, 1, 2, 3})
		check(false)
		writeFile(t, root.Name(), "Content/Models/other.bin", extra)
		check(true)
	}
	raw, err := root.ReadFile(historyPath)
	if err != nil {
		t.Fatal(err)
	}
	var records map[string]fingerprint
	if err := json.Unmarshal(raw, &records); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*productChild){
		func(c *productChild) { c.Product = pfs.ProjectConfigFile },
		func(c *productChild) { c.Variant = "embedded_999" },
	} {
		child := &records[model.Id()].Conversion.Children[0]
		old := *child
		mutate(child)
		if err := writeJSON(root, historyPath, records); err != nil {
			t.Fatal(err)
		}
		check(false)
		*child = old
	}
	writeFile(t, root.Name(), historyPath, raw)
	writeFile(t, root.Name(), model.Path, append(data, 0))
	check(false)
	writeFile(t, root.Name(), model.Path, data)
	check(true)
	writeFile(t, root.Name(), tex.Product, []byte("bad image"))
	check(false)
}

func TestProjectImportMeshes(t *testing.T) {
	for _, ext := range []string{".obj", ".glb", ".gltf", ".fbx"} {
		t.Run(ext, func(t *testing.T) {
			root, src := newMockMeshImportFileSystem(t)
			writeFile(t, root.Name(), pfs.ProjectConfigFile, []byte("{}"))
			cache := New()
			dest := "Content/Models/Ape" + ext
			plan, err := PlanProjectImport(root, path.Join(src, "monkey"+ext), dest)
			if err != nil {
				t.Fatal(err)
			}
			if root.Exists("Content") || root.Exists(pfs.EditorCache) {
				t.Fatal("dry run modified project")
			}
			entries, err := plan.Commit(t.Context(), &cache)
			if err != nil {
				t.Fatal(err)
			}
			primary := entries[0]
			if primary.Path != dest || primary.Config.Mesh == nil || len(primary.Config.Mesh.Submeshes) == 0 {
				t.Fatal(primary)
			}
			raw, err := root.ReadFile(primary.Product)
			if err != nil || !kaiju_mesh.IsGLB(raw) {
				t.Fatal("missing GLB", err)
			}
			fresh := New()
			if err := fresh.Build(root); err != nil {
				t.Fatal(err)
			}
			current, err := fresh.Read(primary.Id())
			if err != nil || current.Path != dest || current.Missing {
				t.Fatal("reopen", current, err)
			}
			if ext == ".obj" {
				stale := CachedContent{Virtual: true, Path: primary.Path, Config: ContentConfig{ID: "stale-image", LinkedId: primary.Id(), Type: "Texture"}}
				fresh.IndexCachedContent(stale)
				again, err := PlanProjectImport(root, primary.Path, "")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := again.Commit(t.Context(), &fresh); err != nil {
					t.Fatal(err)
				}
				if _, err := fresh.Read(stale.Id()); err == nil {
					t.Fatal("reimport kept stale children")
				}
			}
		})
	}
}
func TestProjectImportCompanions(t *testing.T) {
	root, src := newTexturedMeshImportFileSystem(t)
	writeFile(t, root.Name(), pfs.ProjectConfigFile, []byte("{}"))
	c := New()
	var identity string
	for range 2 {
		plan, err := PlanProjectImport(root, path.Join(src, "textured.gltf"), "Content/Models/prop.gltf")
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(plan.Dependencies, []string{"Content/Models/textured.bin", "Content/Models/albedo.png"}) {
			t.Fatal(plan.Dependencies)
		}
		entries, err := plan.Commit(t.Context(), &c)
		if err != nil {
			t.Fatal(err)
		}
		e := entries[0]
		if identity != "" && e.Id() != identity {
			t.Fatal("repeat changed identity")
		}
		identity = e.Id()
		raw, err := root.ReadFile(e.Product)
		if err != nil {
			t.Fatal(err)
		}
		uri := testReadGLBJSON(t, raw)["images"].([]any)[0].(map[string]any)["uri"].(string)
		tex, err := c.Read(uri)
		if err != nil || tex.Path != "Content/Models/albedo.png" {
			t.Fatal(tex, err)
		}
		if _, err := c.Read(e.Config.Mesh.Submeshes[0].Material); err != nil {
			t.Fatal("missing material", err)
		}
		if len(c.List()) != 3 {
			t.Fatal(c.List())
		}
	}
}
func TestProjectImportConflicts(t *testing.T) {
	root, src := newTexturedMeshImportFileSystem(t)
	writeFile(t, root.Name(), pfs.ProjectConfigFile, []byte("{}"))
	c := New()
	plan, err := PlanProjectImport(root, path.Join(src, "textured.gltf"), "Content/Models/prop.gltf")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root.Name(), "Content/Models/prop_mat.material", []byte("user file"))
	if _, err := plan.Commit(t.Context(), &c); err == nil {
		t.Fatal("conflicting generated material accepted")
	}
	raw, _ := root.ReadFile("Content/Models/prop_mat.material")
	if string(raw) != "user file" || root.Exists(plan.Path) || root.Exists("Content/Models/albedo.png") || root.Exists("Content/Models/.kaiju.json") || len(c.List()) > 0 {
		t.Fatal("partial write")
	}
	writeFile(t, root.Name(), "Content/Models/.kaiju.json", []byte(`{"id":"new"}`))
	if _, err := plan.Commit(t.Context(), &c); err == nil || !strings.Contains(err.Error(), "manifest changed") {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := plan.Commit(ctx, &c); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestProjectImportRejectsPaths(t *testing.T) {
	root, dir := newConfigFS(t)
	writeFile(t, dir, "plain.css", []byte(".a {}"))
	for _, s := range []string{"../plain.css", "/plain.css", "c:/plain.css", "a//a.css", "a/../plain.css", "Content/.hidden.css", "Content/file.css:foo.css", "Content/link./file.css", `Content\file.css`} {
		if _, err := PlanProjectImport(root, s, ""); err == nil {
			t.Errorf("accepted %q", s)
		}
		if _, err := PlanProjectImport(root, "plain.css", s); err == nil {
			t.Errorf("accepted destination %q", s)
		}
	}
	for _, uri := range []string{"../private.bin", "%2e%2e/private.bin", "D:/foo.bin", "%5C%5Clocalhost/share.bin", "https://host/file.bin", "file.txt", "/file.bin"} {
		doc := map[string]any{"buffers": []any{map[string]any{}, map[string]any{"uri": uri}}}
		data, err := meshFastEncodeGLB(doc, nil)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, dir, "model.glb", data)
		if _, err := PlanProjectImport(root, "model.glb", ""); err == nil {
			t.Fatal(uri)
		}
	}
	if err := os.Symlink(root.FullPath("plain.css"), root.FullPath("other.css")); err == nil {
		if _, err := PlanProjectImport(root, "other.css", ""); err == nil {
			t.Fatal("linked source accepted")
		}
	}
}
func TestCreateDocumentAt(t *testing.T) {
	root, _ := newConfigFS(t)
	c := New()
	name := "Content/UI/Panel.html"
	cc, err := CreateDocumentAt(root, &c, name, []byte("<div />"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateDocumentAt(root, &c, name, nil); !errors.Is(err, fs.ErrExist) {
		t.Fatal(err)
	}
	if _, err := CreateDocumentAt(root, &c, "Content/UI/../hack.html", nil); err == nil {
		t.Fatal("traversal accepted")
	}
	fresh, err := ReadSources(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := fresh.Read(cc.Id()); err != nil || got.Path != name {
		t.Fatal(got, err)
	}
}
