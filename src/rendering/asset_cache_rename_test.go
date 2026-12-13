package rendering

import (
	"testing"

	"kaijuengine.com/rendering/textures"
)

func TestRenameKeepsLiveResources(t *testing.T) {
	meshes := NewMeshCache(nil, nil)
	mesh := meshes.AddMesh(NewMesh("old.glb#mesh=Left", testVerts(), []uint32{0, 1}))
	meshes.RenameMesh("old.glb", "next.glb")
	if got, ok := meshes.FindMesh("next.glb#mesh=Left"); !ok || got != mesh || mesh.Key() != "next.glb#mesh=Left" {
		t.Fatal("lost submesh")
	}
	if _, ok := meshes.FindMesh("old.glb#mesh=Left"); ok {
		t.Fatal("old mesh key remains")
	}

	cache := NewTextureCache(nil, nil)
	tex := &Texture{Key: "old.png", Filter: textures.TextureFilterLinear}
	cache.InsertTexture(tex)
	cache.RenameTexture("old.png", "next.png")
	if got, ok := cache.Find("next.png", tex.Filter); !ok || got != tex || tex.Key != "next.png" {
		t.Fatal("lost texture")
	}
	if _, ok := cache.Find("old.png", tex.Filter); ok {
		t.Fatal("old texture key remains")
	}

	materials := NewMaterialCache(nil, nil)
	mat := materials.AddMaterial(&Material{Id: "old.mat", Instances: make(map[MaterialInstanceKey]*Material)})
	instance := mat.CreateInstance([]*Texture{tex})
	materials.RenameMaterial("old.mat", "next.mat")
	if got, ok := materials.FindMaterial("next.mat"); !ok || got != mat || instance.Id != "next.mat" {
		t.Fatal("lost material or instance")
	}
	if _, ok := materials.FindMaterial("old.mat"); ok {
		t.Fatal("old material key remains")
	}
}
