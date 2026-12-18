package stage_workspace

import (
	"maps"
	"slices"
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
)

func paintTestLayer(t *testing.T) (*editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
	t.Helper()
	e := &editor_stage_manager.StageEntity{}
	e.Entity.Init(nil)
	g := codegen.GeneratedTypeFromValue(grid.LayerBindingKey(), grid.LayerEntityData{})
	entry := new(entity_data_binding.EntityDataEntry).ReadEntityDataBindingType(g)
	e.AttachDataBinding(entry)
	return e, entry
}

func TestPaintTileLayerInspectorAndLocks(t *testing.T) {
	e, b := paintTestLayer(t)
	choices := componentChoices([]codegen.GeneratedType{b.Gen, codegen.GeneratedTypeFromValue(grid.GridBindingKey(), grid.GridEntityData{})})
	if choices[0].label != "Grid" || choices[1].label != "Tile Layer" {
		t.Fatal(choices)
	}
	hidden := false
	for _, f := range b.Fields {
		if f.Name == "Cells" {
			hidden = f.Schema.Hidden
		}
	}
	if !hidden {
		t.Fatal("raw cell array exposed in Details")
	}
	parent := &editor_stage_manager.StageEntity{}
	parent.Entity.Init(nil)
	e.Parent = &parent.Entity
	layer, ok := data_binding_renderer.TileLayer(e)
	if !ok || !tileEditable(e, layer) {
		t.Fatalf("default layer should be editable: %+v", layer)
	}
	parent.Lock()
	if tileEditable(e, layer) {
		t.Fatal("editing a layer under a locked Grid")
	}
	parent.Unlock()
	e.Lock()
	if tileEditable(e, layer) {
		t.Fatal("editing a locked Stage entity")
	}
	e.Unlock()
	layer.Locked = true
	if tileEditable(e, layer) {
		t.Fatal("editing a locked layer")
	}
	layer.Locked, layer.Visible = false, false
	if tileEditable(e, layer) {
		t.Fatal("editing a hidden layer")
	}
}

func TestTileGestureHistoryAcrossChunks(t *testing.T) {
	e, b := paintTestLayer(t)
	before := tilemap.Cells{{}: {Tile: "old", FlipX: true}}
	doc := visual2d.SpriteDocument{Tiles: []visual2d.Tile{{ID: "new", AllowRotate: true}, {ID: "old", AllowFlipX: true}}}
	state := tileState{brush: authoring.TileEdit{Tool: "brush", Rotation: 90, Stamp: []tilemap.Cell{{Tile: "new"}}}}
	edit := state.begin(tilemap.Coord{X: -33})
	extendTilePath(&edit, tilemap.Coord{X: -33})
	extendTilePath(&edit, tilemap.Coord{X: 33})
	if len(edit.Path) != 2 || len(state.brush.Path) != 0 {
		t.Fatalf("unexpected path %+v", edit)
	}
	h := tileHistory{e: e, binding: b}
	raw, err := h.store(before)
	if err != nil {
		t.Fatal(err)
	}
	// Cancelling uses the still-empty memento. No partial cells are committed.
	h.Undo()
	h.Delete()
	if raw != b.FieldValueByName("Cells") {
		t.Fatal("cancel changed the binding")
	}
	cells := maps.Clone(before)
	changes, err := authoring.PaintTiles(cells, doc, edit)
	if err != nil || len(changes) != 67 {
		t.Fatalf("missed cells on fast drag: %d %v", len(changes), err)
	}
	h.changes = changes
	// Later changes outside of this gesture should survive stepping history.
	extra := tilemap.Cell{Y: 90, Tile: "old"}
	cells[extra.Coord()] = extra
	before[extra.Coord()] = extra
	if _, err = h.store(cells); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		run  func()
		want tilemap.Cells
	}{{h.Undo, before}, {h.Redo, cells}} {
		step.run()
		got, err := tilemap.Decode(b.FieldValueByName("Cells").(string))
		if err != nil || !maps.Equal(got, step.want) {
			t.Fatalf("stroke did not round trip: %+v %v", got, err)
		}
	}
}

func TestTileGhostPreviewMatchesStroke(t *testing.T) {
	p := tilePainter{doc: visual2d.SpriteDocument{Tiles: []visual2d.Tile{{ID: "a", AllowRotate: true}}}}
	p.state.brush = authoring.TileEdit{Tool: "brush", Rotation: 90, Stamp: []tilemap.Cell{{Tile: "a"}, {X: 1, Tile: "a"}}}
	p.gesture = &tileGesture{edit: p.state.begin(tilemap.Coord{X: -1})}
	ghost := p.previewCells(tilemap.Coord{X: 33})
	if len(ghost) != 70 || ghost[tilemap.Coord{X: 32, Y: -1}].Rotation != 90 || len(p.gesture.edit.Path) != 1 || len(p.cells) != 0 {
		t.Fatal("preview should include rotated stamp across chunk boundary and leave gesture untouched")
	}
	if got := p.previewCells(tilemap.Coord{X: 40000}); len(got) != 2 {
		t.Fatal("oversized path should preview the tip only")
	}
	p.state.brush = authoring.TileEdit{Tool: "rectangle", Stamp: []tilemap.Cell{{Tile: "a"}}}
	p.gesture = &tileGesture{edit: p.state.begin(tilemap.Coord{X: 4, Y: -3})}
	if got := p.previewCells(tilemap.Coord{}); len(got) != 20 {
		t.Fatal("rectangle missing cells")
	}
	p.state.followMove(authoring.TileEdit{From: tilemap.Coord{X: 4, Y: 3}, To: tilemap.Coord{X: 2, Y: 2}, Rotation: 90, Path: []tilemap.Coord{{X: 10, Y: 5}}})
	if p.state.from != (tilemap.Coord{X: 10, Y: 3}) || p.state.to != (tilemap.Coord{X: 11, Y: 5}) {
		t.Fatal(p.state)
	}
}

func TestTileGestureBoundsTransformsAndTargets(t *testing.T) {
	state := tileState{selected: true, from: tilemap.Coord{X: 2, Y: 8}, to: tilemap.Coord{X: 1, Y: 2}}
	a, b := tilemap.Coord{X: 4, Y: 7}, tilemap.Coord{X: 7, Y: 8}
	for _, tool := range []string{"select", "rectangle", "move", "duplicate", "paste", "fill", "erase"} {
		state.brush.Tool = tool
		edit := state.begin(a)
		extendTilePath(&edit, b)
		switch tool {
		case "select", "rectangle":
			if edit.From != a || edit.To != b || len(edit.Path) != 0 {
				t.Fatal(edit)
			}
		case "erase":
			if !slices.Equal(edit.Path, []tilemap.Coord{a, b}) {
				t.Fatal(edit)
			}
		default:
			if !slices.Equal(edit.Path, []tilemap.Coord{b}) {
				t.Fatal(edit)
			}
			if tool != "paste" && (edit.From != state.from || edit.To != state.to) {
				t.Fatal(edit)
			}
		}
	}
	doc := visual2d.SpriteDocument{Tiles: []visual2d.Tile{{ID: "a", AllowRotate: true, AllowFlipX: true}, {ID: "b", AllowFlipX: true}}}
	brush := authoring.TileEdit{Stamp: []tilemap.Cell{{Tile: "a"}, {X: 1, Tile: "b"}}, FlipX: true}
	if !validStamp(doc, brush) {
		t.Fatal("allowed stamp")
	}
	brush.Rotation = 90
	if validStamp(doc, brush) {
		t.Fatal("tile b disallows rotation")
	}
	doc.Tiles = doc.Tiles[:1]
	brush.Rotation = 0
	if validStamp(doc, brush) {
		t.Fatal("deleted tile remained paintable")
	}
}
