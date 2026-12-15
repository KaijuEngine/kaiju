/******************************************************************************/
/* cache_database_test.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_database

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/project/project_file_system"
)

// writeFile creates a file at <root>/<rel> with the given bytes. Fatals
// the test on any error so the calling test body can be flat and linear.
func writeFile(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	full := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(full), os.ModePerm); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(full), err)
	}
	if err := os.WriteFile(full, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

// newConfigFS builds a tmp-rooted FileSystem with the minimum project
// folder layout required by Cache.Build: just the Content dir.
// Callers populate it with test fixture files via writeFile.
func newConfigFS(t *testing.T) (*project_file_system.FileSystem, string) {
	t.Helper()
	tmpDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmpDir, project_file_system.ContentFolder), os.ModePerm); err != nil {
		t.Fatalf("mkdir Content: %v", err)
	}
	pfs, err := project_file_system.New(tmpDir)
	if err != nil {
		t.Fatalf("project_file_system.New: %v", err)
	}
	t.Cleanup(func() { pfs.Close() })
	return &pfs, tmpDir
}

func TestDiscovery(t *testing.T) {
	root, dir := newConfigFS(t)
	writeFile(t, dir, "Content/.DS_Store", []byte{0, 1})
	writeFile(t, dir, "Content/Actors/Knight.png", []byte("original"))
	writeFile(t, dir, "Content/Actors/music.bak", nil)
	c := New()
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	if len(c.List()) != 1 {
		t.Fatal(c.List())
	}
	cc := c.List()[0]
	if cc.ContentPath() != "Content/Actors/Knight.png" {
		t.Fatal(cc)
	}
	if err := root.Rename("Content/Actors", "Content/Heroes"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "Content/Heroes/Knight.png", []byte("modified"))
	fresh := New()
	if err := fresh.Build(root); err != nil {
		t.Fatal(err)
	}
	if fresh.SourcePath(cc.Id()) != "Content/Heroes/Knight.png" {
		t.Fatal(fresh.List())
	}
	if err := root.Rename("Content/Heroes/Knight.png", "Content/New.png"); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Build(root); err != nil {
		t.Fatal(err)
	}
	if fresh.SourcePath(cc.Id()) != "Content/New.png" {
		t.Fatal(fresh.List())
	}
}

func TestInheritedSettingsFollowFolderAndRename(t *testing.T) {
	root, dir := newConfigFS(t)
	writeFile(t, dir, "Content/.kaiju.json", []byte(`{"id":"root","defaults":{"filter":"Linear","tags":["game"]}}`))
	writeFile(t, dir, "Content/Hero/.kaiju.json", []byte(`{"id":"hero","defaults":{"filter":"Nearest","tags":["pixel"]}}`))
	writeFile(t, dir, "Content/Hero/UI/icon.png", []byte("pixels"))
	c := New()
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	cc, err := c.Resolve("Hero/UI/icon.png")
	if err != nil || !cc.HasTag("game") || !cc.HasTag("pixel") || cc.Filter() != "Nearest" {
		t.Fatal(cc, err)
	}
	if err = c.Expose(root, cc.Id(), "HeroIcon"); err != nil {
		t.Fatal(err)
	}
	if err = c.Expose(root, cc.Id(), "notValid"); err == nil {
		t.Fatal("accepted private identifier")
	}
	if _, err = c.Rename(cc.Id(), "new name", root); err != nil {
		t.Fatal(err)
	}
	if root.Exists(cc.Path) || !root.Exists("Content/Hero/UI/new name.png") {
		t.Fatal("source was not renamed")
	}
	if _, err = c.Rename(cc.Id(), "../escape", root); err == nil {
		t.Fatal("accepted traversal")
	}
	raw, err := root.ReadFile(goContentPath)
	if err != nil || !strings.Contains(string(raw), "const HeroIcon = "+`"`+cc.Id()+`"`) {
		t.Fatal(string(raw), err)
	}
	if err := root.RemoveAll(".kaiju"); err != nil {
		t.Fatal(err)
	}
	fresh := New()
	if err := fresh.Build(root); err != nil {
		t.Fatal(err)
	}
	if fresh.SourcePath(cc.Id()) != "Content/Hero/UI/new name.png" {
		t.Fatal(fresh.List())
	}
}

func TestIdenticalCopiesNeverStealIdentity(t *testing.T) {
	root, dir := newConfigFS(t)
	writeFile(t, dir, "Content/old.png", []byte("pixels"))
	c := New()
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	id := c.List()[0].Id()
	if err := root.Remove("Content/old.png"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Content/a.png", "Content/b.png"} {
		writeFile(t, dir, name, []byte("pixels"))
	}
	fresh := New()
	if err := fresh.Build(root); err != nil {
		t.Fatal(err)
	}
	old, err := fresh.Read(id)
	if err != nil || !old.Missing {
		t.Fatal(old, err)
	}
	a, _ := fresh.Resolve("a.png")
	b, _ := fresh.Resolve("b.png")
	if a.Id() == b.Id() || a.Id() == id || b.Id() == id {
		t.Fatal(a, b)
	}
	if err := fresh.Relink(root, id, a.Id()); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Build(root); err != nil {
		t.Fatal(err)
	}
	if fresh.SourcePath(id) != "Content/a.png" || fresh.SourcePath(b.Id()) != b.Path {
		t.Fatal(fresh.List())
	}
}

func TestBrokenManifestDoesNotRepublishOrOverwrite(t *testing.T) {
	root, dir := newConfigFS(t)
	writeFile(t, dir, "Content/item.html", []byte("hello"))
	c := New()
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	original := c.List()[0]
	writeFile(t, dir, "Content/.kaiju.json", []byte("{"))
	if err := c.Build(root); err == nil {
		t.Fatal("ignored malformed identity data")
	}
	if c.SourcePath(original.Id()) != original.Path {
		t.Fatal("lost previous snapshot")
	}
	if raw, _ := root.ReadFile("Content/.kaiju.json"); string(raw) != "{" {
		t.Fatal("overwrote manifest")
	}
}

func TestTextureFilterOverride(t *testing.T) {
	root, dir := newConfigFS(t)
	writeFile(t, dir, "Content/.kaiju.json", []byte(`{"id":"root","defaults":{"filter":"Nearest"}}`))
	writeFile(t, dir, "Content/UI/icon.png", []byte("pixels"))
	writeFile(t, dir, "Content/UI/other.png", []byte("pixels"))
	c := New()
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	icon, err := c.Resolve("UI/icon.png")
	if err != nil {
		t.Fatal(err)
	}
	// Explicitly pin the current inherited value, then change the parent.
	if err := c.SetTextureFilter(root, icon.Id(), "Nearest"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "Content/.kaiju.json", []byte(`{"id":"root","defaults":{"filter":"Linear"}}`))
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	pinned, err := c.Read(icon.Id())
	if err != nil || pinned.Filter() != "Nearest" || pinned.Defaults.Filter != "Linear" {
		t.Fatal(pinned, err)
	}
	if other, err := c.Resolve("UI/other.png"); err != nil || other.Filter() != "Linear" {
		t.Fatal(other, err)
	}
	if err := c.SetTextureFilter(root, icon.Id(), "Inherit"); err != nil {
		t.Fatal(err)
	}
	m, err := ReadManifest(root, "Content/UI")
	if err != nil || m.Files["icon.png"].Filter != "" || m.Files["icon.png"].ID != icon.Id() {
		t.Fatal(m, err)
	}
	m.Files["icon.png"] = ContentConfig{ID: newID()}
	if err := WriteManifest(root, "Content/UI", m); err != nil {
		t.Fatal(err)
	}
	if err := c.SetTextureFilter(root, icon.Id(), "Nearest"); err == nil {
		t.Fatal("a stale selection edited a replacement texture")
	}
	if cached, err := c.Read(icon.Id()); err != nil || cached.Config.Filter != "" || cached.Filter() != "Linear" {
		t.Fatal(cached, err)
	}
}

func TestTagEditRejectsChangedSourceIdentity(t *testing.T) {
	root, dir := newConfigFS(t)
	writeFile(t, dir, "Content/leaf.png", []byte("leaf"))
	c := New()
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	cc, err := c.Resolve("leaf.png")
	if err != nil {
		t.Fatal(err)
	}
	if changed, err := c.SetTag(root, cc.Id(), "green", true); err != nil || !changed {
		t.Fatal("tag source", err)
	}
	m, err := ReadManifest(root, "Content")
	if err != nil {
		t.Fatal(err)
	}
	m.Files["leaf.png"] = ContentConfig{ID: newID()}
	if err := WriteManifest(root, "Content", m); err != nil {
		t.Fatal(err)
	}
	if changed, err := c.SetTag(root, cc.Id(), "green", false); err == nil || changed {
		t.Fatal("a stale selection edited a replacement file")
	}
	if cached, err := c.Read(cc.Id()); err != nil || !cached.HasTag("green") {
		t.Fatal("failed edit modified cached tags", err)
	}
}

func TestMeshCacheRebuildPreservesVirtualChildrenAndOriginal(t *testing.T) {
	root, dir := newConfigFS(t)
	data, _ := embeddedTextureGLBFixture(t)
	writeFile(t, dir, "Content/Hero/hero.glb", data)
	var mesh, texture, material string
	for i := range 3 {
		if i == 2 {
			if err := root.RemoveAll(".kaiju"); err != nil {
				t.Fatal(err)
			}
		}
		c := New()
		if err := c.Build(root); err != nil {
			t.Fatal(err)
		}
		cc, err := c.Resolve("Hero/hero.glb")
		if err != nil || cc.Missing || cc.ContentPath() == cc.Path {
			t.Fatal(cc, err)
		}
		tex := c.ListByType("Texture")
		if len(tex) != 1 || !tex[0].Virtual || tex[0].Path != cc.Path || !root.Exists(tex[0].Product) {
			t.Fatal(tex)
		}
		mats := c.ListByType("Material")
		if len(mats) != 1 {
			t.Fatal(mats)
		}
		if i == 0 {
			mesh, texture, material = cc.Id(), tex[0].Id(), mats[0].Id()
			if changed, err := c.SetTag(root, texture, "bark", true); err != nil || !changed {
				t.Fatal("tag embedded texture", err)
			}
			if changed, err := c.SetTag(root, mesh, "table", true); err != nil || !changed {
				t.Fatal("tag source mesh", err)
			}
		} else {
			if !tex[0].HasTag("bark") || tex[0].HasTag("table") || !cc.HasTag("table") || cc.HasTag("bark") {
				t.Fatalf("independent tags lost on rebuild %d: %v %v", i, tex[0].Config.Tags, cc.Config.Tags)
			}
			if i == 2 {
				if changed, err := c.SetTag(root, texture, "bark", false); err != nil || !changed {
					t.Fatal("remove embedded texture tag", err)
				}
				if _, err := Reimport(mesh, root, &c); err != nil {
					t.Fatal(err)
				}
				child, err := c.Read(texture)
				if err != nil || child.HasTag("bark") {
					t.Fatal("removed tag returned on reimport", err)
				}
			}
		}
		if mesh != cc.Id() || texture != tex[0].Id() || material != mats[0].Id() {
			t.Fatalf("changed identities on rebuild %d", i)
		}
		if got, _ := root.ReadFile(cc.Path); !bytes.Equal(data, got) {
			t.Fatal("modified original model")
		}
	}
}

func TestCopyOfKnownFolderDoesNotStealIDs(t *testing.T) {
	root, dir := newConfigFS(t)
	writeFile(t, dir, "Content/Z/p.png", []byte("same"))
	c := New()
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	old := c.List()[0]
	manifest, err := root.ReadFile("Content/Z/.kaiju.json")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "Content/A/.kaiju.json", manifest)
	writeFile(t, dir, "Content/A/p.png", []byte("same"))
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	copy, err := c.Resolve("A/p.png")
	if err != nil || copy.Id() == old.Id() || c.SourcePath(old.Id()) != old.Path {
		t.Fatal(c.List(), err)
	}
}
func TestDocumentIdentitySurvivesEditAndMoveWithoutLocalCache(t *testing.T) {
	root, _ := newConfigFS(t)
	c := New()
	cc, err := SaveDocument("Rock", "", []byte(`{"Name":"old"}`), Material{}, root, &c)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.WriteDocument(root, cc.Id(), []byte(`{"Name":"new"}`)); err != nil {
		t.Fatal(err)
	}
	if err := root.Rename(cc.Path, "Content/Stone.material"); err != nil {
		t.Fatal(err)
	}
	fresh := New()
	if err := fresh.Build(root); err != nil {
		t.Fatal(err)
	}
	if fresh.SourcePath(cc.Id()) != "Content/Stone.material" || len(fresh.List()) != 1 {
		t.Fatal(fresh.List())
	}
}
