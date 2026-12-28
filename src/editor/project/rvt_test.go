package project

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	content "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/terrainvt"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestRVTDebugAndRelease(t *testing.T) {
	p := guidProject(t)
	p.ensureBuiltInEntityDataBindings()
	root := p.FileSystem()
	t.Chdir(root.Name())
	for _, dir := range []string{"build", "database/stock", "src"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	p.Settings.EntryPointStage = "test"
	if err := p.Settings.Save(root); err != nil {
		t.Fatal(err)
	}
	cfg := vt.DefaultAsset()
	cfg.UploadsPerFrame = 13
	cfg.WriterMode = vt.WriterGPU
	cfg.Adaptive = true
	cfg.Compression = true
	cfg.AlignBorder()
	data, err := vt.EncodeAsset(cfg)
	if err != nil {
		t.Fatal(err)
	}
	guidAsset(t, p, "RVT", "valley", string(data), "")
	guidAsset(t, p, "RVT", "unused", string(data), "")
	triangles := []terrainvt.Triangle{{P: [3]matrix.Vec3{{-1, 0, -1}, {-1, 0, 1}, {1, 0, -1}}}}
	cache, err := terrainvt.NewRVT(matrix.Vec3{-1, -1, -1}, matrix.Vec3One(), triangles, cfg)
	if err != nil {
		t.Fatal(err)
	}
	bake, err := cache.Bake(2, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"valley", "unused"} {
		if err := content.WriteRVTBake(root, id, bake); err != nil {
			t.Fatal(err)
		}
	}
	volume := stages.EntityDataBinding{RegistraionKey: response.RVTVolumeKey(), Fields: map[string]any{"Asset": "valley", "Minimum": matrix.Vec3{-1, -1, -1}, "Maximum": matrix.Vec3One(), "Enabled": true}}
	s := stages.Stage{Id: "test", Entities: []stages.EntityDescription{{Id: "bounds", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{volume}}}}
	raw, err := json.Marshal(s.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	guidAsset(t, p, "Stage", "test", string(raw), "")
	if err := p.PackageDebug(); err != nil {
		t.Fatal(err)
	}
	debug, err := assets.NewDebugContentDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer debug.Close()
	if err := p.Package(debug); err != nil {
		t.Fatal(err)
	}
	archive, err := assets.NewArchiveDatabase(filepath.Join(root.Name(), "build", "game.dat"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	for _, db := range []assets.Database{debug, archive} {
		raw, err := db.Read(vt.BakeKey("valley"))
		if err != nil || !bytes.Equal(raw, bake) {
			t.Fatalf("%T: missing bake %v", db, err)
		}
		if err := cache.SetBake(raw, nil); err != nil {
			t.Fatal(err)
		}
		if got, err := vt.ReadRVT("valley", db); err != nil || got != cfg {
			t.Fatalf("%T: %+v %v", db, got, err)
		}
	}
	if archive.Exists("unused") || archive.Exists(vt.BakeKey("unused")) {
		t.Fatal("archived unreferenced RVT")
	}
}
