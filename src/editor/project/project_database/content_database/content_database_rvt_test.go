package content_database

import (
	"testing"

	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestRVTContentImport(t *testing.T) {
	root, dir := newConfigFS(t)
	cache := New()
	cfg := vt.DefaultAsset()
	cfg.Layout = vt.LayoutExtended
	valid, err := vt.EncodeAsset(cfg)
	if err != nil {
		t.Fatal(err)
	}
	bad := []byte(`{"version":1,"tileSize":0}`)
	writeFile(t, dir, "Imports/Bad.rvt", bad)
	if _, err := PlanProjectImport(root, "Imports/Bad.rvt", ""); err == nil {
		t.Fatal("accepted an invalid RVT")
	}
	if _, err := Import(root.FullPath("Imports/Bad.rvt"), root, &cache, ""); err == nil || root.FileExists("Content/Bad.rvt") {
		t.Fatal("copied invalid RVT", err)
	}
	writeFile(t, dir, "Imports/Valley.rvt", valid)
	plan, err := PlanProjectImport(root, "Imports/Valley.rvt", "")
	if err != nil || plan.Kind != "RVT" {
		t.Fatal(plan, err)
	}
	imports, err := Import(root.FullPath("Imports/Valley.rvt"), root, &cache, "")
	if err != nil || len(imports) != 1 {
		t.Fatal(imports, err)
	}
	id := imports[0].Id
	if cache.WriteDocument(root, id, bad) == nil {
		t.Fatal("overwrote valid RVT with invalid settings")
	}
	fresh, err := ReadSources(root)
	if err != nil {
		t.Fatal(err)
	}
	cc, err := fresh.Read(id)
	if err != nil || cc.Config.Type != "RVT" || cc.Path != cc.ContentPath() {
		t.Fatal(cc, err)
	}
	if _, err := Reimport(id, root, &cache); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, cc.Path, bad)
	if _, err := Reimport(id, root, &cache); err == nil {
		t.Fatal("accepted corrupt RVT during reimport")
	}
}
