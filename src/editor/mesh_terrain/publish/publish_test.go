package publish

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	mt "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
)

func saveTerrain(t testing.TB, d *authoring.Document, s *mt.Session) {
	t.Helper()
	if _, err := db.SaveTerrain(d.Files, d.Cache, s, ""); err != nil {
		t.Fatal(err)
	}
}

func newProject(t testing.TB) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"Content", "database"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "database", "project.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestMeshTerrainMaterialAssignment(t *testing.T) {
	root := newProject(t)
	d := openProject(t, root)
	for _, preset := range []string{"vertex-toon", "camera-effect"} {
		state, err := ms.FromPreset(preset)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(struct{ Studio ms.State }{state})
		if err != nil {
			t.Fatal(err)
		}
		if err := d.WriteStudio(t.Context(), "Content/"+preset+".material", preset, "", raw); err != nil {
			t.Fatal(err)
		}
	}
	m, err := mt.Grid(4, 4, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	s, err := mt.New("Rock", m)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.Material = "camera-effect"
	if _, err := Publish(d, &s.Doc); err == nil || d.Files.FolderExists("Content/MeshTerrain") {
		t.Fatal("expected camera effect rejection before cooking")
	}
	s.Doc.Material = "vertex-toon"
	saveTerrain(t, d, s)
	if _, err := Publish(d, &s.Doc); err != nil {
		t.Fatal(err)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	opened := openProject(t, root)
	if m := opened.Stage.Entities[0].Children[0].Material; m != "vertex-toon" {
		t.Fatal("lost terrain material", m)
	}
}

func openProject(t testing.TB, root string) *authoring.Document {
	t.Helper()
	d, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	if report, err := d.ValidateProject(t.Context()); err != nil || !report.Valid || report.EditableMaterials != report.Materials {
		t.Fatalf("validation: %+v %v", report, err)
	}
	return d
}

func TestMeshTerrainRoundTrip(t *testing.T) {
	root := newProject(t)
	d := openProject(t, root)
	m, err := mt.Grid(2, 2, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	m.Sections = []int{0, 0, 0, 0, 4, 4, 4, 4}
	m.Pivot = matrix.Vec3{1, 2, 3}
	for range m.Positions {
		m.Colors = append(m.Colors, matrix.Color{.5, 1, .25, 1})
	}
	s, err := mt.New("Hills", m)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.Collision = true
	res, err := Compile(d, &s.Doc)
	if err != nil || res.Sections != 2 || len(d.Stage.Entities) != 0 {
		t.Fatal(res, err)
	}
	converted, err := Convert(d.Files, d.Cache, res.Asset)
	if err != nil || len(converted.Indices) != 12 || converted.Colors[0] != m.Colors[0] || converted.Positions[0] != m.Positions[0].Subtract(m.Pivot) {
		t.Fatal("conversion lost vertex data", converted, err)
	}
	s.Doc.Foliage = []mt.Foliage{{Name: "Sapling", Mesh: res.Asset, Density: 2}}
	saveTerrain(t, d, s)
	fresh := openProject(t, root)
	s, err = mt.Open(fresh.Files.Root, s.Path)
	if err != nil {
		t.Fatal(err)
	}
	placed, err := Place(fresh, &s.Doc)
	if err != nil || placed.Foliage != 8 || !slices.Equal(placed.Assets, res.Assets) {
		t.Fatal(placed, err)
	}
	tree := &fresh.Stage.Entities[0]
	if len(tree.Children) != 10 || !generatedCollider(tree.Children[0]) || tree.Children[0].Position != m.Pivot {
		t.Fatal("missing child or collider", tree)
	}
	id := tree.Children[0].Id
	tree.Position = matrix.Vec3{8, 9, 10}
	tree.Children[0].Name = "Trail"
	tree.Children[0].DataBinding[0].Fields["Friction"] = float32(.25)
	tree.Children = append(tree.Children, stages.EntityDescription{Id: "extra", Name: "Keep", Scale: matrix.Vec3One()})
	if err := fresh.Save(); err != nil {
		t.Fatal(err)
	}
	reopened := openProject(t, root)
	old := reopened.Clone()
	s.Doc.Base.Positions[0][1] = 1
	s.Doc.Foliage = nil
	s.Doc.Base.Pivot = matrix.Vec3{3, 4, 5}
	if _, err := Place(reopened, &s.Doc); err == nil || !reflect.DeepEqual(old.Stage, reopened.Stage) {
		t.Fatal("placement accepted stale assets or changed stage")
	}
	again, err := Publish(reopened, &s.Doc)
	if err != nil || again.Root != placed.Root || again.Asset == res.Asset || len(reopened.Stage.Entities) != 1 {
		t.Fatal(again, err)
	}
	updated := reopened.Stage.Entities[0]
	if updated.Position != tree.Position || len(updated.Children) != 3 || updated.Children[0].Id != "extra" {
		t.Fatal("unexpected hierarchy", updated)
	}
	trail := updated.Children[1]
	if trail.Id != id || trail.Name != "Trail" || trail.Position != s.Doc.Base.Pivot || !generatedCollider(trail) || trail.DataBinding[0].Fields["Friction"] != float32(.25) {
		t.Fatal("section refresh", trail)
	}
	s.Doc.Collision = false
	saveTerrain(t, reopened, s)
	if _, err := Place(reopened, &s.Doc); err != nil || len(reopened.Stage.Entities[0].Children[1].DataBinding) != 0 {
		t.Fatal("could not remove generated collider", err)
	}
	if err := reopened.Save(); err != nil {
		t.Fatal(err)
	}
	saved := openProject(t, root)
	if saved.Stage.Entities[0].Children[1].Mesh != again.Asset {
		t.Fatal("lost mesh after save")
	}
	saved.Stage.Entities[0].Children[1].Locked = true
	if _, err := Place(saved, &s.Doc); err == nil {
		t.Fatal("accepted locked terrain")
	}
}

func TestMeshTerrainPinsAndPlacementIdentity(t *testing.T) {
	d := openProject(t, newProject(t))
	m, err := mt.Grid(1, 1, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	s, err := mt.New("Hills", m)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Compile(d, &s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.Foliage = []mt.Foliage{{Name: "Hills", Mesh: "missing"}}
	if err := s.EditFoliage(0, mt.FoliageEdit{Action: "single", Center: matrix.Vec3{.25, 1, .25}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Place(d, &s.Doc); err == nil {
		t.Fatal("accepted invalid asset on pins-only species")
	}
	f := s.Doc.Foliage[0]
	f.Mesh = res.Asset
	s.Doc.Foliage = []mt.Foliage{f, f}
	d.Stage.Entities = []entity{{Id: "other", Name: "Hills", Scale: matrix.Vec3One()}}
	got, err := Place(d, &s.Doc)
	if err != nil || got.Foliage != 2 || len(d.Stage.Entities) != 2 || d.Stage.Entities[0].Id != "other" {
		t.Fatal("name collision or missing pins", got, err)
	}
	children := d.Stage.Entities[1].Children
	if len(children) != 3 || children[1].Id == children[2].Id {
		t.Fatal("duplicate species IDs", children)
	}
	conflict := d.Clone()
	conflict.Stage.Entities[1].Children[2].Id = children[1].Id
	if _, err := Place(conflict, &s.Doc); err == nil {
		t.Fatal("accepted duplicate child ID")
	}
	conflict = d.Clone()
	conflict.Stage.Entities[0].Id = got.Root
	if _, err := Place(conflict, &s.Doc); err == nil {
		t.Fatal("accepted duplicate terrain root ID")
	}
	second, err := mt.New("Hills", m)
	if err != nil {
		t.Fatal(err)
	}
	another, err := Place(d, &second.Doc)
	if err != nil || got.Root == another.Root || len(d.Stage.Entities) != 3 {
		t.Fatal("two documents with the same name must remain independent", another, err)
	}
}
