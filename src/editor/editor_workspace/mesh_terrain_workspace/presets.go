package mesh_terrain_workspace

import (
	"errors"
	"kaijuengine.com/localization"
	"strings"

	"kaijuengine.com/editor/automation"
	mt "kaijuengine.com/editor/mesh_terrain"
)

func (w *Workspace) TerrainToolCommand(args automation.Args) error {
	rev, _ := args["revision"].(string)
	action, _ := args["action"].(string)
	if action == "previewStroke" {
		if err := w.checkInspector(rev); err != nil {
			return err
		}
		samples, _ := args["samples"].([]automation.TerrainPointer)
		return w.previewStroke(samples)
	}
	if action != "addPreset" && action != "updatePreset" {
		return w.TerrainToolAction(rev, action)
	}
	if err := w.checkInspector(rev); err != nil {
		return err
	}
	name, _ := args["name"].(string)
	target, _ := args["preset"].(string)
	description, _ := args["description"].(string)
	return w.editPreset(strings.TrimSuffix(action, "Preset"), target, name, description)
}

func (w *Workspace) editPreset(action, target, name, description string) error {
	if w.preview != nil || w.proposal != nil {
		return errors.New("finish the current preview before editing the palette")
	}
	p := mt.ToolPreset{Name: name, Description: description, Settings: w.op}
	if err := w.session.EditPreset(action, target, p); err != nil {
		return err
	}
	if action == "add" || action == "update" {
		w.presetName = strings.TrimSpace(name)
	}
	w.showDocument()
	w.status(w.messages().Label("editor.terrain.updatedToolPresetsSaveTheTerrainTo", "Updated tool presets. Save the terrain to keep this palette."))
	return nil
}

func (w *Workspace) presetControl(action string) {
	if action == "toggle" {
		w.presetsOpen = !w.presetsOpen
		w.showPresets()
		return
	}
	if action == "select" {
		w.presetName = w.el("presets").UI.ToSelect().Value()
		w.showPresets()
		return
	}
	if action == "input" {
		op, err := w.session.Doc.PresetInput(w.presetName, w.op)
		if err == nil {
			err = w.installToolInput(op)
		}
		if err != nil {
			w.status(w.terrainDiagnostic(err))
			return
		}
		w.status(w.messages().FormatLabel("editor.terrain.report.reused", "Reused the input from {name}.", localization.Args{"name": w.presetName}))
		return
	}
	if action == "load" {
		if w.preview != nil {
			w.status(w.messages().Label("editor.terrain.finishThePreviewFirst", "Finish the preview first."))
			return
		}
		p, ok := w.session.Doc.Preset(w.presetName)
		if !ok {
			w.status(w.messages().Label("editor.terrain.chooseAPreset", "Choose a preset."))
			return
		}
		w.op, w.loaded, w.pointIndex = p.Settings, false, 0
		w.view.channel = ""
		w.showTool()
		w.view.refresh()
		w.status(w.messages().FormatLabel("editor.terrain.report.loaded", "Loaded {name}. Adjust the controls before applying.", localization.Args{"name": p.Name}))
		return
	}
	name := w.el("presetName").UI.ToInput().Text()
	description := w.el("presetDescription").UI.ToInput().Text()
	target := w.presetName
	if action == "add" {
		target = ""
	}
	if err := w.editPreset(action, target, name, description); err != nil {
		w.status(w.terrainDiagnostic(err))
	}
}

func (w *Workspace) showPresets() {
	w.show("presetPanel", w.presetsOpen, "group")
	w.highlight("presetToggle", w.presetsOpen)
	if !w.presetsOpen {
		return
	}
	picker := w.el("presets").UI.ToSelect()
	picker.ClearOptions()
	list := w.session.Doc.Presets
	w.show("presetPicker", len(list) > 0, "propertyRow")
	w.show("presetManage", len(list) > 0, "propertyRow")
	w.show("presetInputRow", len(list) > 0, "propertyRow")
	pos := 0
	for i, p := range list {
		picker.AddOption(p.Name+" ("+terrainLabel(w.messages(), tool(p.Settings.Tool).Name)+")", p.Name)
		if strings.EqualFold(p.Name, w.presetName) {
			pos = i
		}
	}
	var p mt.ToolPreset
	if len(list) > 0 {
		picker.PickOptionWithoutEvent(pos)
		p = list[pos]
	}
	w.presetName = p.Name
	w.el("presetName").UI.ToInput().SetTextWithoutEvent(p.Name)
	w.el("presetDescription").UI.ToInput().SetTextWithoutEvent(p.Description)
}
