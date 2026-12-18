package project

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
)

func TestTilemapStageArchive(t *testing.T) {
	p := guidProject(t)
	fs := p.FileSystem()
	t.Chdir(fs.Name())
	for _, dir := range []string{"build", "database/stock", "src"} {
		if err := fs.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	guidWrite(t, p, "Content/Tiles.png", b.String())
	if err := p.cacheDatabase.Build(fs); err != nil {
		t.Fatal(err)
	}
	art, err := p.cacheDatabase.Resolve("Tiles.png")
	if err != nil {
		t.Fatal(err)
	}
	doc := visual2d.SpriteDocument{Header: visual2d.Header{ContentID: "tileset", Kind: "sprite", Version: 1}, Texture: art.Id(), PixelsPerUnit: 8,
		Regions: []visual2d.Region{{ID: "r", Name: "First", Frame: visual2d.Frame{Source: matrix.Vec4i{0, 0, 8, 8}, Size: matrix.Vec2i{8, 8}}}},
		Tiles:   []visual2d.Tile{{ID: "grass", Name: "Grass", Region: "r", AllowFlipX: true, Pivot: matrix.Vec2{4, 4}}}}
	body, err := doc.RuntimeBytes(matrix.Vec2i{8, 8})
	if err != nil {
		t.Fatal(err)
	}
	guidAsset(t, p, "Sprite", doc.ContentID, string(body), "")
	p.ensureBuiltInEntityDataBindings()
	cells := `[{"x":-42,"y":0,"tile":"grass","flipX":true}]`
	layer := stages.EntityDescription{Id: "layer", Name: "Layer", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{{RegistraionKey: grid.LayerBindingKey(), Fields: map[string]any{"Tileset": doc.ContentID, "Cells": cells, "Order": -3, "Visible": true, "Locked": true}}}}
	parent := stages.EntityDescription{Id: "grid", Name: "Grid", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{{RegistraionKey: grid.GridBindingKey(), Fields: map[string]any{"CellSize": matrix.Vec2{2, 1}, "Origin": matrix.Vec2{-3, 2}}}}, Children: []stages.EntityDescription{layer}}
	stage := stages.Stage{Id: "entry", Entities: []stages.EntityDescription{parent}}
	body, err = json.Marshal(stage.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	p.Settings.EntryPointStage = stage.Id
	guidAsset(t, p, "Stage", stage.Id, string(body), "")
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
	archive, err := assets.NewArchiveDatabase(filepath.Join(fs.Name(), "build", "game.dat"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	data, err := archive.Read(stage.Id)
	if err != nil {
		t.Fatal(err)
	}
	var saved stages.Stage
	if err := pod.NewDecoder(bytes.NewReader(data)).Decode(&saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Entities) != 1 || len(saved.Entities[0].Children) != 1 || len(saved.Entities[0].RawDataBinding) != 1 || len(saved.Entities[0].Children[0].RawDataBinding) != 1 {
		t.Fatal("lost hierarchy or bindings")
	}
	g, ok := saved.Entities[0].RawDataBinding[0].(grid.GridEntityData)
	if !ok || g.CellSize != (matrix.Vec2{2, 1}) || g.Origin != (matrix.Vec2{-3, 2}) {
		t.Fatal(g)
	}
	d, ok := saved.Entities[0].Children[0].RawDataBinding[0].(grid.LayerEntityData)
	if !ok || !d.Visible || !d.Locked || d.Order != -3 || d.Cells != cells {
		t.Fatal(d)
	}
	palette, got, err := d.Resolve(archive.Read)
	if err != nil {
		t.Fatal(err)
	}
	if !archive.Exists(palette.Texture) || !got[tilemap.Coord{X: -42}].FlipX {
		t.Fatal(got, palette.Texture)
	}
	for _, tc := range []struct {
		root stages.EntityDescription
		want string
	}{
		{layer, "requires a grid parent"},
		{parent, "unknown tile"},
	} {
		layer.DataBinding[0].Fields["Cells"] = `[{"tile":"stale"}]`
		stage.Entities[0] = tc.root
		raw, err := json.Marshal(stage.ToMinimized())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := bindingsByID(p.entityData).stageArchiveSerializer(archive, raw); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("wanted %q, got %v", tc.want, err)
		}
	}
}
