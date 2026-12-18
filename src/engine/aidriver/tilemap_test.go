package aidriver

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
)

func TestTileInspectionEmptyLayer(t *testing.T) {
	doc := visual2d.SpriteDocument{Header: visual2d.Header{Kind: "sprite", Version: 1, ContentID: "sheet"}, Texture: "atlas", PixelsPerUnit: 1,
		Regions: []visual2d.Region{{ID: "image", Name: "Image", Frame: visual2d.Frame{Source: matrix.Vec4i{0, 0, 1, 1}, Size: matrix.Vec2i{1, 1}}}},
		Tiles:   []visual2d.Tile{{ID: "grass", Name: "Grass", Region: "image"}}}
	data, err := doc.RuntimeBytes(matrix.Vec2i{1, 1})
	if err != nil {
		t.Fatal(err)
	}
	h := engine.NewHost("tiles", nil, assets.NewMockDB(map[string][]byte{"sheet": data}))
	parent, e := h.NewEntity(), h.NewEntity()
	h.SetEntityId(parent, "root")
	e.SetParent(parent)
	parent.Transform.SetPosition(matrix.Vec3{10, 5, 1})
	e.Transform.SetPosition(matrix.Vec3{0, 2, 0})
	grid.GridEntityData{CellSize: matrix.Vec2{3, 2}}.Init(parent, h)
	grid.LayerEntityData{Tileset: "sheet", Locked: true}.Init(e, h)
	l := grid.LayerFor(e)
	if l == nil {
		t.Fatal("unregistered tile layer")
	}
	info := tileInfo(e, l, &tilemap.Coord{X: -1, Y: -33})
	if info["occupied"] != false || info["cell"] != nil || info["chunk"] != (tilemap.Coord{X: -1, Y: -2}) || info["center"] != (matrix.Vec3{8.5, -58, 1}) {
		t.Fatal(info)
	}
	info = tileInfo(e, l, nil)
	if info["grid"] != parent.Id() || info["count"] != 0 || info["visible"] != false || info["locked"] != true || info["localMin"] != nil {
		t.Fatal(info)
	}
}
