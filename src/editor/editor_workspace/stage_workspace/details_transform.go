package stage_workspace

import (
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
)

type transformDisplay struct {
	value matrix.Vec3
	valid bool
}

func transformValue(e *editor_stage_manager.StageEntity, kind transformHistoryType) matrix.Vec3 {
	switch kind {
	case transformHistoryTypePosition:
		return e.Transform.Position()
	case transformHistoryTypeRotation:
		return e.Transform.Rotation()
	default:
		return e.Transform.Scale()
	}
}

func (d *WorkspaceDetailsUI) refreshTransforms() {
	sel := d.selection()
	if len(sel) == 0 {
		return
	}
	for kind, fields := range d.transformFields {
		shown := transformDisplay{value: transformValue(sel[len(sel)-1], kind), valid: true}
		prev := d.shownTransforms[kind]
		for axis, field := range fields {
			if prev.valid && prev.value[axis] == shown.value[axis] {
				continue
			}
			field.UI.ToInput().SetTextWithoutEvent(klib.FormatFloatToNDecimals(shown.value[axis], 3))
			d.markInvalid(field, false)
		}
		d.shownTransforms[kind] = shown
	}
}

func parseTransform(text string) (matrix.Float, bool) {
	n, err := strconv.ParseFloat(strings.TrimSpace(text), 32)
	return matrix.Float(n), err == nil && !matrix.IsNaN(n) && !matrix.IsInf(n, 0)
}

func (d *WorkspaceDetailsUI) markInvalid(e *document.Element, invalid bool) {
	if e.HasClass("invalidNumber") == invalid {
		return
	}
	if invalid {
		d.doc.SetElementClasses(e, "invalidNumber")
	} else {
		d.doc.SetElementClasses(e)
	}
}

func (d *WorkspaceDetailsUI) checkTransform(e *document.Element) {
	// Programmatic changes (e.g. inspector tools) have no later blur
	// event. Treat them as complete edits.
	if !e.UI.ToInput().IsFocused() {
		d.submitTransform(e)
		return
	}
	_, ok := parseTransform(e.UI.ToInput().Text())
	d.markInvalid(e, !ok)
}

// Commit once on Enter or blur. Incomplete numbers never enter history.
func (d *WorkspaceDetailsUI) submitTransform(e *document.Element) {
	for kind, fields := range d.transformFields {
		axis := slices.Index(fields[:], e)
		if axis < 0 {
			continue
		}
		text := e.UI.ToInput().Text()
		shown := d.shownTransforms[kind]
		// Blur can submit again after Enter. Avoid applying the rounded
		// display text to a more precise underlying value.
		if shown.valid && text == klib.FormatFloatToNDecimals(shown.value[axis], 3) {
			d.markInvalid(e, false)
			return
		}
		n, ok := parseTransform(text)
		if ok {
			d.editTransform(kind, func(v matrix.Vec3) matrix.Vec3 { v[axis] = n; return v })
		}
		d.shownTransforms[kind].valid = false
		d.refreshTransforms()
		return
	}
}

func (d *WorkspaceDetailsUI) editTransform(kind transformHistoryType, edit func(matrix.Vec3) matrix.Vec3) {
	w := d.workspace.Value()
	h := &detailTransformHistory{manager: w.stageView.Manager(), host: w.Host, transformType: kind}
	sel := d.selection()
	if len(sel) > 1 {
		sel = h.manager.HierarchyRespectiveSelection()
	}
	for _, e := range sel {
		old := transformValue(e, kind)
		next := edit(old)
		if old == next {
			continue
		}
		h.entities = append(h.entities, e)
		h.prevValues = append(h.prevValues, old)
		h.nextValues = append(h.nextValues, next)
	}
	if len(h.entities) == 0 {
		return
	}
	h.Redo()
	w.ed.History().Add(h)
}
