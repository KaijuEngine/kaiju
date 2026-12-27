// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"slices"
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
)

func TestTerrainFoliageRVTPreviewTargets(t *testing.T) {
	w, click, _ := inspectorControls(t)
	h := inspectorMCP(w)
	inspectorRun(t, h, `local d=t.current()
		d=t.patch{revision=d.revision,edits={
			{op="tool",tool="rectangle",size={8,1,8},segments=8},
			{op="foliage",species={name="Oak",mesh="plane",runtimeVirtualTexture="plant",
				additionalVirtualTextures={"bark","","soil"},mainPass="never"}},
			{op="editFoliage",index=1,edit={action="single",center={1,0,1}}},
			{op="foliage",species={name="Pine",mesh="plane",runtimeVirtualTexture="soil",
				additionalVirtualTextures={"pine","plant"},mainPass="from-volume"}},
			{op="editFoliage",index=2,edit={action="single",center={-1,0,-1}}}
		}}
		t.apply{revision=d.revision}`)
	v := &w.view
	v.mode = normals
	if v.cycleDisplay() != "RVT" {
		t.Fatal("foliage-only document skipped RVT")
	}
	inspectorRun(t, h, `local v=t.view()
		assert(v.rvtTarget==5 and v.runtimeVirtualTexture=="plant" and v.foliageMainPass==1 and v.rvtFoliageWriters==2)`)
	setPreviewTargets(t, w, [4]string{"soil", "", "grass"})
	ids := rvtOutputs(w.session)
	if !slices.Equal(ids, []string{"soil", "", "grass", "", "plant", "bark", "pine"}) {
		t.Fatalf("unexpected writer slots: %q", ids)
	}
	revision := w.session.Revision
	click("camera")
	picker := w.el("cameraRVTTarget").UI.ToSelect()
	picker.PickOptionByLabel("6")
	inspectorRun(t, h, `local v=t.view()
		assert(v.rvtTarget==6 and v.rvtFoliageWriters==1 and v.runtimeVirtualTexture=="bark")
		t.set_view{rvtTarget=7}`)
	if picker.Value() != "7" || w.session.Revision != revision {
		t.Fatal("changing projection edited the terrain or picker is stale")
	}
	inspectorRun(t, h, `local d=t.current()
		d=t.patch{revision=d.revision,edits={{op="foliage",index=2,species={additionalVirtualTextures={"plant"}}}}}
		t.apply{revision=d.revision}`)
	inspectorRun(t, h, `local v=t.view() assert(v.rvtTarget==1 and v.runtimeVirtualTexture=="soil" and v.rvtFoliageWriters==2)`)
	click("tabFoliage")
	w.el("plantMainPass").UI.ToSelect().PickOptionByLabel("always")
	w.el("cameraMode").UI.ToSelect().PickOptionByLabel("Shaded")
	inspectorRun(t, h, `assert(t.view().foliageMainPass==2)`)
	w.el("camera").UI.ExecuteEvent(ui.EventTypeClick)
}

func TestTerrainFoliageRVTPreviewRegion(t *testing.T) {
	v := &terrainViewport{w: &Workspace{}}
	region := matrix.Vec3MinMax{Min: matrix.Vec3{-2, -2, -2}, Max: matrix.Vec3{2, 2, 2}}
	v.region = &workspaceRegion{bounds: &region}
	s := &mt.Session{Doc: mt.Document{Foliage: []mt.Foliage{
		{RuntimeVirtualTexture: "shared", MainPass: "never"}, {MainPass: "never"},
	}}, Placements: []mt.Placement{
		{Species: 0, Position: matrix.Vec3{1, 0, 1}, Scale: matrix.Vec3{2, 3, 4}},
		{Species: 0, Position: matrix.Vec3{4, 0, 1}, Scale: matrix.Vec3One()},
		{Species: 1, Position: matrix.Vec3{1, 0, 1}, Scale: matrix.Vec3One()},
	}}
	visible, writers := v.plantCounts(s, "shared")
	if visible != 1 || writers != 1 {
		t.Fatalf("visible %d, writers %d", visible, writers)
	}
	groups := v.plantModels(s, []bool{true, false})
	if len(groups[0]) != 1 || len(groups[1]) != 0 || groups[0][0].TransformPoint(matrix.Vec3One()) != (matrix.Vec3{3, 3, 5}) {
		t.Fatal("projection did not keep placement scale or regional filtering", groups)
	}
}
