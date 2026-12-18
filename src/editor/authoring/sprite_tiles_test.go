package authoring

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

func TestSpriteTileReslice(t *testing.T) {
	_, e := spriteFixture(t)
	options := SliceOptions{Mode: "grid", Cell: matrix.Vec2i{6, 6}}
	preview, err := e.Preview(options)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Apply(preview); err != nil {
		t.Fatal(err)
	}
	d := e.Document()
	d.Tiles = []v.Tile{{ID: "lantern", Name: "Lantern", Region: d.Regions[0].ID, Pivot: matrix.Vec2{3, 3}, Metadata: map[string]string{"glow": "warm"}}}
	if err = e.Edit(d); err != nil {
		t.Fatal(err)
	}
	options.Trim = true
	preview, err = e.Preview(options)
	if err != nil || len(preview.TileChanges) != 1 || preview.TileChanges[0].ID != "lantern" || preview.TileChanges[0].Removed {
		t.Fatal(preview, err)
	}
	if err = e.Apply(preview); err != nil {
		t.Fatal(err)
	}
	before := e.Document()
	if !reflect.DeepEqual(before.Tiles, d.Tiles) {
		t.Fatal("reslicing changed authored tiles")
	}
	preview, err = e.Preview(SliceOptions{Mode: "single"})
	if err != nil || len(preview.TileChanges) != 1 || !preview.TileChanges[0].Removed {
		t.Fatal(preview, err)
	}
	if err = e.Apply(preview); err == nil || !reflect.DeepEqual(before, e.Document()) {
		t.Fatal("accepted a broken tile reference")
	}
}

func TestSpriteTileReimport(t *testing.T) {
	d, e := spriteFixture(t)
	req := ArtworkRequest{Path: e.Path(), Source: "ground.json"}
	writeSource := func(key string, x int) {
		write(t, d.Files.Name(), req.Source, fmt.Sprintf(`{"frames":{"%s":{"frame":{"x":%d,"y":0,"w":2,"h":2},"duration":80}},"meta":{"image":"Test.png","size":{"w":12,"h":6}}}`, key, x))
	}
	writeSource("brick", 0)
	editor := artApply(t, d, artPreview(t, d, req))
	doc := editor.Document()
	doc.Tiles = []v.Tile{{ID: "wall", Name: "Wall", Region: doc.Regions[0].ID, Offset: matrix.Vec2{2, 4}, Collision: "solid", Metadata: map[string]string{"surface": "rough"}}}
	if err := editor.Edit(doc); err != nil {
		t.Fatal(err)
	}
	if err := editor.Save(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []struct{ key, field string }{{"brick", "tile source changed"}, {"new", "tile region detached"}} {
		writeSource(change.key, 4)
		p := artPreview(t, d, req)
		if !slices.ContainsFunc(p.Changes, func(c ArtworkChange) bool {
			return c.ID == "wall" && c.Action == "Review" && slices.Contains(c.Fields, change.field)
		}) {
			t.Fatal(p.Changes)
		}
		after := artApply(t, d, p).Document()
		if !reflect.DeepEqual(doc.Tiles, after.Tiles) {
			t.Fatal("reimport redirected or replaced tile")
		}
		if r, ok := after.Region(doc.Tiles[0].Region); !ok || r.Source[0] != 4 {
			t.Fatal(r)
		}
	}
}
