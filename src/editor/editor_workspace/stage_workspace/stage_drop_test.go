package stage_workspace

import (
	"testing"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/memento"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine_entity_data/content_id"
	motion "kaijuengine.com/engine_entity_data/engine_entity_data_motion"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type terrainDropEditor struct {
	*propertyEditor
	project project.Project
	view    *editor_stage_view.StageView
	events  editor_events.EditorEvents
}

func (e *terrainDropEditor) Project() *project.Project                           { return &e.project }
func (e *terrainDropEditor) ProjectFileSystem() *pfs.FileSystem                  { return e.project.FileSystem() }
func (e *terrainDropEditor) Cache() *content_database.Cache                      { return e.project.CacheDatabase() }
func (e *terrainDropEditor) StageView() *editor_stage_view.StageView             { return e.view }
func (e *terrainDropEditor) Events() *editor_events.EditorEvents                 { return &e.events }
func (e *terrainDropEditor) Workspace(string) (editor_workspace.Workspace, bool) { return nil, false }

func TestStageTerrainDrop(t *testing.T) {
	w, base := newHierarchyWorkspace(t)
	ed := &terrainDropEditor{propertyEditor: base, view: w.stageView}
	w.ed = ed
	var err error
	*ed.ProjectFileSystem(), err = pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files := ed.ProjectFileSystem()
	t.Cleanup(func() { files.Close() })
	for _, folder := range []string{pfs.DatabaseFolder, pfs.ContentFolder} {
		if err := files.MkdirAll(folder, 0755); err != nil {
			t.Fatal(err)
		}
	}
	*ed.Cache() = content_database.New()
	ed.project.LoadBuiltInBindings()
	grid, err := mt.Grid(2, 2, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	s, err := mt.New("Plateau", grid)
	if err != nil {
		t.Fatal(err)
	}
	cc, err := content_database.SaveTerrain(files, ed.Cache(), s, "")
	if err != nil {
		t.Fatal(err)
	}
	// Serve the compiled section to the headless Stage as soon as the
	// Content notification arrives, just as the project database would.
	host := w.Host
	*host.MeshCache() = rendering.NewMeshCache(nil, host.AssetDatabase())
	*host.MaterialCache() = rendering.NewMaterialCache(nil, host.AssetDatabase())
	host.MaterialCache().AddMaterial(&rendering.Material{Id: assets.MaterialDefinitionPBROpaque,
		Shader: rendering.NewShader(rendering.ShaderDataCompiled{Name: "basic"})})
	ed.events.OnContentAdded.Add(func(ids []string) {
		for _, id := range ids {
			entry, err := ed.Cache().Read(id)
			if err != nil {
				t.Fatal(err)
			}
			data, err := files.ReadFile(entry.ContentPath())
			if err != nil {
				t.Fatal(err)
			}
			host.AssetDatabase().Cache(id, data)
		}
	})
	camera := w.stageView.Camera()
	camera.SetViewportBounds(0, 0, 1280, 720)
	camera.SetModeForRenderView(editor_controls.EditorCameraModeTop, host)
	mouse := &host.Window.Mouse
	mouse.SetPosition(930, 480, 1280, 720)
	want, _ := w.contentDropTarget(mouse)
	man := w.stageView.Manager()
	ed.History().BeginTransaction()
	w.spawnContentAtMouse(&cc, mouse)
	if !ed.History().IsInTransaction() || len(man.List()) != 0 {
		t.Fatal("terrain drop joined an active Stage edit")
	}
	ed.History().RollbackTransaction()
	w.spawnContentAtMouse(&cc, mouse)
	root := man.LastSelected()
	if root == nil || root.StageData.Description.Id != publish.RootID(s.Doc.ID) || root.Transform.Position() != want || len(root.Children) == 0 {
		t.Fatalf("expected a selected terrain hierarchy at %v, got %+v", want, man.Snapshot())
	}
	if !ed.History().HasPendingChanges() || s.CheckSaved(files.Root) != nil {
		t.Fatal("the Stage should be dirty and the terrain source unchanged")
	}
	ed.History().Undo()
	if len(man.List()) != 0 {
		t.Fatal("undo did not remove the entire dropped terrain")
	}
	ed.History().Redo()
	count := len(man.List())
	if count < 2 {
		t.Fatal("redo lost terrain sections")
	}
	if err := files.Remove(cc.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := editor_workspace.DropMeshTerrain(ed, &cc, want); err == nil || len(man.List()) != count || ed.History().IsInTransaction() {
		t.Fatal("a deleted source should cancel placement without disturbing the Stage")
	}
}

type motionDropEditor struct {
	*propertyEditor
	project  project.Project
	view     motionDropView
	selected string
}

type motionDropView struct {
	editor_workspace.Workspace
	opened string
}

func (v *motionDropView) OpenAsset(id string)               { v.opened = id }
func (e *motionDropEditor) SelectWorkspace(id string) error { e.selected = id; return nil }
func (e *motionDropEditor) Workspace(id string) (editor_workspace.Workspace, bool) {
	return &e.view, id == "motion" && e.selected == id
}

func (e *motionDropEditor) Project() *project.Project      { return &e.project }
func (e *motionDropEditor) Cache() *content_database.Cache { return e.project.CacheDatabase() }

func TestMotionStageDrop(t *testing.T) {
	w, base := newHierarchyWorkspace(t)
	banner := []byte(`{"version":1,"width":320,"height":180,"duration":2,
		"parameters":{"radius":{"type":"number","default":4,"min":1,"max":8},"title":{"type":"text","default":"A"},"ink":{"type":"color","default":"#0066ff"}},
		"shapes":[{"id":"dot","type":"circle","radius":{"param":"radius"},"fill":{"param":"ink"}}]}`)
	w.Host.AssetDatabase().Cache("banner", banner)
	w.Host.AssetDatabase().Cache("alert", []byte(`{"version":1,"width":320,"height":180,"duration":1,"shapes":[]}`))
	ed := &motionDropEditor{propertyEditor: base}
	ed.project.LoadBuiltInBindings()
	w.ed = ed
	cc := content_database.CachedContent{
		Path:   "Content/Banner.kmotion",
		Config: content_database.ContentConfig{ID: "banner", Type: "Motion", Name: "Banner"},
	}
	ed.Cache().IndexCachedContent(cc)
	w.UiMan.Init(w.Host)
	var err error
	w.detailsDoc, err = markup.DocumentFromHTMLAssetWithCSS(&w.UiMan, "editor/ui/workspace/stage_workspace_details.go.html",
		":root { --ed-menu-bar-height: 0px; --ed-status-bar-height: 0px; }", nil, w.detailsUI.setupFuncs(), nil)
	if err != nil {
		t.Fatal(err)
	}
	w.detailsUI.setup(w)
	w.detailsUI.open()
	camera := w.stageView.Camera()
	camera.SetViewportBounds(0, 0, 1280, 720)
	camera.SetModeForRenderView(editor_controls.EditorCameraMode2d, w.Host)
	mouse := hid.NewMouse()
	mouse.SetPosition(640, 360, 1280, 720)
	w.spawnContentAtMouse(&cc, &mouse)
	man := w.stageView.Manager()
	if len(man.List()) != 1 {
		t.Fatal("missing Motion entity")
	}
	entries := man.List()[0].DataBindingsByKey(motion.BindingKey())
	if len(entries) != 1 {
		t.Fatal("missing Motion component")
	}
	config := entries[0].BoundData.(*motion.MotionEntityData)
	if config.Id != content_id.Motion("banner") || config.Speed != 1 || !config.Autoplay {
		t.Fatal(config)
	}
	rows := w.detailsUI.boundEntityDataList.Children[1].Children[1].Children
	id := rows[0].Children[8].Children[0]
	if id.Attribute("data-type") != "Motion" || id.InnerLabel().Text() != "Banner" {
		t.Fatal("asset picker did not resolve Motion ID")
	}
	id.UI.ExecuteEvent(ui.EventTypeRightClick)
	if ed.view.opened != "banner" {
		t.Fatal("Motion asset field did not open Motion FX")
	}
	ed.Cache().IndexCachedContent(content_database.CachedContent{
		Path:   "Content/Alert.kmotion",
		Config: content_database.ContentConfig{ID: "alert", Type: "Motion", Name: "Alert"},
	})
	windowing.SetDragData(StageDragContent{id: "alert"})
	w.detailsUI.contentIdDrop(id)
	if config.Id != "alert" {
		t.Fatal("asset drop did not update the component")
	}
	for _, button := range w.detailsUI.boundEntityDataList.Children[1].Children[0].Children[1].Children {
		if button.HasClass("motionButton") && button.UI.IsActive() {
			button.UI.ExecuteEvent(ui.EventTypeClick)
		}
	}
	if ed.view.opened != "alert" {
		t.Fatal("Open in Motion FX did not follow the edited binding")
	}
	ed.History().Undo()
	rows = w.detailsUI.boundEntityDataList.Children[1].Children[1].Children
	id = rows[0].Children[8].Children[0]
	if config.Id != "banner" || id.InnerLabel().Text() != "Banner" {
		t.Fatal("asset undo did not restore the original binding")
	}
	if config.Output != "screen" || rows[6].UI.IsActive() {
		t.Fatal("screen playback showed texture controls")
	}
	rows[5].Children[7].Children[0].UI.ToSelect().PickOptionByLabel("texture")
	rows = w.detailsUI.boundEntityDataList.Children[1].Children[1].Children
	if config.Output != "texture" || !rows[6].UI.IsActive() || config.Width != 1024 || config.Height != 512 {
		t.Fatal("texture controls not restored", config)
	}
	width := rows[6].Children[1].Children[0].UI
	width.ToInput().SetTextWithoutEvent("256")
	width.ExecuteEvent(ui.EventTypeChange)
	if config.Width != 256 {
		t.Fatal("texture width did not change", config)
	}
	ed.History().Undo()
	ed.History().Undo()
	rows = w.detailsUI.boundEntityDataList.Children[1].Children[1].Children
	if config.Output != "screen" || config.Width != 1024 || rows[6].UI.IsActive() {
		t.Fatal("undo of output mode failed", config)
	}
	input := rows[2].Children[1].Children[0].UI
	input.ToInput().SetTextWithoutEvent("2")
	input.ExecuteEvent(ui.EventTypeChange)
	if config.Speed != 2 {
		t.Fatal("inspector did not apply speed")
	}
	if len(rows) != len(entries[0].Fields)+3 {
		t.Fatalf("expected three Motion parameters, got %d rows", len(rows))
	}
	ink, radius, title := rows[len(rows)-3], rows[len(rows)-2], rows[len(rows)-1]
	if ink.Attribute("data-motion") != "color" || radius.Attribute("data-motion") != "number" || title.Attribute("data-motion") != "text" {
		t.Fatal("missing typed parameter controls")
	}
	number := radius.Children[1].Children[0].UI
	number.ToInput().SetTextWithoutEvent("25")
	number.ExecuteEvent(ui.EventTypeSubmit)
	if config.Parameters != "" || number.ToInput().Text() != "4" {
		t.Fatal("out-of-bounds parameter committed")
	}
	number.ToInput().SetTextWithoutEvent("6")
	number.ExecuteEvent(ui.EventTypeSubmit)
	if config.Parameters != `{"radius":6}` {
		t.Fatal("expected sparse override", config.Parameters)
	}
	reset := radius.Children[len(radius.Children)-1]
	reset.UI.ExecuteEvent(ui.EventTypeClick)
	if config.Parameters != "" {
		t.Fatal("reset failed", config.Parameters)
	}
	ed.History().Undo()
	text := title.Children[1].Children[0].UI
	text.ToInput().SetTextWithoutEvent("B")
	text.ExecuteEvent(ui.EventTypeSubmit)
	color := ink.Children[6].Children[0]
	setColorField(color, matrix.ColorRed())
	w.detailsUI.commonChangeData(color, false)
	h := engine.NewHost("play", nil, assets.NewMockDB(map[string][]byte{"banner": banner}))
	e := h.NewEntity()
	config.Init(e, h)
	h.AdvanceSimulation(.25)
	if p := motion.PlayerFor(e); p == nil || p.Time() != .5 {
		t.Fatal("playback did not respect inspector speed", p)
	}
	if params := motion.PlaybackFor(e).Parameters(); params["radius"] != float64(6) || params["ink"] != "#ff0000ff" || params["title"] != "B" {
		t.Fatal(params)
	}
	h.DestroyEntity(e)
	h.AdvanceSimulation(0)
	for range 3 {
		ed.History().Undo()
	}
	if config.Parameters != "" {
		t.Fatal("undo did not restore asset defaults", config.Parameters)
	}
	ed.History().Undo()
	if config.Speed != 1 {
		t.Fatal("undo did not restore speed")
	}
	restored := h.NewEntity()
	config.Init(restored, h)
	h.AdvanceSimulation(.25)
	if p := motion.PlayerFor(restored); p == nil || p.Time() != .25 {
		t.Fatal("undo did not restore playback timing", p)
	}
	h.DestroyEntity(restored)
	h.AdvanceSimulation(0)
	ed.History().Undo()
	if len(man.List()) != 0 {
		t.Fatal("undo did not remove dropped Motion")
	}
}

func TestSVGStageDrop(t *testing.T) {
	const id = "heart-id"
	for _, tc := range []struct {
		mode     editor_controls.EditorCameraMode
		material string
		scale    matrix.Vec3
	}{
		{editor_controls.EditorCameraMode2d, assets.MaterialDefinitionUnlitTransparent, matrix.Vec3{1, 2, 1}},
		{editor_controls.EditorCameraMode3d, assets.MaterialDefinitionBasicTransparent, matrix.Vec3{1, 1, 2}},
	} {
		t.Run(tc.material, func(t *testing.T) {
			w, ed := newHierarchyWorkspace(t)
			h := w.Host
			source := assets.NewMockDB(map[string][]byte{
				id: []byte(`<svg viewBox="0 0 12 24"><rect width="12" height="24" fill="red"/></svg>`),
			})
			*h.TextureCache() = rendering.NewTextureCache(nil, source)
			*h.MeshCache() = rendering.NewMeshCache(nil, source)
			*h.MaterialCache() = rendering.NewMaterialCache(nil, source)
			root := h.MaterialCache().AddMaterial(&rendering.Material{Id: tc.material})
			camera := w.stageView.Camera()
			camera.SetViewportBounds(0, 0, 1280, 720)
			camera.SetModeForRenderView(tc.mode, h)
			mouse := hid.NewMouse()
			mouse.SetPosition(640, 360, 1280, 720)
			cc := content_database.CachedContent{
				Path:   "Content/Heart.svg",
				Config: content_database.ContentConfig{ID: id, Type: "SVG", Name: "Heart"},
			}
			w.spawnContentAtMouse(&cc, &mouse)
			man := w.stageView.Manager()
			if len(man.List()) != 1 {
				t.Fatalf("drop created %d entities", len(man.List()))
			}
			entity := man.List()[0]
			desc := entity.StageData.Description
			if desc.Material != tc.material || len(desc.Textures) != 1 || desc.Textures[0] != id || entity.Transform.Scale() != tc.scale {
				t.Fatalf("drop material=%s textures=%v scale=%v", desc.Material, desc.Textures, entity.Transform.Scale())
			}
			tex, ok := h.TextureCache().Find(id, textures.TextureFilterLinear)
			if !ok || tex.Width != 12 || tex.Height != 24 || len(root.Instances) != 1 {
				t.Fatalf("expected one 12x24 cached material instance for %s", id)
			}
			for _, instance := range root.Instances {
				if len(instance.Textures) != 1 || instance.Textures[0] != tex {
					t.Fatal("drop bypassed the project texture cache")
				}
			}
			source.AddFile(id, []byte(`<svg width="30" height="10"><rect width="30" height="10"/></svg>`))
			if err := h.TextureCache().ReloadTexture(id, textures.TextureFilterLinear); err != nil || tex.Width != 30 || tex.Height != 10 {
				t.Fatalf("reimport did not refresh bound texture: %v", err)
			}
			ed.History().Undo()
			if len(man.List()) != 0 {
				t.Fatal("undo did not remove the dropped SVG")
			}
			w.spawnContentAtPosition(&cc, matrix.Vec3Zero())
			if len(man.List()) != 1 || len(root.Instances) != 1 {
				t.Fatal("double-click placement did not reuse texture")
			}
			ed.History().Undo()

			// A native drop over the viewport uses the event location even
			// when the last mouse sample was outside the pane.
			w.stageViewport.area = stageWorkspaceUIBounds{left: 120, top: 60, width: 800, height: 400}
			camera.SetViewportBounds(120, 60, 800, 400)
			h.Window.Mouse.SetPosition(100, 20, 1280, 720)
			mouse.SetPosition(620, 315, 1280, 720)
			want, _ := w.contentDropTarget(&mouse)
			w.DropImportedSVG(&cc, 620, 315) // closed
			w.isOpen = true
			w.DropImportedSVG(&cc, 119, 315) // sidebar
			w.DropImportedSVG(&cc, 620, 460) // content shelf
			w.live.state = "streaming"
			w.DropImportedSVG(&cc, 620, 315)
			w.live.state = ""
			if len(man.List()) != 0 {
				t.Fatal("drop outside an editable Stage created an entity")
			}
			w.DropImportedSVG(&cc, 620, 315)
			if len(man.List()) != 1 || man.List()[0].Transform.Position() != want {
				t.Fatalf("expected one native drop at %v, got %v", want, man.List())
			}
			if h.Window.Mouse.ScreenPosition() != (matrix.Vec2{100, 20}) {
				t.Fatal("drop moved the window pointer")
			}
		})
	}
}

func TestContentDropInsideMeshBounds(t *testing.T) {
	var man editor_stage_manager.StageManager
	var history memento.History
	history.Initialize(8)
	man.Initialize(engine.NewHost("drop", nil, nil), &history, nil)
	// The camera is inside the sloping triangle's box, above its surface.
	verts := []rendering.Vertex{{Position: matrix.Vec3{-2, -2, -2}}, {Position: matrix.Vec3{2, -2, -2}}, {Position: matrix.Vec3{0, 2, 2}}}
	slope := man.AddEntity("slope", matrix.Vec3Zero())
	slope.StageData.Mesh = rendering.NewMesh("slope", verts, []uint32{0, 1, 2})
	box := slope.StageData.Mesh.Bounds()
	slope.StageData.Bvh = geometry.NewBVH([]geometry.HitObject{box}, &slope.Transform, slope)
	man.AddBVH(slope)
	ray := geometry.Ray{Origin: matrix.Vec3{.25, .5, 1}, Direction: matrix.Vec3Forward()}
	if _, hit, ok := man.TryHitEntity(ray); !ok || hit != ray.Origin {
		t.Fatalf("expected a bounds hit at the camera, got %v", hit)
	}
	hit, target := contentDropTarget(&man, ray, rendering.GridXZ, .1, 100)
	if target != slope || !matrix.Vec3Approx(hit, matrix.Vec3{.25, .5, .5}) {
		t.Fatalf("expected drop on the slope, got %v", hit)
	}
	// A nearer surface inside the same box wins, even when selected.
	front := man.AddEntity("front", matrix.Vec3{0, 0, .25})
	front.StageData.Mesh = slope.StageData.Mesh
	man.SelectEntity(front)
	hit, target = contentDropTarget(&man, ray, rendering.GridXZ, .1, 100)
	if target != front || !matrix.Vec3Approx(hit, matrix.Vec3{.25, .5, .75}) {
		t.Fatalf("expected nearest surface, got %v", hit)
	}
}

func TestContentDropGridAndFallback(t *testing.T) {
	var man editor_stage_manager.StageManager
	ray := geometry.Ray{Origin: matrix.Vec3{0, 0, 3}, Direction: matrix.Vec3{1, -1, -1}.Normal()}
	hit, _ := contentDropTarget(&man, ray, rendering.GridXZ, .1, 100)
	if !matrix.Vec3Approx(hit, ray.Point(maxContentDropDistance)) {
		t.Fatalf("grid at the camera should fall back along the cursor ray, got %v", hit)
	}
	var camera editor_controls.EditorCamera
	camera.SetViewportBounds(100, 80, 400, 400)
	camera.SetModeForRenderView(editor_controls.EditorCameraModeTop, nil)
	mouse := hid.NewMouse()
	mouse.SetPosition(400, 180, 800, 600)
	hit, _ = contentDropTarget(&man, camera.RayCast(&mouse), rendering.GridXZ, -1, 100)
	if !matrix.Vec3Approx(hit, matrix.Vec3{5, 0, -5}) {
		t.Fatalf("upper-right drop in top view = %v", hit)
	}
}
