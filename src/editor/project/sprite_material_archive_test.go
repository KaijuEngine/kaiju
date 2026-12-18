package project

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/visual2d"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

func TestSpriteMaterialArchive(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	include, err := filepath.Abs("../editor_embedded_content/editor_content/renderer/src")
	must(err)
	p := guidProject(t)
	t.Chdir(p.FileSystem().Name())
	p.ensureBuiltInEntityDataBindings()
	for _, dir := range []string{"build", "database/stock", "src"} {
		must(p.FileSystem().MkdirAll(dir, 0755))
	}
	var buf bytes.Buffer
	must(png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 4, 4))))
	guidAsset(t, p, "Texture", "sheet", buf.String(), "")
	doc := visual2d.SpriteDocument{Header: visual2d.Header{ContentID: "art", Version: 1, Kind: "sprite"}, Texture: "sheet", PixelsPerUnit: 4,
		Regions: []visual2d.Region{
			{ID: "r", Name: "Left", Frame: visual2d.Frame{Source: matrix.Vec4i{0, 0, 2, 4}, Size: matrix.Vec2i{2, 4}}},
			{ID: "s", Name: "Right", Frame: visual2d.Frame{Source: matrix.Vec4i{2, 0, 2, 4}, Size: matrix.Vec2i{2, 4}}},
		},
		Layers: []visual2d.SpriteLayer{{ID: "face", Region: "r", Name: "Face", Tint: matrix.ColorWhite(), Opacity: 1, Visible: true}},
		Tiles:  []visual2d.Tile{{ID: "stone", Name: "Stone", Region: "s"}},
	}
	raw, err := doc.RuntimeBytes(matrix.Vec2i{4, 4})
	must(err)
	guidAsset(t, p, "Sprite", "art", string(raw), "")
	for _, id := range []string{"wipe", "palette"} {
		s, err := ms.FromPreset("sprite-" + id)
		must(err)
		ms.Parameter(&s.Doc, "baseMap").Asset = "sheet"
		m, err := materialbuild.Build(t.Context(), s.Doc, materialbuild.Options{ID: id, Blend: s.Blend, Picking: true, IncludeDir: include})
		must(err)
		m.Program.Surface.Shader.Responses = s.Responses
		raw, err := json.Marshal(struct {
			rendering.MaterialData
			Studio ms.State
		}{m, s})
		must(err)
		guidAsset(t, p, "Material", id, string(raw), "")
	}
	type binding = stages.EntityDataBinding
	sprite := binding{RegistraionKey: renderer.BindingKey(), Fields: map[string]any{"Sprite": "art", "Material": "wipe", "MaterialParameters": `{"$parts":{"face":{"progress":0.75}}}`}}
	tile := binding{RegistraionKey: grid.LayerBindingKey(), Fields: map[string]any{"Tileset": "art", "Material": "palette", "MaterialResponses": `{"$parts":{"stone":{"fade":0.25}}}`}}
	stage := stages.Stage{Id: "scene", Entities: []stages.EntityDescription{
		{Id: "actor", DataBinding: []binding{sprite}},
		{Id: "board", DataBinding: []binding{{RegistraionKey: grid.GridBindingKey(), Fields: map[string]any{}}}, Children: []stages.EntityDescription{{Id: "floor", DataBinding: []binding{tile}}}},
	}}
	stageData := func() string { data, err := json.Marshal(stage.ToMinimized()); must(err); return string(data) }
	p.Settings.EntryPointStage = stage.Id
	source := guidAsset(t, p, "Stage", stage.Id, stageData(), "")
	must(p.PackageDebug())
	debug, err := assets.NewDebugContentDatabase()
	must(err)
	defer debug.Close()
	must(p.Package(debug))
	archive, err := assets.NewArchiveDatabase(filepath.Join(p.FileSystem().Name(), "build", "game.dat"), nil)
	must(err)
	defer archive.Close()
	raw, err = archive.Read("scene")
	must(err)
	packed, err := stages.ArchiveDeserializer(raw)
	must(err)
	actor := packed.Entities[0].RawDataBinding[0].(renderer.SpriteRendererEntityData)
	floor := packed.Entities[1].Children[0].RawDataBinding[0].(grid.LayerEntityData)
	if actor.Material != "wipe" || floor.Material != "palette" || actor.MaterialParameters != sprite.Fields["MaterialParameters"] || floor.MaterialResponses != tile.Fields["MaterialResponses"] {
		t.Fatal("lost material overrides", actor, floor)
	}
	for _, id := range []string{"wipe", "palette"} {
		raw, err := archive.Read(id)
		must(err)
		var m rendering.MaterialData
		must(json.Unmarshal(raw, &m))
		must(m.ValidateProgram())
		if m.ShaderPipeline != "sprite_ordered.shaderpipeline" || len(m.Program.Surface.Shader.Responses) != 1 {
			t.Fatal("missing ordered sprite program or response", id)
		}
	}
	tile.Fields["MaterialResponses"] = `{"$parts":{"stone":{"unavailable":0.25}}}`
	guidWrite(t, p, source, stageData())
	if err := p.Package(debug); err == nil || !strings.Contains(err.Error(), "unknown material response") {
		t.Fatal("accepted stale response", err)
	}
}
