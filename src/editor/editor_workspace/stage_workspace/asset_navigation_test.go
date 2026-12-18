package stage_workspace

import (
	"testing"
	"weak"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type assetTestEditor struct {
	*propertyEditor
	actions *editor_action.Service
	cache   db.Cache
}

func (e *assetTestEditor) Actions() *editor_action.Service { return e.actions }
func (e *assetTestEditor) Cache() *db.Cache                { return &e.cache }

func TestAssetNavigationFromDetails(t *testing.T) {
	w, ed := newHierarchyWorkspace(t)
	svc := editor_action.NewService()
	w.ed = &assetTestEditor{propertyEditor: ed, actions: svc}
	var target editor_workspace.AssetTarget
	err := svc.Register(editor_action.Definition{ID: editor_workspace.OpenRelatedAsset, Label: "Open"}, func(_ editor_action.Context, req editor_action.Request) editor_action.Result {
		target, _ = editor_action.Param[editor_workspace.AssetTarget](req)
		return editor_action.Success("")
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.UiMan.Init(w.Host)
	dui := &w.detailsUI
	dui.workspace = weak.Make(w)
	doc, err := markup.DocumentFromHTMLAsset(&w.UiMan, "editor/ui/workspace/stage_workspace_details.go.html", nil, dui.setupFuncs())
	if err != nil {
		t.Fatal(err)
	}
	dui.detailsMesh, _ = doc.GetElementById("detailsMesh")
	dui.setMeshInputValue(kaiju_mesh.MeshRefString("model", "part"))
	dui.detailsMesh.UI.ExecuteEvent(ui.EventTypeRightClick)
	if target.Asset != "model" || target.Region != "part" {
		t.Fatalf("right click target = %+v", target)
	}
}

func TestAssetNavigationSelection(t *testing.T) {
	w, ed := newHierarchyWorkspace(t)
	man := w.stageView.Manager()
	a, b := man.AddEntity("a", matrix.Vec3Zero()), man.AddEntity("b", matrix.Vec3Zero())
	man.SelectEntity(a)
	restore := w.CaptureAssetReturn()
	man.ClearSelection()
	man.SelectEntity(b)
	last, _ := ed.history.Last()
	restore(true)
	after, _ := ed.history.Last()
	if !man.IsSelected(a) || man.IsSelected(b) || last != after {
		t.Fatal("failed to restore selection without undo entries")
	}
	restore = w.CaptureAssetReturn()
	man.ClearSelection()
	a.Lock()
	restore(true)
	if man.HasSelection() {
		t.Fatal("restored locked entity")
	}
}

func TestAssetNavigationCamera(t *testing.T) {
	position := matrix.NewVec3(3, 5, 100)
	c := cameras.NewStandardCameraOrthographic(16, 9, 640, 360, position)
	undo := cameraReturn(c)
	c.SetPosition(matrix.Vec3Zero())
	c.SetWidth(32)
	undo()
	if c.Position() != position || c.Width() != 16 {
		t.Fatal("orthographic camera was not restored")
	}
	turn := cameras.ToTurntable(c)
	turn.SetYawPitchZoom(30, 40, 12)
	turn.SetLookAt(matrix.NewVec3(1, 2, 3))
	yaw, pitch, look := turn.Yaw(), turn.Pitch(), turn.LookAt()
	undo = cameraReturn(turn)
	turn.SetYawPitchZoom(80, 0, 4)
	undo()
	if !matrix.Approx(turn.Yaw(), yaw) || !matrix.Approx(turn.Pitch(), pitch) || turn.Zoom() != 12 || turn.LookAt() != look {
		t.Fatal("orbit camera was not restored")
	}
}
