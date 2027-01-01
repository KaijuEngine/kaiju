package scripting_workspace

import (
	"context"
	"fmt"
	"strings"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_overlay/input_prompt"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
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
	// A recording started on an untitled stage must remain available if
	// Save All names the stage and a later save prompt is canceled.
	if r.stageID != "" && r.stageID != manager.StageId() {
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
		if mat := e.StageData.Description.Material; mat != "" && mat != assets.MaterialDefinitionPBROpaque {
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
		button.InnerLabel().SetText(w.Host.Messages.Label("editor.studio.stop", "Stop"))
		w.Doc.SetElementClasses(button, "primary")
		w.status(w.Host.Messages.Label("editor.studio.recording", "Recording"))
		w.controls()
		w.result.SetTextWithoutEvent(w.Host.Messages.Label("editor.studio.switchToStageAndUseSpawn", "Switch to Stage and use Spawn actions. Return here and press Stop to generate Lua with the final names and transforms."))
		return
	}
	actions.OnExecuted.Remove(w.recording.subscription)
	script := w.recording.script(manager)
	w.recording = nil
	w.controls()
	button.InnerLabel().SetText(w.Host.Messages.Label("editor.studio.record", "Record"))
	w.Doc.SetElementClasses(button)
	if script == "" {
		w.status(w.Host.Messages.Label("editor.studio.noSpawnsRecorded", "No spawns recorded"))
		w.result.SetTextWithoutEvent(w.Host.Messages.Label("editor.studio.noRecordedObjectsRemainInThe", "No recorded objects remain in the current stage."))
		return
	}
	w.remember(w.code.Text())
	w.code.SetTextWithoutEvent(script)
	w.recorded = true
	w.status(w.Host.Messages.Label("editor.studio.recordingReady", "Recording ready"))
	w.result.SetTextWithoutEvent(w.Host.Messages.Label("editor.studio.chooseSaveAsExtensionToKeep", "Choose Save as Extension to keep this recording. Run creates new objects."))
	w.controls()
}

func (w *Workspace) saveExtension(*document.Element) {
	if !w.recorded || w.Busy() || w.form != nil {
		return
	}
	doc, ed := w.Doc, w.editor
	ed.BlurInterface()
	_, err := input_prompt.Show(w.Host, input_prompt.Config{
		Title:       w.Host.Messages.Label("editor.studio.saveAsExtension", "Save as Extension"),
		Description: w.Host.Messages.Label("editor.studio.saveTheCurrentRecordingAsA", "Save the current recording as a Lua tool for all projects."),
		Placeholder: w.Host.Messages.Label("editor.studio.toolName", "Tool name"),
		Value:       "My Recording",
		ConfirmText: w.Host.Messages.Label("editor.studio.save", "Save"),
		CancelText:  w.Host.Messages.Label("editor.studio.cancel", "Cancel"),
		OnCancel:    ed.FocusInterface,
		OnConfirm: func(name string) {
			ed.FocusInterface()
			if w.Doc == doc {
				w.writeRecording(name)
			}
		},
	})
	if err != nil {
		ed.FocusInterface()
		w.status(w.Host.Messages.Label("editor.studio.saveFailed", "Save failed"))
		w.result.SetTextWithoutEvent(err.Error())
	}
}

// Validation starts a Lua VM. Keep that and disk I/O off the UI thread.
func (w *Workspace) writeRecording(name string) {
	ctx, cancel := context.WithCancel(context.Background())
	w.cancel = cancel
	w.status(w.Host.Messages.Label("editor.studio.savingExtension", "Saving extension"))
	w.controls()
	doc, host, script := w.Doc, w.Host, w.code.Text()
	go func() {
		defer cancel()
		ext, err := editor_plugin.SaveLuaRecording(ctx, name, script)
		host.RunOnMainThread(func() {
			if w.Doc != doc {
				return
			}
			w.cancel = nil
			w.controls()
			if err != nil {
				w.status(w.Host.Messages.Label("editor.studio.saveFailed", "Save failed"))
				w.result.SetTextWithoutEvent(err.Error())
				return
			}
			if reload, ok := w.editor.(interface{ ReloadLuaExtensions() }); ok {
				reload.ReloadLuaExtensions()
			}
			w.markScriptSaved(script)
			w.status(w.Host.Messages.Label("editor.studio.extensionSaved", "Extension saved"))
			w.result.SetTextWithoutEvent(w.Host.Messages.Format("editor.studio.infoSearchForLuaNameInThe", localization.Args{"name": ext.Name}) + "\n" + ext.Path)
		})
	}()
}
