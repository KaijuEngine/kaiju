package project

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets"
)

func TestAlwaysPackageReviewAndArchives(t *testing.T) {
	p := guidProject(t)
	fs := p.FileSystem()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(fs.MkdirAll("build", 0755))
	p.Settings.EntryPointStage = "main"
	guidAsset(t, p, "Stage", "main", `{"Id":"main"}`, "")
	guidWrite(t, p, "database/stock/Face.bin", "metrics")
	guidWrite(t, p, "database/stock/Face.png", "atlas")
	guidAsset(t, p, "Texture", "independent.png", "image", "")
	guidAsset(t, p, "Texture", "unused.png", "image", "")
	guidAsset(t, p, "Texture", "exported.png", "image", "")
	guidAsset(t, p, "Texture", "dependency.png", "image", "")
	add := func(id string) {
		file := "Content/Scenes/UI/" + id + ".stage"
		guidWrite(t, p, file, `{"image":"dependency.png"}`)
		cfg := db.ContentConfig{ID: id, Type: "Stage", Name: id}
		must(db.WriteConfig(file, cfg, fs))
		p.cacheDatabase.IndexCachedContent(db.CachedContent{Path: file, Config: cfg})
	}
	add("nested")
	flag := func(dir string, on bool) {
		m, err := db.ReadManifest(fs, dir)
		must(err)
		m.Defaults.AlwaysPackage = on
		must(db.WriteManifest(fs, dir, m))
	}
	flag("Content/Scenes", true)
	flag("Content/Scenes/UI", true)
	add("future")
	must(p.cacheDatabase.SetAlwaysPackage(fs, []string{"independent.png", "nested"}, true))
	cc, err := p.cacheDatabase.Read("exported.png")
	must(err)
	cc.Config.Export = "Exported"
	must(db.WriteConfig(cc.Path, cc.Config, fs))
	p.cacheDatabase.IndexCachedContent(cc)
	p.Settings.KeepAssets = "nested, Scenes/UI/n*.stage, Face, Face.bin"
	preview := func() AlwaysPackageReview {
		r, err := ReviewAlwaysPackage(fs, &p.cacheDatabase, p.Settings.KeepAssets)
		must(err)
		return r
	}
	// Debug checks use the project-only graph and cannot match stock aliases.
	if _, err := p.packageContent(); err != nil {
		t.Fatal(err)
	}
	r := preview()
	if len(r.Assets) != 5 || len(r.Warnings) != 0 {
		t.Fatalf("unexpected roots %+v", r)
	}
	nested := r.Assets["nested"]
	if nested == nil || !nested.Asset || !slices.Equal(nested.Folders, []string{"Content/Scenes/UI", "Content/Scenes"}) || len(nested.Expressions) != 2 {
		t.Fatalf("overlap %+v", nested)
	}
	if !r.Assets[stockKey("Face.bin")].Stock || r.Assets["exported.png"].Export != "Exported" {
		t.Fatal("missing stock or Go reason")
	}
	for _, web := range []bool{false, true} {
		out := filepath.Join(fs.Name(), "build", "content.dat")
		must(p.packageTarget(nil, nil, out, archiveTarget{web: web}))
		ar, err := assets.NewArchiveDatabase(out, nil)
		must(err)
		for id := range r.Assets {
			if !ar.Exists(strings.TrimPrefix(id, stockKey(""))) {
				t.Errorf("web %t missing %s", web, id)
			}
		}
		if !ar.Exists("dependency.png") || !ar.Exists("Face.png") || ar.Exists("unused.png") {
			t.Errorf("web %t bad dependency closure", web)
		}
		ar.Close()
	}
	must(p.cacheDatabase.SetAlwaysPackage(fs, []string{"nested", "independent.png"}, false))
	flag("Content/Scenes/UI", false)
	r = preview()
	if r.Assets["nested"].Asset || len(r.Assets["nested"].Folders) != 1 || r.Assets["independent.png"] != nil {
		t.Fatalf("removing individual rules %+v", r)
	}
	flag("Content/Scenes", false)
	p.Settings.KeepAssets = "[, missing*, nested"
	r = preview()
	if len(r.Warnings) != 2 || r.Assets["nested"] == nil || r.Assets["future"] != nil {
		t.Fatalf("diagnostics %+v", r)
	}
	if err := p.Package(nil); err == nil || !strings.Contains(err.Error(), "missing*") {
		t.Fatalf("release accepted invalid rules: %v", err)
	}
}

func TestPackageRulePreservesManifest(t *testing.T) {
	p := guidProject(t)
	fs := p.FileSystem()
	guidAsset(t, p, "Texture", "a.png", "pixels", "")
	guidAsset(t, p, "Texture", "b.png", "pixels", "")
	const dir = "Content/Fixtures"
	m, err := db.ReadManifest(fs, dir)
	if err != nil {
		t.Fatal(err)
	}
	a := m.Files["a.png"]
	a.Filter = "Nearest"
	m.Files["a.png"] = a
	if err = db.WriteManifest(fs, dir, m); err != nil {
		t.Fatal(err)
	}
	set := func(enabled bool) error {
		return p.cacheDatabase.SetAlwaysPackage(fs, []string{"a.png", "b.png"}, enabled)
	}
	if err = set(true); err != nil {
		t.Fatal(err)
	}
	m, err = db.ReadManifest(fs, dir)
	if err != nil || !m.Files["a.png"].AlwaysPackage || !m.Files["b.png"].AlwaysPackage || m.Files["a.png"].Filter != "Nearest" {
		t.Fatalf("round trip %+v: %v", m, err)
	}
	delete(m.Files, "b.png")
	if err = db.WriteManifest(fs, dir, m); err != nil {
		t.Fatal(err)
	}
	if err = set(false); err == nil {
		t.Fatal("accepted stale identity")
	}
	m, err = db.ReadManifest(fs, dir)
	if err != nil || !m.Files["a.png"].AlwaysPackage {
		t.Fatal("partial write")
	}
}
