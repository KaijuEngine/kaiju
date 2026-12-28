package mesh_terrain

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"testing"
)

func sourceRoot(t *testing.T) *os.Root {
	t.Helper()
	r, err := os.OpenRoot(t.TempDir())
	requireEdit(t, err)
	t.Cleanup(func() { r.Close() })
	return r
}

func TestTerrainContentAssets(t *testing.T) {
	r := sourceRoot(t)
	s, err := New("Wind & Rain", Mesh{})
	requireEdit(t, err)
	requireEdit(t, s.Save(r, ""))
	if s.Path != "Content/Terrains/Wind & Rain.terrain" {
		t.Fatal(s.Path)
	}
	id, err := SourceID(r, s.Path)
	requireEdit(t, err)
	if id != s.Doc.ID {
		t.Fatal("lost document identity")
	}
	src, err := r.ReadFile(s.Path)
	requireEdit(t, err)
	requireEdit(t, ValidateSource(src))
	data, err := CopySource(src, "Bluffs")
	requireEdit(t, err)
	dest := SourcePath("Content/West/Coast", "Bluffs")
	requireEdit(t, r.MkdirAll(path.Dir(dest), 0755))
	requireEdit(t, r.WriteFile(dest, data, 0644))
	copy, err := ReadDocument(r, dest)
	requireEdit(t, err)
	if copy.ID == id || copy.Name != "Bluffs" {
		t.Fatal("invalid asset copy")
	}
	requireEdit(t, r.WriteFile("Content/Corrupt.terrain", []byte("bad"), 0644))
	files, err := SourcePaths(r)
	requireEdit(t, err)
	if !slices.Equal(files, []string{"Content/Corrupt.terrain", s.Path, dest}) {
		t.Fatal(files)
	}
	requireEdit(t, s.AddLayer("Wind"))
	if err := s.Relocate(r, dest); err == nil {
		t.Fatal("adopted unrelated terrain")
	}
	next := SourcePath("Content/West", "Gale")
	requireEdit(t, r.Rename(s.Path, next))
	requireEdit(t, s.Relocate(r, next))
	if s.Path != next || s.Doc.ID != id || s.Doc.Name != "Gale" || !s.Dirty {
		t.Fatal("lost live state")
	}
	if !s.Undo() || s.Doc.Name != "Gale" || s.Dirty {
		t.Fatal("rename broke undo")
	}
	restored, err := Open(r, next)
	requireEdit(t, err)
	if restored.Doc.ID != id || restored.Doc.Name != "Gale" {
		t.Fatal("stale name on reopen")
	}
	if !s.Redo() {
		t.Fatal("lost redo")
	}
	requireEdit(t, s.Edit(func(d *Document) error { d.Name = "Custom title"; return nil }))
	requireEdit(t, s.Save(r, ""))
	loaded, err := Open(r, next)
	requireEdit(t, err)
	if loaded.Doc.Name != "Custom title" || loaded.Doc.ID != id || len(loaded.Doc.Layers) != 2 {
		t.Fatal("custom name or edits lost")
	}
}

func TestTerrainContentLegacyAliases(t *testing.T) {
	r := sourceRoot(t)
	const old = "database/terrain/Valley.terrain.json"
	s, err := New("Valley", Mesh{})
	requireEdit(t, err)
	var legacy bytes.Buffer
	requireEdit(t, EncodeSource(&legacy, &s.Doc))
	// External tools need not write id first.
	data := bytes.Replace(legacy.Bytes(), []byte("{"), []byte("{\"gridSize\":1,"), 1)
	requireEdit(t, r.MkdirAll(legacyDir, 0755))
	requireEdit(t, r.WriteFile(old, data, 0644))
	id, err := SourceID(r, old)
	requireEdit(t, err)
	if id != s.Doc.ID {
		t.Fatal("header identity")
	}
	opened, err := Open(r, old)
	requireEdit(t, err)
	requireEdit(t, opened.AddLayer("Rock"))
	requireEdit(t, opened.Save(r, ""))
	if opened.Path != old || opened.Doc.ID != id {
		t.Fatal("headless legacy update changed identity or location")
	}
	dest := DefaultPath("Valley")
	requireEdit(t, r.MkdirAll(path.Dir(dest), 0755))
	requireEdit(t, r.WriteFile(dest, data, 0644))
	if err := ArchiveLegacy(r, old, dest); err == nil {
		t.Fatal("archived mismatched source")
	}
	latest, err := r.ReadFile(old)
	requireEdit(t, err)
	requireEdit(t, r.WriteFile(dest, latest, 0644))
	requireEdit(t, ArchiveLegacy(r, old, dest))
	if _, err := r.Stat(old); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("legacy source still visible", err)
	}
	moved := "Content/Canyon.terrain"
	requireEdit(t, r.Rename(dest, moved))
	// A new file with the old name cannot shadow the migrated identity.
	other, err := New("Valley", Mesh{})
	requireEdit(t, err)
	requireEdit(t, other.Save(r, ""))
	restored, err := Open(r, old)
	requireEdit(t, err)
	if restored.Path != moved || restored.Doc.ID != id || restored.Doc.Name != "Canyon" || len(restored.Doc.Layers) != 2 {
		t.Fatal("lost legacy association")
	}
	requireEdit(t, restored.Save(r, old))
	if restored.Path != moved || restored.Doc.ID != id {
		t.Fatal("legacy save made a copy")
	}
	if files, err := SourcePaths(r); err != nil || !slices.Equal(files, []string{moved, dest}) {
		t.Fatal(files, err)
	}
	requireEdit(t, r.WriteFile("Content/Duplicate.terrain", latest, 0644))
	if _, err := Open(r, old); err == nil {
		t.Fatal("ambiguous backup identity")
	}
	fresh, err := New("New", Mesh{})
	requireEdit(t, err)
	requireEdit(t, fresh.Save(r, "database/terrain/New.terrain.json"))
	if fresh.Path != DefaultPath("New") {
		t.Fatal("created legacy file", fresh.Path)
	}
}

func TestTerrainContentInvalidPaths(t *testing.T) {
	r := sourceRoot(t)
	s, err := New("A", Mesh{})
	requireEdit(t, err)
	for _, p := range []string{"Content/../bad.terrain", "Content/.secret/foo.terrain", "Content/A/.draft.terrain", "Content/A/.terrain", "Content/../database/terrain/A.terrain.json", "Content/Other/A.terrain.json", "Content/a\\b/foo.terrain", "database/terrain/nested/A.terrain.json", "Content/Dir/invalid:char.terrain", "Content/bad /Foo.terrain", "Other/foo.terrain"} {
		if IsSourcePath(p) || s.Save(r, p) == nil {
			t.Fatalf("accepted %q", p)
		}
	}
	requireEdit(t, r.MkdirAll("Content", 0755))
	requireEdit(t, r.MkdirAll("database", 0755))
	if err := r.Symlink("../database", "Content/redirect"); err != nil {
		t.Log("symlinks unavailable", err)
		return
	}
	if s.Save(r, "Content/redirect/A.terrain") == nil {
		t.Fatal("followed symlink")
	}
}

func TestTerrainContentLegacyCustomLabel(t *testing.T) {
	r := sourceRoot(t)
	s, err := New("Peak", Mesh{})
	requireEdit(t, err)
	var legacy bytes.Buffer
	requireEdit(t, EncodeSource(&legacy, &s.Doc))
	const old = "database/terrain/Variant.terrain.json"
	const moved = "Content/Test.Variant.TERRAIN"
	requireEdit(t, r.MkdirAll(legacyDir, 0755))
	requireEdit(t, r.MkdirAll("Content", 0755))
	requireEdit(t, r.WriteFile(old, legacy.Bytes(), 0644))
	requireEdit(t, r.WriteFile(moved, legacy.Bytes(), 0644))
	requireEdit(t, ArchiveLegacy(r, old, moved))
	doc, err := Open(r, old)
	requireEdit(t, err)
	if SourceName(moved) != "Test.Variant" || doc.Doc.Name != "Peak" || doc.Path != moved {
		t.Fatal("legacy label lost on migration", doc.Doc.Name, doc.Path)
	}
	requireEdit(t, doc.Save(r, ""))
	requireEdit(t, r.Rename(moved, "Content/Summit.terrain"))
	reopened, err := Open(r, old)
	requireEdit(t, err)
	if reopened.Doc.Name != "Peak" {
		t.Fatal("custom name overwritten after rename")
	}
}
