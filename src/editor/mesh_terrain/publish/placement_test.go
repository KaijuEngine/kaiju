// Copyright (c) 2015-present Brent Farris. MIT License.
package publish

import (
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/editor/authoring"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestDropTerrainAtPivot(t *testing.T) {
	d := openProject(t, newProject(t))
	rvt, err := d.SaveRVT(t.Context(), authoring.RVTSource{Path: "Content/Basin.rvt", Settings: vt.DefaultAsset()})
	if err != nil {
		t.Fatal(err)
	}
	m, err := mt.Grid(8, 8, 32, 32)
	if err != nil {
		t.Fatal(err)
	}
	m.Pivot = matrix.Vec3{2, 1, 3}
	s, err := mt.New("Basin", m)
	if err != nil {
		t.Fatal(err)
	}
	op := mt.DefaultOperation("water")
	op.Points = []matrix.Vec3{{-4, 0, 0}, {4, 0, 0}}
	if err := s.Apply(op); err != nil {
		t.Fatal(err)
	}
	s.Doc.Foliage = []mt.Foliage{{Mesh: "plane", Name: "Pine"}}
	if err := s.EditFoliage(0, mt.FoliageEdit{Action: "single", Center: matrix.Vec3{2, 0, 1}}); err != nil {
		t.Fatal(err)
	}
	s.Doc.Collision = true
	s.Doc.GridSize = 4
	s.Doc.HLODCellSize, s.Doc.HLODDistance, s.Doc.HLODEdgeLength = 4, 20, .45
	s.Doc.HLODLevels = []mt.HLODLevel{{CellSize: 8, Distance: 40, EdgeLength: .7}}
	s.Doc.RuntimeVirtualTexture = rvt["id"].(string)
	hit := matrix.Vec3{90, 12, 40}
	first, err := PublishAt(d, &s.Doc, hit)
	if err != nil {
		t.Fatal(err)
	}
	if first.Root != RootID(s.Doc.ID) || first.Sections != 4 || len(first.HLODAssets) != 5 || first.Foliage != 1 || len(first.WaterAssets) != 1 {
		t.Fatalf("incomplete placement %+v", first)
	}
	if len(d.Stage.Entities) != 2 {
		t.Fatal("expected a terrain and a fitted RVT volume")
	}
	volume := d.Stage.Entities[1]
	bounds := volume.DataBinding[0].Fields
	if bounds["Minimum"].(matrix.Vec3)[0] < 80 || bounds["Maximum"].(matrix.Vec3)[0] > 100 {
		t.Fatalf("RVT bounds do not follow the drop: %+v", bounds)
	}
	nextHit := matrix.Vec3{-90, 0, 0}
	second, err := PlaceAt(d, &s.Doc, nextHit)
	if err != nil {
		t.Fatal(err)
	}
	if second.Root == first.Root || !slices.Equal(first.HLODAssets, second.HLODAssets) || !slices.Equal(first.Assets, second.Assets) ||
		len(d.Stage.Entities) != 3 || !reflect.DeepEqual(d.Stage.Entities[1], volume) {
		t.Fatal("second drop did not reuse assets and preserve the shared volume")
	}
	for i, root := range []entity{d.Stage.Entities[0], d.Stage.Entities[2]} {
		point := []matrix.Vec3{hit, nextHit}[i]
		if root.Position != point.Subtract(m.Pivot) || len(root.Children) != first.Sections+2 {
			t.Fatalf("misplaced terrain %s at %v", root.Id, root.Position)
		}
		for _, section := range root.Children[:first.Sections] {
			if !generatedChild(root.Id+"/", section.Id) || !generatedCollider(section) || !generatedSpatial(section) || root.Position.Add(section.Position) != point {
				t.Fatalf("incorrect mesh, collider or HLOD placement %s", section.Id)
			}
		}
		water, tree := root.Children[first.Sections], root.Children[first.Sections+1]
		if water.Mesh != first.WaterAssets[0] || water.Position != matrix.Vec3Zero() || tree.Position != s.Placements[0].Position {
			t.Fatal("water and foliage must use the same authored coordinates as the sections")
		}
	}
	// A new projection assigned later must fit both placements while
	// leaving the original shared projection untouched.
	extra, err := d.SaveRVT(t.Context(), authoring.RVTSource{Path: "Content/Rock.rvt", Settings: vt.DefaultAsset()})
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.AdditionalVirtualTextures[0] = extra["id"].(string)
	if _, err := Publish(d, &s.Doc); err != nil {
		t.Fatal(err)
	}
	if len(d.Stage.Entities) != 4 || !reflect.DeepEqual(d.Stage.Entities[1], volume) {
		t.Fatal("republish changed the shared RVT or duplicated the terrain")
	}
	bounds = d.Stage.Entities[3].DataBinding[0].Fields
	if bounds["Minimum"].(matrix.Vec3)[0] > nextHit[0] || bounds["Maximum"].(matrix.Vec3)[0] < hit[0] {
		t.Fatalf("new RVT does not cover both placements: %+v", bounds)
	}
}

func TestRepublishLinkedTerrainDrops(t *testing.T) {
	project := newProject(t)
	d := openProject(t, project)
	m, err := mt.Grid(2, 2, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	s, err := mt.New("Hills", m)
	if err != nil {
		t.Fatal(err)
	}
	saveTerrain(t, d, s)
	hit := matrix.Vec3{4, 0, 8}
	for _, p := range []matrix.Vec3{{matrix.NaN()}, {0, matrix.Inf(-1)}} {
		if _, err := PublishAt(d, &s.Doc, p); err == nil || len(d.Stage.Entities) != 0 {
			t.Fatal("accepted non-finite point")
		}
	}
	if _, err := PlaceAt(d, &s.Doc, hit); err == nil || len(d.Stage.Entities) != 0 {
		t.Fatal("accepted missing compiled assets or mutated Stage on failure")
	}
	first, err := PublishAt(d, &s.Doc, hit)
	if err != nil {
		t.Fatal(err)
	}
	d.Stage.Entities[0].Locked = true
	before := d.Clone()
	second, err := PublishAt(d, &s.Doc, hit)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Stage.Entities) != 2 || !reflect.DeepEqual(before.Stage.Entities[0], d.Stage.Entities[0]) ||
		first.Root == second.Root || !IsRootID(first.Root, second.Root) || IsRootID(first.Root, second.Root+"/section/0") || IsRootID(first.Root, first.Root+"-instance-custom") {
		t.Fatal("repeat drop must leave previous placement untouched and create independent IDs")
	}
	d.Stage.Entities[0].Locked = false
	copyRoot := d.Stage.Entities[1]
	copyRoot.Name = "Moved hills"
	copyRoot.Position = matrix.Vec3{12, 0, -30}
	copyRoot.Rotation = matrix.Vec3{0, 30, 0}
	copyRoot.Scale = matrix.Vec3{2, 1, 2}
	copyRoot.Children[0].Name = "Custom section"
	copyRoot.Children[0].Position = matrix.Vec3{1, 2, 3}
	d.Stage.Entities[1] = entity{Id: "group", Name: "Group", Scale: matrix.Vec3One(), Children: []entity{copyRoot}}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	d = openProject(t, project)
	if !slices.Equal(LinkedRoots(d, s.Doc.ID), []string{first.Root, second.Root}) {
		t.Fatal("lost placement links on reload")
	}
	d.Stage.Entities[1].Children[0].Children[0].Locked = true
	before = d.Clone()
	s.Doc.Base.Positions[0][1] = 1
	if _, err := Publish(d, &s.Doc); err == nil || !reflect.DeepEqual(before.Stage, d.Stage) {
		t.Fatal("republish must be atomic when a linked section is locked")
	}
	d.Stage.Entities[1].Children[0].Children[0].Locked = false
	updated, err := Publish(d, &s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	original, moved := d.Stage.Entities[0], d.Stage.Entities[1].Children[0]
	section := moved.Children[0]
	if updated.Root != first.Root || updated.Asset == first.Asset || original.Children[0].Mesh != updated.Asset || original.Position != hit ||
		moved.Id != second.Root || moved.Name != copyRoot.Name || moved.Position != copyRoot.Position || moved.Rotation != copyRoot.Rotation || moved.Scale != copyRoot.Scale ||
		section.Mesh != updated.Asset || section.Name != copyRoot.Children[0].Name || section.Position != copyRoot.Children[0].Position || section.Id != copyRoot.Children[0].Id {
		t.Fatal("republish failed to refresh meshes in place or lost artist adjustments")
	}
	d.Stage.Entities = d.Stage.Entities[1:]
	if result, err := Place(d, &s.Doc); err != nil || result.Root != second.Root || len(d.Stage.Entities) != 1 {
		t.Fatal("republish restored the deleted original", result, err)
	}
}
