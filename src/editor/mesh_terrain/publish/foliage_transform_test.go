// Copyright (c) 2015-present Brent Farris. MIT License.
package publish

import (
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

func TestTerrainFoliageTransformPublish(t *testing.T) {
	d := openProject(t, newProject(t))
	m, err := mt.Grid(2, 2, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	s, err := mt.New("Pines", m)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.Foliage = []mt.Foliage{{Mesh: "plane", Name: "Pine", Offset: .25}}
	if err = s.EditFoliage(0, mt.FoliageEdit{Action: "single"}); err != nil {
		t.Fatal(err)
	}
	p := s.Placements[0]
	ids := []uint64{p.Candidate}
	edit := mt.FoliageEdit{Action: "transform", Candidates: ids, Rotation: &matrix.Vec3{10, 30, 2}, Scale: &matrix.Vec3{1, 2, 1}, Offset: &matrix.Vec3{.5, 1, 0}}
	if err = s.EditFoliage(0, edit); err != nil {
		t.Fatal(err)
	}
	if result, err := Publish(d, &s.Doc); err != nil || result.Foliage != 1 {
		t.Fatal(result, err)
	}
	placed := d.Stage.Entities[0].Children[1]
	if placed.Position != p.Position.Add(*edit.Offset) || placed.Scale != *edit.Scale || placed.Rotation != *edit.Rotation {
		t.Fatal(placed)
	}
	if err = s.EditFoliage(0, mt.FoliageEdit{Action: "resetTransform", Candidates: ids}); err != nil {
		t.Fatal(err)
	}
	if _, err = Place(d, &s.Doc); err != nil {
		t.Fatal(err)
	}
	restored := d.Stage.Entities[0].Children[1]
	if restored.Id != placed.Id || restored.Position != p.Position || restored.Scale != p.Scale || restored.Rotation != p.Rotation {
		t.Fatal(restored)
	}
}
