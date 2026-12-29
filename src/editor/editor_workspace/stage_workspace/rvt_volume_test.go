package stage_workspace

import (
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine_entity_data/content_id"
	materialData "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestRVTStageInspectorAndFit(t *testing.T) {
	w, base := newHierarchyWorkspace(t)
	ed := &motionDropEditor{propertyEditor: base}
	ed.project.LoadBuiltInBindings()
	w.ed = ed
	cc := db.CachedContent{Path: "Content/Meadow.rvt", Config: db.ContentConfig{ID: "grass", Type: "RVT", Name: "Meadow"}}
	ed.Cache().IndexCachedContent(cc)
	data, err := vt.EncodeAsset(vt.DefaultAsset())
	if err != nil {
		t.Fatal(err)
	}
	w.Host.AssetDatabase().Cache("grass", data)
	w.UiMan.Init(w.Host)
	w.detailsDoc, err = markup.DocumentFromHTMLAssetWithCSS(&w.UiMan, "editor/ui/workspace/stage_workspace_details.go.html", ":root { --ed-menu-bar-height: 0px; --ed-status-bar-height: 0px; }", nil, w.detailsUI.setupFuncs(), nil)
	if err != nil {
		t.Fatal(err)
	}
	w.detailsUI.setup(w)
	w.detailsUI.open()
	w.spawnBoundAsset(&cc, matrix.Vec3{2, 0, 0}, materialData.RVTVolumeKey())
	m := w.stageView.Manager()
	if len(m.List()) != 1 {
		t.Fatal("missing RVTVolume")
	}
	volume := m.List()[0]
	read := func() materialData.RVTVolume {
		return *volume.DataBindingsByKey(materialData.RVTVolumeKey())[0].BoundData.(*materialData.RVTVolume)
	}
	original := read()
	m.SelectEntity(volume)
	if options := w.rvtFitOptions(nil); len(options) != 1 || options[0].Label != "Bake RVT low mips…" {
		t.Fatal("missing volume bake action", options)
	}
	if original.Asset != content_id.RVT("grass") || original.Minimum[0] != -30 || !original.Enabled {
		t.Fatal(original)
	}
	found := false
	for _, row := range w.detailsUI.boundEntityDataList.Children[1].Children[1].Children {
		picker := row.Children[8].Children[0]
		if picker.Attribute("data-type") == "RVT" && picker.InnerLabel().Text() == "Meadow" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("RVT content picker did not resolve the asset")
	}
	group := w.detailsUI.boundEntityDataList.Children[1]
	input, _ := w.detailsDoc.GetElementById("componentSearch")
	funcs := w.detailsUI.setupFuncs()
	search := func(q string) {
		input.UI.ToInput().SetTextWithoutEvent(q)
		funcs["filterComponents"](input)
	}
	funcs["togglePropertyGroup"](group.Children[0].Children[0])
	search("unknown field")
	if group.UI.IsActive() {
		t.Fatal("no-match search kept component")
	}
	search("MiNiMuM")
	visible := 0
	for _, row := range group.Children[1].Children {
		if row.UI.IsActive() {
			visible++
		}
	}
	if visible != 1 || !group.UI.IsActive() || !group.Children[1].UI.IsActive() {
		t.Fatalf("expected only the minimum field, got %d", visible)
	}
	search("")
	if !group.UI.IsActive() || group.Children[1].UI.IsActive() {
		t.Fatal("clearing search lost collapsed state")
	}
	m.ClearSelection()
	target := m.AddEntity("Rock", matrix.Vec3{8, 0, 0})
	target.StageData.Description.Mesh = string(rendering.PrimitiveMeshTexturableCube)
	m.SelectEntity(target)
	if len(w.rvtFitOptions(nil)) != 1 {
		t.Fatal("missing fit to selection action")
	}
	if err := w.fitRVT(volume.StageData.Description.Id, []string{target.StageData.Description.Id}, ""); err != nil {
		t.Fatal(err)
	}
	after := read()
	if after.Minimum[0] != 6.5 || after.Maximum[0] != 9.5 || after.Asset != original.Asset {
		t.Fatal(after)
	}
	ed.History().Undo()
	if read() != original {
		t.Fatal("fit undo", read())
	}
	ed.History().Redo()
	if read() != after {
		t.Fatal("fit redo", read())
	}
}
