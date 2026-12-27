// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"reflect"
	"testing"

	"kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/ui"
)

func setPreviewTargets(t *testing.T, w *Workspace, ids [4]string) {
	t.Helper()
	if err := w.session.Edit(func(d *mesh_terrain.Document) error {
		d.RuntimeVirtualTexture = ids[0]
		copy(d.AdditionalVirtualTextures[:], ids[1:])
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w.view.refresh()
}

func TestTerrainRVTTargetCameraAndMCP(t *testing.T) {
	w := terrainCameraFixture(t)
	setPreviewTargets(t, w, [4]string{"ground", "", "rock", "soil"})
	profile, revision := w.session.Doc.BuildProfile(), w.session.Revision
	w.el("camera").UI.ExecuteEvent(ui.EventTypeClick)
	row := w.el("cameraRVTTargetRow")
	if !row.HasClass("hidden") {
		t.Fatal("RVT picker shown in Shaded mode")
	}
	h := inspectorMCP(w)
	inspectorRun(t, h, `local v=t.view()
		assert(v.rvtTarget==1 and v.rvtTargets[1]=="ground" and v.rvtTargets[2]=="" and v.rvtTargets[3]=="rock")
		t.set_view{mode="RVT",rvtTarget=3}`)
	picker := w.el("cameraRVTTarget").UI.ToSelect()
	if row.HasClass("hidden") || picker.Value() != "3" || picker.Name() != "3. rock" {
		t.Fatalf("camera did not select slot 3, got %q", picker.Name())
	}
	v := &w.view
	v.cook.mode, v.cook.rvtAsset, v.cook.source, v.cook.revision = rvtView, "rock", w.session, revision
	if !v.currentCook(w.session, nil) {
		t.Fatal("selected projection rejected its own cook")
	}
	picker.PickOptionByLabel("4")
	if v.currentCook(w.session, nil) {
		t.Fatal("previous projection cook survived a target switch")
	}
	inspectorRun(t, h, `local v=t.view()
		assert(v.rvtTarget==4 and v.runtimeVirtualTexture=="soil")`)
	before, _ := w.TerrainView()
	for _, bad := range []any{nil, 0, 2, 3.1, 5, "3"} {
		if _, err := w.SetTerrainView(map[string]any{"mode": "Shaded", "rvtTarget": bad, "zoom": 77}); err == nil {
			t.Fatalf("accepted invalid target %v", bad)
		}
	}
	after, err := w.TerrainView()
	if err != nil || after["mode"] != "RVT" || after["rvtTarget"] != 4 || before["zoom"] != after["zoom"] {
		t.Fatalf("invalid target changed the view %+v, %v", after, err)
	}
	if !reflect.DeepEqual(profile, w.session.Doc.BuildProfile()) || revision != w.session.Revision {
		t.Fatal("changing preview target edited the terrain")
	}
}

func TestTerrainRVTTargetProfileAndDocument(t *testing.T) {
	w := terrainCameraFixture(t)
	check := func(slot int, id string) {
		t.Helper()
		info, err := w.TerrainView()
		if err != nil || info["rvtTarget"] != slot || info["runtimeVirtualTexture"] != id {
			t.Fatalf("want target %d %q, got %+v, %v", slot, id, info, err)
		}
	}
	setPreviewTargets(t, w, [4]string{"ground", "soil"})
	if err := w.session.EditBuildProfile("add", "Default"); err != nil {
		t.Fatal(err)
	}
	setPreviewTargets(t, w, [4]string{"rock", "", "soil"})
	if _, err := w.SetTerrainView(map[string]any{"mode": "RVT", "rvtTarget": 3}); err != nil {
		t.Fatal(err)
	}
	check(3, "soil")
	if err := w.session.EditBuildProfile("load", "Default"); err != nil {
		t.Fatal(err)
	}
	w.view.refresh()
	check(2, "soil")
	setPreviewTargets(t, w, [4]string{"ground", "rock"})
	check(1, "ground")
	setPreviewTargets(t, w, [4]string{"ground", "soil"})
	check(1, "ground")
	next, err := mesh_terrain.New("Other", w.session.Mesh)
	if err != nil {
		t.Fatal(err)
	}
	w.session = next
	setPreviewTargets(t, w, [4]string{"soil", "ground"})
	check(1, "soil")
	setPreviewTargets(t, w, [4]string{})
	check(0, "")
}
