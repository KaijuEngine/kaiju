package mesh_terrain

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
)

func TestTerrainSavedLayerSelection(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	requireEdit(t, err)
	defer root.Close()
	s := editSession(t)
	requireEdit(t, s.AddLayer("Understory"))
	requireEdit(t, s.LayerAction("nest"))
	requireEdit(t, s.AddLayer("Canopy"))
	for _, active := range []int{0, 1, 2} {
		s.Active = active
		requireEdit(t, s.Save(root, ""))
		fresh, err := Open(root, s.Path)
		requireEdit(t, err)
		if fresh.Active != active || fresh.Dirty || fresh.Layer(fresh.Active).Name != s.Layer(active).Name {
			t.Fatalf("saved layer %d, reopened layer %d (dirty=%t)", active, fresh.Active, fresh.Dirty)
		}
		requireEdit(t, fresh.CheckSaved(root))
		if active == 2 {
			// Old files had no selection. Keep the original default and encoding.
			data, err := root.ReadFile(s.Path)
			requireEdit(t, err)
			if bytes.Contains(data, []byte(`"activeLayer"`)) {
				t.Fatal("default selection should be omitted")
			}
		}
	}
	for _, bad := range []int{-1, 4} {
		raw, err := json.Marshal(sourceFile{Document: s.Doc, ActiveLayer: bad})
		requireEdit(t, err)
		requireEdit(t, root.WriteFile(s.Path, raw, 0644))
		if _, err := Open(root, s.Path); err == nil {
			t.Fatalf("accepted invalid selection %d", bad)
		}
	}
}

func TestTerrainFrozenBrushSources(t *testing.T) {
	s := editSession(t)
	r := &Raster{Width: 64, Height: 64, Values: make([]matrix.Float, 64*64)}
	for i := range r.Values {
		r.Values[i] = .5
	}
	op := Operation{Tool: "heightSculpt", Radius: 2, Strength: .1, Raster: r}
	s.BeginStroke()
	for range 32 {
		requireEdit(t, s.Apply(op))
	}
	s.EndStroke()
	frozen := s.Layer(0).Operations[0].Raster
	if frozen == r {
		t.Fatal("retained caller's mutable buffer")
	}
	for _, stamp := range s.Layer(0).Operations {
		if stamp.Raster != frozen {
			t.Fatal("brush stamps duplicated their raster")
		}
	}
	base := &s.Doc.Base.Positions[0]
	requireEdit(t, s.Edit(func(doc *Document) error { doc.Name = "Metadata"; return nil }))
	if s.Layer(0).Operations[0].Raster != frozen || &s.Doc.Base.Positions[0] != base {
		t.Fatal("metadata edit retained another copy of the assets")
	}
	other := s.Clone()
	stamps := other.Layer(0).Operations
	if stamps[0].Raster == frozen || stamps[0].Raster != stamps[31].Raster {
		t.Fatal("clone should copy each distinct raster exactly once")
	}
	r.Values[0] = 1
	requireEdit(t, s.Apply(op))
	if s.Layer(0).Operations[32].Raster == frozen || frozen.Values[0] != .5 {
		t.Fatal("changed caller's buffer overwrote an old stamp")
	}
	if !s.Undo() || len(s.Layer(0).Operations) != 32 || s.Layer(0).Operations[0].Raster != frozen {
		t.Fatal("undo lost shared source")
	}
	if !s.Undo() || !s.Undo() || len(s.Layer(0).Operations) != 0 {
		t.Fatal("stroke did not undo atomically")
	}
	if !s.Redo() || s.Layer(0).Operations[31].Raster != frozen {
		t.Fatal("redo lost shared source")
	}
}

func TestTerrainSharedSourcesRoundTrip(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	requireEdit(t, err)
	defer root.Close()
	s := editSession(t)
	source, err := Grid(2, 2, 1, 1)
	requireEdit(t, err)
	mesh := Operation{Tool: "convert", Source: &source}
	brush := Operation{Tool: "heightSculpt", Radius: 1, Strength: .1, Raster: &Raster{Width: 2, Height: 1, Values: []matrix.Float{.25, .75}}}
	for range 2 {
		requireEdit(t, s.AddLayer("Shared"))
		requireEdit(t, s.Apply(mesh))
		requireEdit(t, s.Apply(brush))
	}
	requireEdit(t, s.LayerAction("nest"))
	requireEdit(t, s.Save(root, ""))
	raw, err := root.ReadFile(s.Path)
	requireEdit(t, err)
	if bytes.Count(raw, []byte(`"source":{`)) != 1 || bytes.Count(raw, []byte(`"raster":{`)) != 1 {
		t.Fatal("source data repeated on disk")
	}
	reopened, err := Open(root, s.Path)
	requireEdit(t, err)
	first, last := reopened.Layer(1).Operations, reopened.Layer(2).Operations
	if first[0].Source == nil || first[0].Source != last[0].Source || first[1].Raster == nil || first[1].Raster != last[1].Raster {
		t.Fatal("nested source references did not resolve")
	}
	if !reflect.DeepEqual(s.Mesh, reopened.Mesh) {
		t.Fatal("resolved terrain differs from preview")
	}
	var encoded bytes.Buffer
	requireEdit(t, EncodeSource(&encoded, &reopened.Doc))
	if !bytes.Equal(encoded.Bytes(), raw) {
		t.Fatal("source encoding is unstable across reopen")
	}
	reopened.Active = 1
	requireEdit(t, reopened.OperationAction(1, "delete", Operation{}))
	requireEdit(t, reopened.OperationAction(0, "delete", Operation{}))
	requireEdit(t, reopened.Save(root, ""))
	fresh, err := Open(root, s.Path)
	requireEdit(t, err)
	if fresh.Layer(2).Operations[0].Source == nil || fresh.Layer(2).Operations[1].Raster == nil {
		t.Fatal("removing the first instance broke its remaining uses")
	}
}

func TestTerrainInlineSourcesAndInvalidLinks(t *testing.T) {
	s := editSession(t)
	op := Operation{Tool: "heightSculpt", Radius: 1, Raster: &Raster{Width: 1, Height: 1, Values: []matrix.Float{.75}}}
	requireEdit(t, s.Apply(op))
	requireEdit(t, s.Apply(op))
	raw, err := json.Marshal(s.Doc)
	requireEdit(t, err)
	var legacy sourceFile
	requireEdit(t, json.Unmarshal(raw, &legacy))
	requireEdit(t, legacy.resolve())
	ops := legacy.Layers[0].Operations
	if ops[0].Raster == nil || ops[0].Raster != ops[1].Raster {
		t.Fatal("old inline sources were not shared")
	}
	for _, ref := range []sourceReference{
		{Operation: 1, Raster: 2}, {Operation: 2, Raster: 2}, {Operation: 0, Raster: 1},
		{Operation: 3, Raster: 1}, {Operation: 2, Mesh: 1}, {Operation: 2, Raster: 1},
	} {
		file := sourceFile{Document: legacy.Document, References: []sourceReference{ref}}
		if file.resolve() == nil {
			t.Fatalf("accepted invalid or conflicting reference %+v", ref)
		}
	}
}
