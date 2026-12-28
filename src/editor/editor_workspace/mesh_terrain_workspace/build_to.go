package mesh_terrain_workspace

import (
	"errors"
	"fmt"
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
	target := fmt.Sprintf("Layer %d", measure.Layer)
	if measure.Operation != 0 {
		target += fmt.Sprintf(", operation %d", measure.Operation)
	}
	if measure.Muted {
		target = fmt.Sprintf("Muted operation %d", measure.Operation)
	}
	w.label("buildReport", fmt.Sprintf("%s    %.2f ms    %d sections", target, measure.Milliseconds, len(measure.Sections)))
	w.el("buildReport").SetAttribute("title", fmt.Sprintf("%d affected faces. Sections %v. Bounds %v to %v.", measure.ChangedFaces, measure.Sections, measure.Min, measure.Max))
	w.view.refresh()
	status := fmt.Sprintf("%s affected %d faces. Choose Full stack to return.", target, measure.ChangedFaces)
	if measure.ScatterWarning != "" {
		status += " Foliage unavailable. " + measure.ScatterWarning
	}
	w.status(status)
	return nil
}
