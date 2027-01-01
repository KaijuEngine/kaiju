package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"kaijuengine.com/localization"
	"strconv"

	"kaijuengine.com/editor/automation"
	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

// Workspace preferences follow the editor instance across terrain documents.
// These affect interactive placement, never replay or existing authored data.
type modeSettings struct {
	AllTools         bool         `json:"allTools"`
	ShortLabels      bool         `json:"shortLabels"`
	HideExperimental bool         `json:"hideExperimental"`
	AcceptOnEscape   bool         `json:"acceptOnEscape"`
	AcceptOnExit     bool         `json:"acceptOnExit"`
	Grid             matrix.Float `json:"grid"`
}

func (m modeSettings) patch(args automation.Args) (modeSettings, error) {
	for k, v := range args {
		if k == "grid" {
			if err := viewNumbers(k, v, &m.Grid); err != nil || m.Grid < 0 || m.Grid > 1e6 || (m.Grid > 0 && m.Grid < .00001) {
				return m, errors.New("grid must be zero (off) or between 0.00001 and 1000000")
			}
			continue
		}
		b, ok := v.(bool)
		if !ok {
			return m, fmt.Errorf("workspace option %q must be a boolean", k)
		}
		switch k {
		case "allTools":
			m.AllTools = b
		case "shortLabels":
			m.ShortLabels = b
		case "hideExperimental":
			m.HideExperimental = b
		case "acceptOnEscape":
			m.AcceptOnEscape = b
		case "acceptOnExit":
			m.AcceptOnExit = b
		default:
			return m, fmt.Errorf("unknown workspace option %q", k)
		}
	}
	return m, nil
}

func (m modeSettings) snap(p matrix.Vec3) matrix.Vec3 {
	if m.Grid > 0 {
		for i, x := range p {
			p[i] = matrix.Round(x/m.Grid) * m.Grid
		}
	}
	return p
}

func (w *Workspace) modeControl(key string) {
	if key == "toggle" {
		w.modeOpen = !w.modeOpen
		w.show("modePanel", w.modeOpen, "group")
		w.highlight("modeToggle", w.modeOpen)
		return
	}
	var value any
	if key == "grid" {
		var err error
		if value, err = strconv.ParseFloat(w.el("modeGrid").UI.ToInput().Text(), 64); err != nil {
			w.status(w.messages().Label("editor.terrain.chooseAGridStepOrZeroTo", "Choose a grid step or zero to disable."))
			w.showModeSettings()
			return
		}
	} else {
		value = w.el("mode" + key).UI.ToCheckbox().IsChecked()
	}
	next, err := w.mode.patch(automation.Args{key: value})
	if err != nil {
		w.status(w.terrainDiagnostic(err))
	} else {
		w.mode = next
	}
	w.showTool()
}

func (w *Workspace) showModeSettings() {
	m := w.mode
	for k, v := range map[string]bool{"allTools": m.AllTools, "shortLabels": m.ShortLabels, "hideExperimental": m.HideExperimental, "acceptOnEscape": m.AcceptOnEscape, "acceptOnExit": m.AcceptOnExit} {
		w.el("mode" + k).UI.ToCheckbox().SetCheckedWithoutEvent(v)
	}
	w.el("modeGrid").UI.ToInput().SetTextWithoutEvent(fmt.Sprint(m.Grid))
}

func (w *Workspace) toolVisible(id string) bool {
	switch id {
	case "pattern", "arrow", "stairs", "duplicate", "lattice", "patch":
		return !w.mode.HideExperimental || w.op.Tool == id
	}
	return true
}

func (w *Workspace) finishModePreview(accept bool) bool {
	if !accept || w.preview == nil || w.proposal != nil || w.stackBuild != nil || w.terrainInteracting() {
		return false
	}
	if err := w.acceptToolPreview(); err != nil {
		w.status(w.terrainDiagnostic(err))
	}
	return true
}

// A layer and operation index only identify a target within one source
// revision. A replay, deletion or undo must never silently retarget the tool.
type toolTarget struct {
	revision   uint64
	layer, row int
	brush      *terrain.Operation
}

func (w *Workspace) rememberTool(layer, row int, stroke bool) {
	w.lastTool = toolTarget{revision: w.session.Revision, layer: layer, row: row}
	if stroke {
		// A stroke may finish with an inverted stamp or temporary smoothing.
		// Restore the brush controls rather than loading that individual stamp.
		op := w.op.CloneSettings()
		w.lastTool.brush = &op
	}
}

func (w *Workspace) lastToolID() string {
	last := w.lastTool
	if last.revision == 0 || last.revision != w.session.Revision {
		return ""
	}
	layer := w.session.Layer(last.layer)
	if layer == nil || last.row < 0 || last.row >= len(layer.Operations) {
		return ""
	}
	if last.brush != nil {
		return last.brush.Tool
	}
	return layer.Operations[last.row].Tool
}

func (w *Workspace) relaunchTool() error {
	if err := w.canChangeTerrain(); err != nil {
		return err
	}
	if w.lastToolID() == "" {
		return errors.New("no previous tool target in this terrain revision")
	}
	last := w.lastTool
	w.session.Active, w.operation = last.layer, last.row
	w.showLayers()
	if last.brush == nil {
		return w.operationAction("load")
	}
	w.op, w.loaded, w.pointIndex = last.brush.CloneSettings(), false, 0
	w.view.channel = ""
	w.showTool()
	w.view.refresh()
	w.el("tools").UI.ToPanel().SetScrollY(0)
	w.status(w.messages().FormatLabel("editor.terrain.report.resumed", "Resumed {tool}. Drag to continue.", localization.Args{"tool": terrainLabel(w.messages(), tool(w.op.Tool).Name)}))
	return nil
}
