package project

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	terrain "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
)

func migrationSource(t *testing.T, name string) (string, string) {
	t.Helper()
	s, err := terrain.New(name, terrain.Mesh{})
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err := terrain.EncodeSource(&data, &s.Doc); err != nil {
		t.Fatal(err)
	}
	return data.String(), s.Doc.ID
}

func TestTerrainMigrationOnEditableOpen(t *testing.T) {
	dir := t.TempDir()
	for _, folder := range []string{pfs.StockFolder, "database/terrain", "Content/World"} {
		if err := os.MkdirAll(filepath.Join(dir, folder), 0755); err != nil {
			t.Fatal(err)
		}
	}
	const old = "database/terrain/Ridge.terrain.json"
	const asset = "Content/Terrains/Ridge.terrain"
	// The optional artist-facing name did not have to match the filename.
	data, id := migrationSource(t, "Alpine Pass")
	for path, body := range map[string]string{pfs.ProjectConfigFile: "{}", old: data} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	var p Project
	if err := p.Open(dir); err != nil {
		t.Fatal(err)
	}
	defer p.fileSystem.Close()
	if !p.fileSystem.FileExists(old) || p.fileSystem.Exists(asset) {
		t.Fatal("non-editing open unexpectedly migrated the terrain")
	}
	if err := p.MigrateTerrainSources(); err != nil {
		t.Fatal(err)
	}
	cc, err := p.cacheDatabase.Resolve(asset)
	if err != nil || !cc.IsTerrain() || cc.Id() == "" {
		t.Fatalf("terrain unavailable before rescan: %+v %v", cc, err)
	}
	if p.fileSystem.Exists(old) || guidRead(t, &p, old+".migrated") != data || guidRead(t, &p, asset) != data {
		t.Fatal("migration did not preserve source bytes")
	}
	moved, err := p.cacheDatabase.Move(cc.Id(), "Content/World", &p.fileSystem)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.cacheDatabase.Build(&p.fileSystem); err != nil {
		t.Fatal(err)
	}
	if err := p.MigrateTerrainSources(); err != nil {
		t.Fatal(err)
	}
	found, err := terrain.Open(p.fileSystem.Root, old)
	if err != nil || found.Path != moved.Path || found.Doc.ID != id || found.Doc.Name != "Alpine Pass" || p.cacheDatabase.SourcePath(cc.Id()) != moved.Path {
		t.Fatalf("legacy reference failed after a move: %v", err)
	}
	paths, err := terrain.SourcePaths(p.fileSystem.Root)
	if err != nil || !slices.Equal(paths, []string{moved.Path}) {
		t.Fatalf("unexpected sources after reopen: %v, %v", paths, err)
	}
	if err := p.fileSystem.Remove(moved.Path); err != nil {
		t.Fatal(err)
	}
	if err := p.MigrateTerrainSources(); err != nil || p.fileSystem.Exists(asset) || p.fileSystem.Exists(moved.Path) {
		t.Fatalf("deleted terrain restored from backup: %v", err)
	}
}

func TestTerrainMigrationInterruptedAndConflicts(t *testing.T) {
	p := guidProject(t)
	old := func(name string) string { return "database/terrain/" + name + ".terrain.json" }
	original := make(map[string]string)
	for _, name := range []string{"Interrupted", "Edited", "Occupied", "BackedUp", "Unrelated"} {
		original[name], _ = migrationSource(t, name)
		guidWrite(t, p, old(name), original[name])
	}
	guidWrite(t, p, old("Invalid"), "{")
	guidWrite(t, p, old("BackedUp")+".migrated", "earlier version")
	create := func(asset, body string) string {
		t.Helper()
		cc, err := db.CreateDocumentAt(&p.fileSystem, &p.cacheDatabase, asset, []byte(body))
		if err != nil {
			t.Fatal(err)
		}
		return cc.Id()
	}
	const imported = "Content/Elsewhere/Renamed.terrain"
	guid := create(imported, original["Interrupted"])
	edited := strings.Replace(original["Edited"], "Edited", "Changed", 1)
	create("Content/Elsewhere/Edited.terrain", edited)
	occupied, _ := migrationSource(t, "Occupied")
	create(terrain.DefaultPath("Occupied"), occupied)
	if err := p.MigrateTerrainSources(); err == nil {
		t.Fatal("conflicts were silently ignored")
	}
	if p.fileSystem.Exists(old("Interrupted")) || p.fileSystem.Exists(terrain.DefaultPath("Interrupted")) ||
		p.cacheDatabase.SourcePath(guid) != imported || guidRead(t, p, old("Interrupted")+".migrated") != original["Interrupted"] {
		t.Fatal("interrupted migration created a second asset or replaced its identity")
	}
	if guidRead(t, p, terrain.DefaultPath("Unrelated")) != original["Unrelated"] {
		t.Fatal("unrelated document was not migrated")
	}
	for _, name := range []string{"Edited", "Occupied", "BackedUp"} {
		if guidRead(t, p, old(name)) != original[name] {
			t.Fatalf("legacy source %s changed despite conflict", name)
		}
	}
	if guidRead(t, p, old("Invalid")) != "{" || guidRead(t, p, old("BackedUp")+".migrated") != "earlier version" ||
		guidRead(t, p, "Content/Elsewhere/Edited.terrain") != edited || guidRead(t, p, terrain.DefaultPath("Occupied")) != occupied ||
		len(p.cacheDatabase.ListByType("Terrain")) != 4 {
		t.Fatal("migration overwrote an existing asset or created a duplicate")
	}
}

func TestTerrainMigrationExcludesSourcesFromPlayAndBuild(t *testing.T) {
	p := guidProject(t)
	t.Chdir(p.fileSystem.Name())
	for _, dir := range []string{"build", pfs.StockFolder, "src"} {
		if err := p.fileSystem.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	data, id := migrationSource(t, "Summit")
	const old = "database/terrain/Summit.terrain.json"
	guidWrite(t, p, old, data)
	if err := p.MigrateTerrainSources(); err != nil {
		t.Fatal(err)
	}
	cc, err := p.cacheDatabase.Resolve("Content/Terrains/Summit.terrain")
	if err != nil {
		t.Fatal(err)
	}
	p.Settings.EntryPointStage = "main"
	p.Settings.KeepAssets = "*"
	guidAsset(t, p, "Stage", "main", `{"Id":"main"}`, "")
	if err := p.PackageDebug(); err != nil {
		t.Fatal(err)
	}
	debug, err := assets.NewDebugContentDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer debug.Close()
	if err := p.Package(debug); err != nil {
		t.Fatal(err)
	}
	archive, err := assets.NewArchiveDatabase(filepath.Join(p.fileSystem.Name(), "build", "game.dat"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	for _, db := range []assets.Database{debug, archive} {
		if !db.Exists("main") {
			t.Fatalf("%T missing entry point", db)
		}
		for _, key := range []string{id, cc.Id(), cc.Path, "Terrains/Summit.terrain", old, old + ".migrated"} {
			if db.Exists(key) {
				t.Fatalf("%T exposed editor source %s", db, key)
			}
		}
	}
}
