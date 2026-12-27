package automation

import (
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type productionModelDB struct {
	*assets.MockDatabase
	reads int
}

func (db *productionModelDB) Read(key string) ([]byte, error) {
	if key == "parts" {
		db.reads++
	}
	return db.MockDatabase.Read(key)
}

func TestProductionModelSnapshot(t *testing.T) {
	db := &productionModelDB{MockDatabase: assets.NewMockDB(map[string][]byte{})}
	load := func(request productionRequest) (*engine.Host, error) {
		t.Helper()
		db.reads = 0
		host := engine.NewHost("production stage", nil, db)
		*host.MeshCache() = rendering.NewMeshCache(nil, db)
		*host.MaterialCache() = rendering.NewMaterialCache(nil, db)
		host.MaterialCache().AddMaterial(&rendering.Material{
			Id: "paint", Shader: rendering.NewShader(rendering.ShaderDataCompiled{Name: "basic"}),
			Textures: []*rendering.Texture{{Key: "solid"}},
		})
		_, _, err := request.loadStage(host, host.PrimaryCamera().(*cameras.StandardCamera))
		if db.reads != 1 {
			t.Fatalf("model reads = %d, want one per snapshot", db.reads)
		}
		return host, err
	}
	part := func(key string, size matrix.Float) kaiju_mesh.KaijuMesh {
		return kaiju_mesh.KaijuMesh{
			Key: key, Name: key,
			Verts: []rendering.Vertex{
				{Position: matrix.Vec3Zero()},
				{Position: matrix.Vec3{size, 0, 0}},
				{Position: matrix.Vec3Up()},
			},
			Indexes: []uint32{0, 1, 2},
		}
	}
	root := stages.EntityDescription{Name: "Frame", Mesh: kaiju_mesh.MeshRefString("parts", "base"), Material: "paint", Scale: matrix.Vec3One()}
	panel := stages.EntityDescription{Name: "Panel", Mesh: kaiju_mesh.MeshRefString("parts", "panel"), Material: "paint", Scale: matrix.Vec3One()}
	root.Children = []stages.EntityDescription{panel}
	request := productionRequest{Stage: stages.Stage{Entities: []stages.EntityDescription{root}}}
	model := kaiju_mesh.KaijuMeshSet{Meshes: []kaiju_mesh.KaijuMesh{part("base", 1), part("panel", 2)}}
	save := func() {
		t.Helper()
		data, err := model.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		db.AddFile("parts", data)
	}
	for _, width := range []matrix.Float{2, 5} {
		model.Meshes[1] = part("panel", width)
		save()
		host, err := load(request)
		if err != nil {
			t.Fatal(err)
		}
		mesh, ok := host.MeshCache().FindMesh(panel.Mesh)
		if !ok || mesh.Bounds().Extent[0]*2 != width {
			t.Fatalf("expected panel width %v after loading snapshot", width)
		}
	}
	model.Meshes = model.Meshes[:1]
	save()
	if _, err := load(request); err == nil || !strings.Contains(err.Error(), "Panel:") || !strings.Contains(err.Error(), "panel") {
		t.Fatalf("removed part should identify the entity and mesh key, got %v", err)
	}
	db.RemoveFile("parts")
	if _, err := load(request); err == nil || !strings.Contains(err.Error(), "Frame:") {
		t.Fatalf("missing asset should identify the first affected entity, got %v", err)
	}
}
