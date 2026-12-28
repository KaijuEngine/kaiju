package mesh_terrain

import (
	"bytes"
	"os"
	"reflect"
	"testing"
)

func TestTerrainPriorityReplay(t *testing.T) {
	m, err := Grid(4, 4, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New("Priority", m)
	if err != nil {
		t.Fatal(err)
	}
	a := Operation{Tool: "heightSculpt", Radius: 12, Strength: 1}
	b, c := a, a
	b.Strength, b.Subpriority = 2, -1
	c.Strength = 4
	if err = s.Edit(func(d *Document) error {
		d.Layers = []Layer{
			{Name: "Group", Priority: 2, Opacity: 1, Children: []Layer{
				{Name: "A", Opacity: 1, Operations: []Operation{a, b, a}},
				{Name: "B", Priority: -1, Opacity: 1, Operations: []Operation{c}},
			}},
			{Name: "First", Opacity: 1, Operations: []Operation{a}},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if s.Mesh.Positions[12].Y() != 9 {
		t.Fatal(s.Mesh.Positions[12])
	}
	order, _, err := s.ProfileOperations(nil, 0, 20)
	if err != nil || len(order) != 5 {
		t.Fatal(order, err)
	}
	for i, expected := range [][2]int{{4, 1}, {3, 1}, {2, 2}, {2, 1}, {2, 3}} {
		if order[i].Layer != expected[0] || order[i].Operation != expected[1] {
			t.Fatal(order)
		}
	}
	prefix, _, err := s.BuildTo(1, 0)
	if err != nil || prefix.Mesh.Positions[12].Y() != 8 {
		t.Fatal(prefix, err)
	}
	prefix, _, err = s.BuildTo(1, 1)
	if err != nil || prefix.Mesh.Positions[12].Y() != 7 {
		t.Fatal(prefix, err)
	}
	without, _, err := s.BuildWithout(1, 1)
	if err != nil || without.Mesh.Positions[12].Y() != 7 {
		t.Fatal(without, err)
	}
	if !s.Undo() || !s.Redo() || s.Layer(1).Operations[1].Subpriority != -1 {
		t.Fatal("lost priority on undo/redo")
	}
	if err := s.LayerActionAt(0, "group"); err != nil || s.Layer(0).Priority != 2 {
		t.Fatal("group changed replay priority", err)
	}
}

func TestTerrainDefinitionSnapshot(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	newTerrain := func(name string) *Session {
		s, err := New(name, Mesh{})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	src, dst := newTerrain("Cliffs"), newTerrain("Ridge")
	check(src.Edit(func(d *Document) error {
		d.Layers[0].Priority = 5
		d.Layers = append(d.Layers, Layer{Name: "Tunnels", Priority: 10, Opacity: 1})
		d.Profiles = []BuildProfile{
			{Name: "High", GridSize: 2, Material: "cliffs", TextureChannels: "rock,grass", ChannelTexelWidth: .25},
			{Name: "Low", GridSize: 16, SectionTriangleLimit: 500, Collision: true},
		}
		d.Profiles[0].Apply(d)
		return nil
	}))
	check(src.EditVariant("map", "android", "Low"))
	if err := src.SaveDefinition(root, "../escape"); err == nil {
		t.Fatal("unsafe name accepted")
	}
	check(src.SaveDefinition(root, "Alpine"))
	if err := dst.SaveDefinition(root, "Alpine"); err == nil {
		t.Fatal("replaced unbound definition")
	}
	check(dst.BindDefinition(root, "Alpine"))
	if !reflect.DeepEqual(dst.Doc.BuildProfile(), src.Doc.BuildProfile()) || dst.Layer(0).Priority != 5 || dst.Layer(1).Name != "Tunnels" {
		t.Fatal("wrong snapshot", dst.Doc)
	}
	if !dst.Undo() || dst.Doc.Definition != "" || !dst.Redo() {
		t.Fatal("binding did not round trip through history")
	}
	check(dst.EditVariant("resolve", "ANDROID", ""))
	if dst.Doc.GridSize != 16 || !dst.Doc.Collision || dst.Doc.TextureChannels != "" {
		t.Fatal(dst.Doc.BuildProfile())
	}
	if err := dst.EditBuildProfile("delete", "Low"); err == nil {
		t.Fatal("deleted mapped profile")
	}
	check(dst.EditVariant("resolve", "unmapped", ""))
	if dst.Doc.GridSize != 2 || dst.Doc.TextureChannels != "rock,grass" {
		t.Fatal(dst.Doc.BuildProfile())
	}
	check(dst.Save(root, ""))
	check(src.Edit(func(d *Document) error { d.GridSize = 6; d.Layers[0].Priority = 12; return nil }))
	check(src.SaveDefinition(root, "Alpine"))
	reopened, err := Open(root, dst.Path)
	check(err)
	var before, after bytes.Buffer
	check(EncodeSource(&before, &dst.Doc))
	check(EncodeSource(&after, &reopened.Doc))
	if !bytes.Equal(before.Bytes(), after.Bytes()) {
		t.Fatal("open followed an external edit")
	}
	if err := reopened.SaveDefinition(root, "Alpine"); err == nil {
		t.Fatal("stale writer replaced definition")
	}
	check(reopened.RefreshDefinition(root))
	if reopened.Doc.GridSize != 6 || reopened.Layer(0).Priority != 12 {
		t.Fatal("refresh failed")
	}
	check(reopened.UnbindDefinition())
	if reopened.Doc.Definition != "" || reopened.Doc.GridSize != 6 {
		t.Fatal("unlink lost local settings")
	}
}
