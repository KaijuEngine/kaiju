package content_database

import (
	"bytes"
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

func TestTerrainContentLifecycle(t *testing.T) {
	root, _ := newConfigFS(t)
	c := New()
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	src, err := mt.New("Hills", mt.Mesh{})
	if err != nil {
		t.Fatal(err)
	}
	file := "Content/Region 1/Hills.terrain"
	cc, err := SaveTerrain(root, &c, src, file)
	if err != nil || !cc.IsTerrain() || cc.Config.Name != "Hills" || cc.Id() == "" || cc.Id() == src.Doc.ID {
		t.Fatal(cc, err)
	}
	if _, err := c.SetTag(root, cc.Id(), "mountain", true); err != nil {
		t.Fatal(err)
	}
	const dst = "Content/World/West"
	if err := root.MkdirAll(dst, 0755); err != nil {
		t.Fatal(err)
	}
	if err := EditFolderDefaults(root, dst, func(d *FolderDefaults) { d.Filter = "Nearest" }); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"Content/../World", "Content/Region 1/../../Content", "Content/Unknown", "database"} {
		if _, err := c.Move(cc.Id(), bad, root); err == nil {
			t.Fatalf("moved to %s", bad)
		}
	}
	if err := root.WriteFile(dst+"/Hills.terrain", []byte("untracked"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Move(cc.Id(), dst, root); err == nil {
		t.Fatal("overwrote an untracked terrain")
	}
	if raw, err := root.ReadFile(dst + "/Hills.terrain"); err != nil || string(raw) != "untracked" {
		t.Fatalf("untracked terrain changed: %q %v", raw, err)
	}
	if err := root.Remove(dst + "/Hills.terrain"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Move(cc.Id(), dst, root); err != nil {
		t.Fatal(err)
	}
	renamed, err := c.Rename(cc.Id(), "Ridge", root)
	if err != nil || renamed.Path != dst+"/Ridge.terrain" || root.FileExists(file) {
		t.Fatal(renamed, err)
	}
	if err := src.Relocate(root.Root, renamed.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SourceHashes(root); err != nil {
		t.Fatal(err)
	}
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	fresh, err := ReadSources(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, index := range []*Cache{&c, fresh} {
		entry, err := index.Read(cc.Id())
		if err != nil || entry.Path != renamed.Path || entry.Config.Name != "Ridge" || !entry.HasTag("mountain") || entry.Filter() != "Nearest" || len(index.ListByType("Terrain")) != 1 {
			t.Fatal(entry, err)
		}
	}
	id, err := mt.SourceID(root.Root, renamed.Path)
	if err != nil || id != src.Doc.ID {
		t.Fatal("published terrain identity changed", id, err)
	}
	if err := c.WriteDebugIndex(root, "entry", "default"); err != nil {
		t.Fatal(err)
	}
	index, err := root.ReadFile(pfs.DebugFolder + "/paths.json")
	if err != nil || bytes.Contains(index, []byte(".terrain")) || bytes.Contains(index, []byte(cc.Id())) {
		t.Fatal("terrain source in debug index", err)
	}
}

func TestTerrainContentImport(t *testing.T) {
	root, dir := newConfigFS(t)
	c := New()
	source, err := mt.New("Original", mt.Mesh{})
	if err != nil {
		t.Fatal(err)
	}
	if err := source.Save(root.Root, ""); err != nil {
		t.Fatal(err)
	}
	data, err := root.ReadFile(source.Path)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "Imports/Hill.terrain", data)
	plan, err := PlanProjectImport(root, "Imports/Hill.terrain", "Content/Hill.terrain")
	if err != nil || plan.Kind != "Terrain" {
		t.Fatal(plan, err)
	}
	entries, err := plan.Commit(t.Context(), &c)
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	drop, err := Import(root.FullPath("Imports/Hill.terrain"), root, &c, "")
	if err != nil || len(drop) != 1 || drop[0].Id == entries[0].Id() {
		t.Fatal(drop, err)
	}
	files, err := c.AddFolder(root, root.FullPath("Imports"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	if _, err := Import(files[0], root, &c, ""); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{source.Doc.ID: true}
	for _, cc := range c.ListByType("Terrain") {
		s, err := mt.Open(root.Root, cc.Path)
		if err != nil || seen[s.Doc.ID] {
			t.Fatal("terrain copy with duplicate publishing identity", cc.Path, err)
		}
		seen[s.Doc.ID] = true
		if _, err := Reimport(cc.Id(), root, &c); err != nil {
			t.Fatal(err)
		}
		id, err := mt.SourceID(root.Root, cc.Path)
		if err != nil || id != s.Doc.ID {
			t.Fatal("reimport changed publishing identity", id, err)
		}
	}
	if len(seen) != 4 {
		t.Fatal(seen)
	}
	writeFile(t, dir, "Imports/Bad.terrain", []byte("{}"))
	if _, err := Import(root.FullPath("Imports/Bad.terrain"), root, &c, ""); err == nil || root.FileExists("Content/Bad.terrain") {
		t.Fatal("invalid terrain imported")
	}
}

func TestTerrainNameReservation(t *testing.T) {
	root, _ := newConfigFS(t)
	c := New()
	const file = "Content/West/Lake.terrain"
	if err := WriteConfig(file, ContentConfig{ID: "reserved"}, root); err != nil {
		t.Fatal(err)
	}
	src, err := mt.New("Lake", mt.Mesh{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveTerrain(root, &c, src, file); err == nil || root.FileExists(file) {
		t.Fatal("save wrote an orphan at a reserved destination")
	}
	cc, err := SaveTerrain(root, &c, src, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Move(cc.Id(), "Content/West", root); err == nil || !root.FileExists(src.Path) || root.FileExists(file) {
		t.Fatal("move overwrote a reserved entry")
	}
}
