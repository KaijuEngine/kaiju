package content_database

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/virtual_geometry/fixture"
)

func TestMeshTerrainAssets(t *testing.T) {
	root, _ := newConfigFS(t)
	cache := New()
	var sections []km.KaijuMesh
	for i := range 2 {
		vertices, indices := fixture.Arch(16, i)
		sections = append(sections, km.KaijuMesh{Name: "Terrain", Key: "Terrain", Verts: vertices, Indexes: indices,
			Node: km.KaijuMeshNode{Name: "Terrain", Scale: matrix.Vec3One()}})
	}
	sections = append(sections, sections[0])
	if _, err := TerrainAssets(root, &cache, sections, false); err == nil || root.FolderExists("Content/MeshTerrain") {
		t.Fatal("placement should require compiled assets without writing")
	}
	ids, err := TerrainAssets(root, &cache, sections, true)
	if err != nil {
		t.Fatal(err)
	}
	if ids[0] == ids[1] || ids[0] != ids[2] || len(cache.List()) != 2 {
		t.Fatal("expected exactly two assets", ids)
	}
	for _, cc := range cache.List() {
		data, err := root.ReadFile(cc.Product)
		if err != nil {
			t.Fatal(err)
		}
		mesh, err := km.Deserialize(data)
		if err != nil || mesh.VirtualizedGeometry == nil || cc.VirtualizedGeometryMode() != "Enabled" {
			t.Fatal("missing cooked geometry", cc.Path, err)
		}
	}
	fresh, err := ReadSources(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := TerrainAssets(root, fresh, sections, false); err != nil || !slices.Equal(got, ids) {
		t.Fatal("fresh read failed", got, err)
	}
	sections[1].Verts[0].Position[0] += 0.1
	updated, err := TerrainAssets(root, &cache, sections, true)
	if err != nil || updated[0] != ids[0] || updated[1] == ids[1] || len(cache.List()) != 3 {
		t.Fatal("expected reuse and retained undo asset", updated, err)
	}
	reopened := New()
	if err := reopened.Build(root); err != nil {
		t.Fatal(err)
	}
	if len(reopened.List()) != 3 {
		t.Fatal("rebuild should not generate material assets")
	}
	section, err := reopened.Read(updated[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(section.Path, []byte("user edit"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := TerrainAssets(root, &reopened, sections, true); err == nil {
		t.Fatal("overwrote a modified terrain source")
	}
	if raw, err := root.ReadFile(section.Path); err != nil || string(raw) != "user edit" {
		t.Fatal("lost modified source", err)
	}
}
