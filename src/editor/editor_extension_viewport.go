package editor

import (
	"context"
	"log/slog"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

// A viewport command is separate from the ordinary tool form. Only an explicit
// action in Stage captures clicks. Lua runs on activation and clicks, never as
// part of a render pass or on idle frames.
type luaViewportTool struct {
	ed         *Editor
	id, label  string
	definition *session.PreparedExtension
	cancel     context.CancelFunc
	drawing    rendering.DrawInstance
}

const extensionOverlayMesh = "_editor_lua_viewport_overlay"

func viewportCommand(id string) editor_action.ActionID {
	return editor_action.ActionID("lua.viewport." + id)
}

func (ed *Editor) refreshExtensionViewportTools() {
	m := &ed.extensions
	if t := m.viewport; t != nil && t.definition != m.active[t.id] {
		ed.stageView.StopInteractiveTool()
	}
	next := make(map[string]string)
	for _, info := range ed.LuaExtensionTools() {
		if info.UI.Viewport {
			next[info.ID] = info.Label
		}
	}
	for id, label := range m.viewportCommands {
		if next[id] != label {
			ed.Actions().Unregister(viewportCommand(id))
		}
	}
	for id, label := range next {
		if m.viewportCommands[id] == label {
			continue
		}
		err := ed.Actions().Register(editor_action.Definition{
			ID: viewportCommand(id), Label: ed.dialogMessages().FormatLabel("editor.enginePrompt.view", "Viewport / {label}", localization.Args{"label": label}), Category: "Stage",
			Description: ed.dialogMessages().Label("editor.enginePrompt.tool", "Toggle the viewport tool. Left-click to use it, Esc to stop."),
			Visible:     true, RequiredWorkspace: stage_workspace.ID,
		}, func(editor_action.Context, editor_action.Request) editor_action.Result {
			return ed.toggleViewportTool(id, label)
		}, func(ctx editor_action.Context, _ editor_action.Request) editor_action.Result {
			if ctx.CurrentWorkspace != stage_workspace.ID {
				return editor_action.Failure("open Stage first")
			}
			return editor_action.Success("")
		})
		if err != nil {
			m.report(err.Error())
			delete(next, id)
		}
	}
	m.viewportCommands = next
}

func (ed *Editor) toggleViewportTool(id, label string) editor_action.Result {
	if active := ed.extensions.viewport; active != nil {
		ed.stageView.StopInteractiveTool()
		if active.id == id {
			return editor_action.Success("Viewport tool stopped")
		}
	}
	t := &luaViewportTool{ed: ed, id: id, label: label, definition: ed.extensions.active[id]}
	if t.definition == nil || !ed.stageView.BeginInteractiveTool(t) {
		return editor_action.Failure("finish the current viewport operation first")
	}
	ed.extensions.viewport = t
	t.dispatch("draw", session.Args{})
	return editor_action.Success("Left-click in the viewport. Press Esc to stop.")
}

func (t *luaViewportTool) ViewportToolLabel() string { return t.label }

func (t *luaViewportTool) StopViewportTool() {
	t.ed.extensions.viewport = nil
	if t.cancel != nil {
		t.cancel()
	}
	t.clearOverlay()
}

func (t *luaViewportTool) UpdateViewportTool(view *editor_stage_view.StageView) bool {
	win := view.WorkspaceHost().Window
	m, kb := &win.Mouse, &win.Keyboard
	if t.cancel != nil || !m.Pressed(hid.MouseButtonLeft) || kb.HasAlt() {
		return true
	}
	ray := view.Camera().RayCast(m)
	point := view.ViewportMousePosition(m)
	kind, _ := view.ActiveViewportKind()
	data := session.Args{
		"x": point.X(), "y": point.Y(), "view": kind.Label(),
		"shift": kb.HasShift(), "ctrl": kb.HasCtrlOrMeta(),
		"origin": ray.Origin, "direction": ray.Direction,
	}
	if e, pos, hit := view.Manager().TryHitEntity(ray); hit {
		data["hit"], data["position"] = e.StageData.Description.Id, pos
	}
	t.dispatch("viewport", data)
	return true // Consume both press and release so Stage cannot also select.
}

func (t *luaViewportTool) dispatch(kind string, data session.Args) {
	t.cancel = t.ed.runExtensionEvent(t.id, kind, data, func(result session.Args, err error) {
		if t.ed.extensions.viewport != t {
			return
		}
		t.cancel = nil
		if overlay, ok := result["overlay"]; ok && err == nil {
			err = t.setOverlay(overlay)
		}
		if err != nil {
			slog.Error("Viewport tool stopped", "extension", t.id, "error", err)
			t.ed.stageView.StopInteractiveTool()
		}
	})
}

func (t *luaViewportTool) clearOverlay() {
	if t.drawing != nil {
		t.drawing.Destroy()
		t.ed.host.MeshCache().RemoveMesh(extensionOverlayMesh)
		t.drawing = nil
	}
}

// All segments share one editor-only mesh. No pick geometry, stage entities
// or project assets are created. Never accept mesh names or paths from Lua.
func (t *luaViewportTool) setOverlay(raw any) error {
	segments, err := session.ParseViewportOverlay(raw)
	if err != nil {
		return err
	}
	t.clearOverlay()
	if len(segments) == 0 {
		return nil
	}
	host := t.ed.host
	mat, err := host.MaterialCache().Material("gizmo_overlay_wire.material")
	if err != nil {
		return err
	}
	vertices := make([]rendering.Vertex, 0, 2*len(segments))
	indices := make([]uint32, 0, cap(vertices))
	for _, line := range segments {
		for _, point := range line.Points {
			indices = append(indices, uint32(len(vertices)))
			vertices = append(vertices, rendering.Vertex{Position: point, Color: line.Color})
		}
	}
	mesh := host.MeshCache().Mesh(extensionOverlayMesh, vertices, indices)
	t.drawing = shader_data_registry.Create("unlit")
	host.Drawings.AddDrawing(rendering.Drawing{
		Material: mat, Mesh: mesh, ShaderData: t.drawing,
		Layer: rendering.RenderLayerEditor, ViewCuller: &host.Cameras.Primary,
	})
	return nil
}
