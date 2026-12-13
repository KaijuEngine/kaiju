package scripting_workspace

import (
	"fmt"
	"strings"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

// Record semantic spawn actions, resolving names and transforms when the user
// stops recording. Never turn arbitrary actions (save, build, run) into code.
type recording struct {
	subscription events.Id
	stageID      string
	spawns       []spawn
}

type spawn struct{ id, kind string }

func (r *recording) observe(event editor_action.Execution) {
	req := event.Request
	if req.Source == editor_action.SourceLua || req.Source == editor_action.SourceMCP || !event.Result.OK || len(event.Result.AffectedEntityIDs) != 1 {
		return
	}
	if !strings.HasPrefix(string(req.ID), "stage.spawn") {
		return
	}
	kind := strings.ToLower(strings.TrimPrefix(string(req.ID), "stage.spawn"))
	if kind == "primitive" {
		p, ok := editor_action.Param[struct{ Primitive string }](req)
		if !ok {
			return
		}
		kind = strings.ToLower(p.Primitive)
	}
	switch kind {
	case "cube", "sphere", "plane", "cone", "cylinder", "arrow", "capsule", "entity", "light", "camera":
		r.spawns = append(r.spawns, spawn{event.Result.AffectedEntityIDs[0], kind})
	}
}

func vector(v matrix.Vec3) string { return fmt.Sprintf("vec3(%g, %g, %g)", v[0], v[1], v[2]) }

func (r *recording) script(manager *editor_stage_manager.StageManager) string {
	if r.stageID != manager.StageId() {
		return ""
	}
	var b strings.Builder
	for _, s := range r.spawns {
		e, ok := manager.EntityById(s.id)
		if !ok || e.IsDeleted() {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("local stage = kaiju.stage.current()\n")
		}
		// Use world transforms so captured objects can be recreated without
		// depending on parents or the current viewport in the original stage.
		fmt.Fprintf(&b, "stage:create(%q, {\n    name = %q,\n    position = %s,\n    rotation = %s,\n    scale = %s,\n", s.kind, e.Name(),
			vector(e.Transform.WorldPosition()), vector(e.Transform.WorldRotation()), vector(e.Transform.WorldScale()))
		if mat := e.StageData.Description.Material; mat != "" && mat != assets.MaterialDefinitionBasic {
			fmt.Fprintf(&b, "    material = %q,\n", mat)
		}
		b.WriteString("})\n")
	}
	return b.String()
}

func (w *Workspace) record(button *document.Element) {
	actions := w.editor.Actions()
	manager := w.editor.StageView().Manager()
	if w.recording == nil {
		w.variations, w.selected = nil, 0
		r := &recording{stageID: manager.StageId()}
		r.subscription = actions.OnExecuted.Add(r.observe)
		w.recording = r
		button.InnerLabel().SetText("Stop")
		w.Doc.SetElementClasses(button, "active")
		w.status("Recording")
		w.controls()
		w.result.SetTextWithoutEvent("Switch to Stage and use Spawn actions. Return here and press Stop to generate Lua with the final names and transforms.")
		return
	}
	actions.OnExecuted.Remove(w.recording.subscription)
	script := w.recording.script(manager)
	w.recording = nil
	w.controls()
	button.InnerLabel().SetText("Record")
	w.Doc.SetElementClasses(button)
	if script == "" {
		w.status("No spawns recorded")
		w.result.SetTextWithoutEvent("No recorded objects remain in the current stage.")
		return
	}
	w.remember(w.code.Text())
	w.code.SetTextWithoutEvent(script)
	w.status("Recording ready")
	w.result.SetTextWithoutEvent("Run creates new objects. Previous restores your prior script.")
	w.controls()
}
