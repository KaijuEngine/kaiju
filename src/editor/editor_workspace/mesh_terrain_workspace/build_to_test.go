package mesh_terrain_workspace

import (
	"reflect"
	"testing"

	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/memento"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
)

type stackStage struct {
	editor_workspace.WorkspaceEditorInterface
	stage editor_stage_view.StageView
}

func (e *stackStage) StageView() *editor_stage_view.StageView { return &e.stage }

func TestTerrainBuildStageFilter(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSegments", "4")
	click("apply")
	ed := &stackStage{WorkspaceEditorInterface: w.ed}
	w.ed = ed
	manager := ed.StageView().Manager()
	var history memento.History
	history.Initialize(16)
	manager.Initialize(w.Host, &history, nil)
	if err := w.profileStack("profileSelection"); err == nil {
		t.Fatal("missing selection accepted")
	}
	point := matrix.Vec3{1000, 1000, 1000}
	root := manager.AddEntityWithId(publish.RootID(w.session.Doc.ID), "Terrain", point)
	root.Transform.SetScale(matrix.Vec3{2, 2, 2})
	marker := manager.AddEntity("Marker", point)
	manager.SelectEntity(marker)
	click("profileSelection")
	if w.stackProfile == nil || w.stackProfile.Total != 1 || w.stackProfile.Bounds == nil || w.stackProfile.Bounds.Max.X() > 1 {
		t.Fatal(w.stackProfile, w.el("status").InnerLabel().Text())
	}
	click("regionStage")
	region := w.view.activeRegion()
	if region == nil || region.bounds == nil || *region.bounds != *w.stackProfile.Bounds || len(region.faces) != 8 {
		t.Fatal("Stage selection did not focus the four central cells", w.el("status").InnerLabel().Text())
	}
	center := *region.bounds
	click("regionClear")
	marker.Transform.SetPosition(point.Scale(2))
	run := inspectorMCP(w)
	inspectorRun(t, run, `t.tool_action{revision=t.inspector().revision,action="profileSelection"}`)
	inspectorRun(t, run, `assert(t.inspector().stackProfile.total==0)`)
	if manager.LastSelected() != marker || len(manager.Selection()) != 1 {
		t.Fatal("profiling changed Stage selection")
	}

	// A selected descendant of another drop belongs to that placement.
	origin := matrix.Vec3{-90, 6, 21}
	id := publish.RootID(w.session.Doc.ID) + "-instance-5f721fc2-13b2-414f-b9cf-bf9ecb1dd40d"
	drop := manager.AddEntityWithId(id, "Terrain", origin)
	drop.Transform.SetScale(matrix.Vec3{2, 2, 2})
	group := manager.AddEntity("Group", origin)
	manager.SetEntityParent(group, drop)
	manager.SetEntityParent(marker, group)
	marker.Transform.SetWorldPosition(origin)
	click("profileSelection")
	click("regionStage")
	region = w.view.activeRegion()
	if w.stackProfile == nil || w.stackProfile.Bounds == nil || *w.stackProfile.Bounds != center || w.stackProfile.Total != 1 {
		t.Fatal("profile did not use the dropped terrain's transform", w.el("status").InnerLabel().Text())
	}
	if region == nil || region.bounds == nil || *region.bounds != center || len(region.faces) != 8 {
		t.Fatal("selection did not use the dropped terrain's transform", w.el("status").InnerLabel().Text())
	}
	manager.SelectEntity(drop)
	if _, err := w.stageSelectionBounds(); err != nil {
		t.Fatal("root and child from the same placement rejected", err)
	}
	manager.SelectEntity(root)
	if _, err := w.stageSelectionBounds(); err == nil {
		t.Fatal("selection across multiple placements accepted")
	}
}

func TestTerrainBuildClusterPreview(t *testing.T) {
	m, err := mt.Grid(16, 16, 16, 16)
	if err != nil {
		t.Fatal(err)
	}
	original := m.Clone()
	for _, tc := range []struct {
		opts    clusterOptions
		reduced bool
	}{
		{clusterOptions{enabled: true, minimum: 1, edge: 2}, true},
		{clusterOptions{enabled: false, minimum: 1, edge: 2}, false},
		{clusterOptions{enabled: true, minimum: 1000, edge: 2}, false},
	} {
		out := cookClusters(t.Context(), m, 256, tc.opts)
		if out.err != nil || len(out.parts) != 2 {
			t.Fatal(out.err, len(out.parts))
		}
		if out.stats.Sections != 2 || out.stats.Max < out.stats.Min || out.stats.Total < out.stats.Max || out.stats.Slowest < 0 || out.stats.Slowest > 1 {
			t.Fatal("invalid section profile", out.stats)
		}
		for _, p := range out.parts {
			if (len(p.Indexes) < 3*256) != tc.reduced || p.VirtualizedGeometry == nil || len(p.Indexes) == 0 {
				t.Fatal("unexpected cluster output", len(p.Indexes))
			}
		}
	}
	if !reflect.DeepEqual(original, m.Clone()) {
		t.Fatal("preview changed accepted geometry")
	}
	w := terrainCameraFixture(t)
	rev := w.session.Revision
	s, err := w.SetTerrainView(map[string]any{"previewSimplify": true, "previewEdgeLength": 2, "previewMinVertices": 128})
	if err != nil || s["previewSimplify"] != true || w.el("previewMinVertices").UI.ToInput().Text() != "128" {
		t.Fatal(s, err)
	}
	if _, err = w.SetTerrainView(map[string]any{"previewSimplify": false, "previewMinVertices": -1}); err == nil || !w.view.cook.options.enabled {
		t.Fatal("partially applied invalid view options")
	}
	w.el("previewSimplify").UI.ExecuteEvent(ui.EventTypeClick)
	s, err = w.TerrainView()
	if err != nil || s["previewSimplify"] != false || w.session.Revision != rev {
		t.Fatal("artist toggle did not persist in view", s, err)
	}
}

func TestTerrainBuildToInspector(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSegments", "4")
	click("apply")
	submit("docSectionTriangleLimit", "7")
	w.selectTool("heightSculpt")
	click("apply")
	click("apply")
	h := inspectorMCP(w)
	run := func(script string) { t.Helper(); inspectorRun(t, h, script) }
	click("profileStack")
	run(`local p=t.inspector().stackProfile
	assert(p.total==3 and p.rows[2].layer==2 and p.rows[2].operation==1)`)
	w.el("profileRows").UI.ToSelect().PickOptionWithoutEvent(1)
	click("profileLoad")
	if !w.loaded || w.session.Active != 1 || w.operation != 0 {
		t.Fatal("profile selection did not load operation")
	}
	run(`t.tool_action{revision=t.inspector().revision,action="clearProfile"}`)
	if w.stackProfile != nil {
		t.Fatal("stale profile")
	}
	run(`local d=t.current()
	assert(d.sectionTriangleLimit==7)
	local p=t.inspect{detail="build",layer=2,index=1}.detail
	assert(p.build.changedFaces>0 and p.build.operation==1 and p.build.layer==2 and p.build.milliseconds>=0)
	t.set_tool{revision=t.inspector().revision,layer=2,operation=1}`)
	revision := w.session.Revision
	click("buildOperation")
	if w.stackBuild == nil || w.stackBuild.Operation != 1 || w.preview == nil {
		t.Fatal(w.el("status").InnerLabel().Text())
	}
	if w.CheckSave(false) == nil || w.CheckSave(true) == nil || w.CheckCompile() == nil || w.apply() == nil {
		t.Fatal("build preview could be committed")
	}
	run(`local i=t.inspector()
	assert(i.previewAction=="buildOperation" and i.build.layer==2 and i.build.operation==1)
	assert(#t.trial().layers[2].operations==2)
	t.tool_action{revision=i.revision,action="buildBounds"}`)
	run(`assert(t.inspector().buildBounds)
	t.tool_action{revision=t.inspector().revision,action="buildLayer"}`)
	if w.stackBuild.Operation != 0 {
		t.Fatal("layer did not include all operations")
	}
	click("muteOperation")
	run(`local i=t.inspector()
	assert(i.previewAction=="muteOperation" and i.build.muted)
	assert(not t.current().layers[2].operations[1].hidden)`)
	click("buildReturn")
	if w.preview != nil || w.stackBuild != nil || revision != w.session.Revision || w.CheckSave(false) != nil {
		t.Fatal("discard changed source")
	}
	if err := w.Save(); err != nil {
		t.Fatal(err)
	}
	opened, err := mt.Open(w.ed.ProjectFileSystem().Root, w.session.Path)
	if err != nil || opened.Doc.SectionTriangleLimit != 7 || len(opened.Layer(1).Operations) != 2 {
		t.Fatal("truncated source", err)
	}
	w.layerAction("add")
	if err := w.buildTo("buildOperation"); err == nil {
		t.Fatal("empty layer accepted operation")
	}
	w.session.Active = 1
	w.showLayers()
	w.el("moveTarget").UI.ToSelect().PickOptionWithoutEvent(2)
	click("moveOperation")
	if w.session.Active != 2 || len(w.session.Layer(1).Operations) != 1 || len(w.session.Layer(2).Operations) != 1 {
		t.Fatal("move failed", w.el("status").InnerLabel().Text())
	}
	w.Undo()
	if w.session.Active != 1 || len(w.session.Layer(1).Operations) != 2 {
		t.Fatal("move undo failed")
	}
}
