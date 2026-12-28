package mesh_terrain_workspace

import (
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestTerrainFoliageRVTInspector(t *testing.T) {
	w, click, submit := inspectorControls(t)
	root := w.ed.ProjectFileSystem().Root
	if err := root.MkdirAll("Content", 0755); err != nil {
		t.Fatal(err)
	}
	raw, err := vt.EncodeAsset(vt.DefaultAsset())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"fern", "moss"} {
		path := "Content/" + name + ".rvt"
		if err := root.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		w.ed.Cache().IndexCachedContent(db.CachedContent{Path: path, Config: db.ContentConfig{Type: "RVT", ID: name, Name: name}})
	}
	h := inspectorMCP(w)
	inspectorRun(t, h, `local d=t.current()
 local p=t.patch{revision=d.revision, edits={
 {op="tool",tool="rectangle",size={5,1,5},segments=2},
 {op="foliage",species={name="Fern",mesh="plane",runtimeVirtualTexture="fern",additionalVirtualTextures={"moss"},mainPass="never",sortPriority=8,skipMips=2,minCoverage=3}}}}
 t.apply{revision=p.revision}`)
	click("tabFoliage")
	inspectorRun(t, h, `local s=t.inspector().speciesSettings
 assert(s.runtimeVirtualTexture=="fern" and s.additionalVirtualTextures[1]=="moss")
 assert(s.mainPass=="never" and s.sortPriority==8 and s.skipMips==2 and s.minCoverage==3)`)
	if w.el("plantRVT").InnerLabel().Text() != "fern" || w.el("plantMainPass").UI.ToSelect().Value() != "never" {
		t.Fatal("missing RVT settings")
	}
	submit("plantSortPriority", "12")
	click("plantRVTClear")
	if w.session.Doc.Foliage[0].RVTTargets() != ([4]string{}) {
		t.Fatal("clear did not reset targets")
	}
	w.applyAsset("plantRVT", "moss")
	w.applyAsset("plantRVT2", "fern")
	w.applyAsset("plantRVT3", "missing")
	if err := w.Save(); err != nil {
		t.Fatal(err)
	}
	s, err := mt.Open(root, w.session.Path)
	if err != nil {
		t.Fatal(err)
	}
	f := s.Doc.Foliage[0]
	if f.RVTTargets() != ([4]string{"moss", "fern"}) || f.SortPriority != 12 || f.SkipMips != 2 || f.MinCoverage != 3 || f.MainPass != "never" {
		t.Fatal(f)
	}
}
