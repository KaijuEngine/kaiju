package project

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/visual2d"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
)

func TestSpriteImportAndArchive(t *testing.T) {
	t.Run("explicit-export", func(t *testing.T) { testSpriteArchive(t, false) })
	t.Run("entry-stage", func(t *testing.T) { testSpriteArchive(t, true) })
}

func testSpriteArchive(t *testing.T, fromStage bool) {
	p := guidProject(t)
	root := p.FileSystem()
	t.Chdir(root.Name())
	for _, dir := range []string{"build", "database/stock", "src"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 16, 8))); err != nil {
		t.Fatal(err)
	}
	guidWrite(t, p, "Content/Art.png", b.String())
	guidWrite(t, p, "Content/Unrelated.png", b.String())
	guidWrite(t, p, "Content/Unused.sprite", "{}")
	if err := p.cacheDatabase.Build(root); err != nil {
		t.Fatal(err)
	}
	art, err := p.cacheDatabase.Resolve("Art.png")
	if err != nil {
		t.Fatal(err)
	}
	doc := visual2d.SpriteDocument{Header: visual2d.Header{Kind: "sprite", Version: 1, ContentID: "characters"},
		Texture: art.Id(), PixelsPerUnit: 8, Regions: []visual2d.Region{{
			ID: "left", Name: "Unrelated.png",
			Frame: visual2d.Frame{Source: matrix.Vec4i{0, 0, 8, 8}, Size: matrix.Vec2i{8, 8}, Pivot: matrix.Vec2{4, 4}},
		}, {
			ID: "right", Name: "Smile",
			Frame: visual2d.Frame{Source: matrix.Vec4i{8, 0, 8, 8}, Size: matrix.Vec2i{8, 8}, Pivot: matrix.Vec2{4, 4}},
		}},
	}
	data, err := doc.RuntimeBytes(matrix.Vec2i{16, 8})
	if err != nil {
		t.Fatal(err)
	}
	const src = "Incoming/Face.sprite"
	guidWrite(t, p, src, `{"version":2}`)
	if _, err := db.PlanProjectImport(root, src, ""); err == nil {
		t.Fatal("accepted invalid sprite")
	}
	guidWrite(t, p, src, "\n"+string(data)+"\n")
	plan, err := db.PlanProjectImport(root, src, "")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := plan.Commit(context.Background(), &p.cacheDatabase)
	if err != nil || len(entries) != 1 || entries[0].Id() != doc.ContentID || entries[0].Config.Type != "Sprite" {
		t.Fatal(err, entries)
	}
	stage := stages.Stage{Id: "entry"}
	if fromStage {
		p.ensureBuiltInEntityDataBindings()
		binding := stages.EntityDataBinding{RegistraionKey: renderer.BindingKey(), Fields: map[string]any{"Sprite": doc.ContentID, "Region": "right"}}
		stage.Entities = []stages.EntityDescription{{Id: "actor", Name: "Actor", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{binding}}}
	} else if err := p.cacheDatabase.Expose(root, doc.ContentID, "Face"); err != nil {
		t.Fatal(err)
	}
	rawStage, err := json.Marshal(stage.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	p.Settings.EntryPointStage = stage.Id
	guidAsset(t, p, "Stage", stage.Id, string(rawStage), "")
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
	for _, reader := range []assets.Database{debug, archive} {
		raw, err := reader.Read(doc.ContentID)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := visual2d.DecodeSprite(raw, doc.ContentID)
		if err != nil || saved.Regions[0] != doc.Regions[0] {
			t.Fatal(saved, err)
		}
		if pixels, err := reader.Read(saved.Texture); err != nil || !bytes.Equal(pixels, b.Bytes()) {
			t.Fatalf("%T missing image dependency: %v", reader, err)
		}
	}
	if archive.Exists("Unrelated.png") || archive.Exists("Unused.sprite") {
		t.Fatal("non-dependencies leaked into archive")
	}
	if fromStage {
		raw, err := archive.Read(stage.Id)
		if err != nil {
			t.Fatal(err)
		}
		var decoded stages.Stage
		if err := pod.NewDecoder(bytes.NewReader(raw)).Decode(&decoded); err != nil {
			t.Fatal(err)
		}
		if len(decoded.Entities) != 1 || len(decoded.Entities[0].RawDataBinding) != 1 {
			t.Fatal("expected one packaged sprite binding", decoded)
		}
		value := decoded.Entities[0].RawDataBinding[0]
		binding, ok := value.(renderer.SpriteRendererEntityData)
		if !ok || string(binding.Sprite) != doc.ContentID || binding.Region != "right" {
			t.Fatalf("unexpected packaged component %T %+v", value, value)
		}
		sheet, err := binding.Source(archive.Read)
		if err != nil {
			t.Fatal(err)
		}
		rawImage, err := archive.Read(sheet.Texture)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(rawImage))
		if err != nil {
			t.Fatal(err)
		}
		q, err := binding.Quad(sheet, matrix.Vec2i{int32(cfg.Width), int32(cfg.Height)})
		if err != nil || q.UVs != (matrix.Vec4{.5, 0, .5, 1}) || q.Size != (matrix.Vec2{1, 1}) {
			t.Fatalf("incorrect packaged right-hand sprite: %+v %v", q, err)
		}
	}
	if raw, err := archive.Read("Face.sprite"); err != nil || !bytes.Equal(raw, data) {
		t.Fatal(err, string(raw))
	}
	if fromStage {
		guidWrite(t, p, entries[0].Path, strings.Replace(string(data), `"right"`, `"other"`, 1))
		if err := p.Package(debug); err == nil || !strings.Contains(err.Error(), `missing region "right"`) {
			t.Fatal("packaged stale region binding", err)
		}
	}
	guidWrite(t, p, entries[0].Path, strings.Replace(string(data), art.Id(), "missing", 1))
	if err := p.Package(debug); err == nil || !strings.Contains(err.Error(), "missing sprite texture") {
		t.Fatal("packaged unresolved texture", err)
	}
	guidWrite(t, p, entries[0].Path, strings.Replace(string(data), "[0,0,8,8]", "[16,0,8,8]", 1))
	if err := p.Package(debug); err == nil || !strings.Contains(err.Error(), "region") {
		t.Fatal("packaged region outside texture", err)
	}
}
