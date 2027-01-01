package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"kaijuengine.com/localization"
)

// A Build To view shares the trial display and its save/publish guards, but
// is never an operation that can be accepted, applied or written to history.
func (w *Workspace) buildTo(action string) error {
	if w.preview != nil && w.stackBuild == nil {
		return errors.New("finish the current proposal or preview before building")
	}
	if w.terrainInteracting() {
		return errors.New("finish the active terrain interaction first")
	}
	operation := -1
	switch action {
	case "buildBounds":
		if w.stackBuild == nil {
			return errors.New("build to a layer or operation first")
		}
		w.buildBounds = !w.buildBounds
		w.highlight("buildBounds", w.buildBounds)
		w.view.showSelection()
		return nil
	case "buildOperation", "muteOperation":
		if w.operation < 0 {
			return errors.New("select an operation first")
		}
		operation = w.operation
	case "buildLayer":
	default:
		return errors.New("choose a layer or operation to build")
	}
	replay := w.session.BuildTo
	if action == "muteOperation" {
		replay = w.session.BuildWithout
	}
	preview, measure, err := replay(w.session.Active, operation)
	if err != nil {
		return err
	}
	w.preview, w.stackBuild = preview, &measure
	w.trialControls()
	w.highlight("buildBounds", w.buildBounds)
	target := w.messages().FormatLabel("editor.terrain.report.layer", "Layer {id}", localization.Args{"id": measure.Layer})
	if measure.Operation != 0 {
		target += w.messages().FormatLabel("editor.terrain.report.operation", ", operation {id}", localization.Args{"id": measure.Operation})
	}
	if measure.Muted {
		target = w.messages().FormatLabel("editor.terrain.report.muted", "Muted operation {id}", localization.Args{"id": measure.Operation})
	}
	w.label("buildReport", w.messages().FormatLabel("editor.terrain.report.build", "{target}    {time} ms    {count} sections", localization.Args{"target": target, "time": fmt.Sprintf("%.2f", measure.Milliseconds), "count": len(measure.Sections)}))
	w.el("buildReport").SetAttribute("title", w.messages().FormatLabel("editor.terrain.report.details", "{count} affected faces. Sections {sections}. Bounds {min} to {max}.", localization.Args{"count": measure.ChangedFaces, "sections": measure.Sections, "min": measure.Min, "max": measure.Max}))
	w.view.refresh()
	status := w.messages().FormatLabel("editor.terrain.report.affected", "{target} affected {count} faces. Choose Full stack to return.", localization.Args{"target": target, "count": measure.ChangedFaces})
	if measure.ScatterWarning != "" {
		status += w.messages().FormatLabel("editor.terrain.report.foliage", " Foliage unavailable. {reason}", localization.Args{"reason": measure.ScatterWarning})
	}
	w.status(status)
	return nil
}
