//go:build editor

package integration_testing

import (
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

// Use the production editor documents and a populated scene for visual checks.
func init() {
	tests["stage-workbench"] = func(host *engine.Host) { runStageLayout(host, "workbench") }
}

func composeStagePreview(view *editor_stage_view.StageView, w *stage_workspace.StageWorkspace, post *editor_stage_manager.StageEntity, name *document.Element) {
	m := view.Manager()
	gate := m.AddEntity("Shrine gate", matrix.Vec3Zero())
	setPart := func(e *editor_stage_manager.StageEntity, label string, pos, scale matrix.Vec3, tint matrix.Color) {
		name.UI.ToInput().SetText(label)
		name.UI.ExecuteEvent(ui.EventTypeSubmit)
		m.SetEntityParent(e, gate)
		e.Transform.SetPosition(pos)
		e.Transform.SetScale(scale)
		e.StageData.ShaderData.(*shader_data_registry.ShaderDataStandard).Color = tint
		m.RefitBVH(e)
	}
	part := func(label string, pos, scale matrix.Vec3, tint matrix.Color) {
		e, ok := w.CreatePrimitive(rendering.PrimitiveMeshTexturableCube)
		if !ok {
			panic("create gate primitive")
		}
		setPart(e, label, pos, scale, tint)
	}
	v := matrix.NewVec3[matrix.Float, matrix.Float, matrix.Float]
	stone := matrix.Color{.48, .56, .67, 1}
	ink := matrix.Color{.055, .075, .11, 1}
	red := matrix.Color{.84, .046, .065, 1}
	gold := matrix.Color{.97, .64, .23, 1}
	setPart(post, "East post", v(1.25, 1.5, 0), v(.32, 3, .32), red)
	part("West post", v(-1.25, 1.5, 0), v(.32, 3, .32), red)
	part("East foot", v(1.25, .26, 0), v(.44, .52, .44), ink)
	part("West foot", v(-1.25, .26, 0), v(.44, .52, .44), ink)
	part("Threshold", v(0, .08, 0), v(3.9, .16, 1.6), stone)
	part("Step", v(0, .04, 1), v(2.3, .08, .4), stone)
	part("Cross beam", v(0, 2.38, 0), v(3.65, .18, .24), red)
	part("Lintel", v(0, 3, 0), v(4, .26, .48), red)
	part("Roof", v(0, 3.22, 0), v(4.4, .2, .72), ink)
	part("Plaque", v(0, 2.7, .12), v(.38, .6, .12), gold)
	part("Inset", v(0, 2.7, .19), v(.31, .53, .04), ink)
	m.ClearSelection()
	m.SelectEntity(post)
	view.EnableTransformTool(editor_stage_view.ToolStateMove)
	cam := view.Camera().Camera().(*cameras.TurntableCamera)
	cam.SetYawPitchZoom(30, -18, 7.5)
	cam.SetLookAt(v(0, 1.5, 0))
	display := view.ViewportDisplay()
	display.Grid.Opacity = .36
	display.Environment.Background = "custom"
	display.Environment.Color = v(.10, .115, .14)
	if err := view.SetViewportDisplay(display); err != nil {
		panic(err)
	}
}
