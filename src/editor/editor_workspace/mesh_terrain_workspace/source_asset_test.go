package mesh_terrain_workspace

import (
	"slices"
	"testing"

	terrain "kaijuengine.com/editor/mesh_terrain"
)

func TestTerrainContentAssetLifecycle(t *testing.T) {
	w, click, submit := inspectorControls(t)
	files, cache, events := w.ed.ProjectFileSystem(), w.ed.Cache(), w.ed.Events()
	var added, saved []string
	events.OnContentAdded.Add(func(ids []string) { added = append(added, ids...) })
	events.OnContentChangesSaved.Add(func(id string) { saved = append(saved, id) })
	if err := cache.SetFolder("Content/Locations/Alpine"); err != nil {
		t.Fatal(err)
	}
	click("new")
	submit("opSegments", "6")
	click("apply")
	click("save")
	id, source, original := w.assetID, w.session.Doc.ID, w.session.Path
	if id == "" || id == source || original != "Content/Locations/Alpine/Terrain.terrain" ||
		w.TerrainSourceState()["assetId"] != id || !slices.Equal(added, []string{id}) {
		t.Fatalf("save registration failed: %+v; %v", w.TerrainSourceState(), added)
	}
	if cc, err := cache.Read(id); err != nil || !cc.IsTerrain() || cc.Path != original {
		t.Fatal(cc, err)
	}
	// Leave an unsaved edit in Terrain while organizing its source in Content.
	click("apply")
	if !w.session.Dirty {
		t.Fatal("expected a dirty session")
	}
	w.Close()
	const moved = "Content/Maps"
	if err := files.MkdirAll(moved, 0755); err != nil {
		t.Fatal(err)
	}
	move, err := cache.Move(id, moved, files)
	if err != nil {
		t.Fatal(err)
	}
	events.OnContentRenamed.Execute(id)
	if w.session.Path != move.Path || !w.session.Dirty || w.session.Doc.ID != source {
		t.Fatal("move lost the dirty document")
	}
	renamed, err := cache.Rename(id, "Cliff Path", files)
	if err != nil {
		t.Fatal(err)
	}
	events.OnContentRenamed.Execute(id)
	w.Open()
	if w.session.Path != renamed.Path || w.session.Doc.Name != "Cliff Path" ||
		w.el("saveFolder").UI.ToInput().Text() != moved || !w.session.Dirty {
		t.Fatal("rename did not preserve the active document")
	}
	w.Undo()
	w.Redo()
	if !w.session.Dirty || w.session.Doc.Name != "Cliff Path" {
		t.Fatal("rename lost undo history or restored an obsolete name")
	}
	click("save")
	if w.session.Dirty || w.assetID != id || w.session.Doc.ID != source ||
		!slices.Equal(saved, []string{id, id}) || len(added) != 1 ||
		files.FileExists(original) || files.FileExists(move.Path) {
		t.Fatalf("save after rename duplicated the asset: %+v, %v, %v", w.TerrainSourceState(), saved, added)
	}
	if err := w.SaveTo(false, "Content/Other"); err == nil {
		t.Fatal("in-place save must not move a saved terrain")
	}
	submit("saveFolder", "Content/Variants/Winter")
	click("saveAs")
	if w.assetID == id || w.session.Doc.ID == source || w.session.Path != "Content/Variants/Winter/Cliff Path.terrain" ||
		!slices.Equal(added, []string{id, w.assetID}) || !slices.Equal(saved, []string{id, id, w.assetID}) {
		t.Fatalf("Save as did not create a separate asset: %+v", w.TerrainSourceState())
	}
	w.OpenTerrainSource(renamed.Path)
	if w.assetID != id || w.session.Doc.ID != source || w.session.Dirty {
		t.Fatal("opening original restored wrong ID")
	}
}

func TestTerrainSaveFolderGuards(t *testing.T) {
	w, click, _ := inspectorControls(t)
	click("apply")
	for _, dir := range []string{"../Content", "Content/../Imports", "database/terrain", "Content//Maps", "D:/Terrains"} {
		if err := w.SaveTo(false, dir); err == nil || !w.session.Dirty || w.assetID != "" {
			t.Fatalf("bad save folder %q was accepted or changed the draft", dir)
		}
	}
	if err := w.SaveTo(false, "Content"); err != nil {
		t.Fatal(err)
	}
	if w.session.Path != "Content/Terrain.terrain" {
		t.Fatalf("explicit Content root not honored: %s", w.session.Path)
	}
	files, cache := w.ed.ProjectFileSystem(), w.ed.Cache()
	original := w.session.Path
	click("apply")
	if err := files.MkdirAll("Content/Other", 0755); err != nil {
		t.Fatal(err)
	}
	moved, err := cache.Move(w.assetID, "Content/Other", files)
	if err != nil {
		t.Fatal(err)
	}
	data, err := files.ReadFile(moved.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := files.WriteFile(moved.Path, append(data, ' '), 0644); err != nil {
		t.Fatal(err)
	}
	w.ed.Events().OnContentRenamed.Execute(w.assetID)
	if err := w.Save(); err == nil || !w.session.Dirty || files.FileExists(original) {
		t.Fatal("overwrote a concurrently changed asset or recreated the old path")
	}
	if err := w.SaveTo(true, "Content/Recovered"); err != nil {
		t.Fatal(err)
	}
	s, err := terrain.Open(files.Root, moved.Path)
	if err != nil || s.Doc.ID == w.session.Doc.ID {
		t.Fatal("recovery modified another artist's terrain", err)
	}
}
