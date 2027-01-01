package stage_workspace

import (
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/klib"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

type transformDisplay struct {
	value matrix.Vec3
	mixed [3]bool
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

// Share the same roots between display, numeric edits, paste and reset.
// Invalidate on selection or parenting changes, not on every frame.
func (d *WorkspaceDetailsUI) transformSelection() []*editor_stage_manager.StageEntity {
	sel := d.selection()
	if len(sel) < 2 {
		return sel
	}
	if d.transformRoots == nil {
		// Preserve selection order so Copy always uses the last selected
		// root, even when a nested selection is skipped.
		selected := make(map[*engine.Entity]bool, len(sel))
		for _, e := range sel {
			selected[&e.Entity] = true
		}
	roots:
		for _, e := range sel {
			for p := e.Parent; p != nil; p = p.Parent {
				if selected[p] {
					continue roots
				}
			}
			d.transformRoots = append(d.transformRoots, e)
		}
	}
	return d.transformRoots
}

func (d *WorkspaceDetailsUI) refreshTransforms() {
	sel := d.transformSelection()
	if len(sel) == 0 {
		return
	}
	for kind, fields := range d.transformFields {
		shown := transformDisplay{value: transformValue(sel[0], kind), valid: true}
		for _, other := range sel[1:] {
			value := transformValue(other, kind)
			for axis := range value {
				shown.mixed[axis] = shown.mixed[axis] || value[axis] != shown.value[axis]
			}
		}
		prev := d.shownTransforms[kind]
		for axis, field := range fields {
			if prev.valid && prev.mixed[axis] == shown.mixed[axis] && (shown.mixed[axis] || prev.value[axis] == shown.value[axis]) {
				continue
			}
			input := field.UI.ToInput()
			if shown.mixed[axis] {
				input.SetPlaceholder("—")
				input.SetTextWithoutEvent("")
			} else {
				input.SetPlaceholder("")
				input.SetTextWithoutEvent(klib.FormatFloatToNDecimals(shown.value[axis], 3))
			}
			d.markInvalid(field, false)
		}
		d.shownTransforms[kind] = shown
	}
}

func parseTransform(text string) (matrix.Float, bool) {
	n, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(text), ",", "."), matrix.FloatBits)
	return matrix.Float(n), err == nil && !matrix.IsNaN(n) && !matrix.IsInf(float32(n), 0)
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
		if shown.valid && !shown.mixed[axis] && text == klib.FormatFloatToNDecimals(shown.value[axis], 3) {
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
	for _, e := range d.transformSelection() {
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

func (d *WorkspaceDetailsUI) resetTransform(kind transformHistoryType) {
	value := matrix.Vec3Zero()
	if kind == transformHistoryTypeScale {
		value = matrix.Vec3One()
	}
	d.editTransform(kind, func(matrix.Vec3) matrix.Vec3 { return value })
}

func (d *WorkspaceDetailsUI) resetAllTransforms() {
	history := d.workspace.Value().ed.History()
	history.BeginNamedTransaction("Reset Transform")
	defer history.CommitTransaction()
	for kind := range d.transformFields {
		d.resetTransform(kind)
	}
}

func (d *WorkspaceDetailsUI) attributeOptions(attr string) []context_menu.ContextMenuOption {
	sel := d.selection()
	if len(sel) == 0 {
		return nil
	}
	m := d.workspace.Value().messages()
	if attr == "entityName" {
		opts := []context_menu.ContextMenuOption{{Label: m.Label("editor.stage.copyName", "Copy name"), Call: func() { d.copiedAttribute = sel[len(sel)-1].Name() }}}
		if name, ok := d.copiedAttribute.(string); ok {
			opts = append(opts, context_menu.ContextMenuOption{Label: m.Label("editor.stage.pasteName", "Paste name"), Call: func() {
				d.detailsName.UI.ToInput().SetTextWithoutEvent(name)
				d.submitDetailsName(d.detailsName)
			}})
		}
		return opts
	}
	for kind, item := range []struct{ field, copy, paste, reset string }{
		{"Position", m.Label("editor.stage.copyPosition", "Copy position"), m.Label("editor.stage.pastePosition", "Paste position"), m.Label("editor.stage.resetPosition", "Reset position")},
		{"Rotation", m.Label("editor.stage.copyRotation", "Copy rotation"), m.Label("editor.stage.pasteRotation", "Paste rotation"), m.Label("editor.stage.resetRotation", "Reset rotation")},
		{"Scale", m.Label("editor.stage.copyScale", "Copy scale"), m.Label("editor.stage.pasteScale", "Paste scale"), m.Label("editor.stage.resetScale", "Reset scale")},
	} {
		if attr != "entity"+item.field {
			continue
		}
		roots := d.transformSelection()
		primary := roots[len(roots)-1]
		copyLabel := item.copy
		if len(roots) > 1 {
			if m.Locale() == "" {
				copyLabel += fmt.Sprintf(" from %s", primary.Name())
			} else {
				copyLabel = m.Format("editor.stage.copyFrom", localization.Args{"action": copyLabel, "name": primary.Name()})
			}
		}
		opts := []context_menu.ContextMenuOption{{Label: copyLabel, Call: func() { d.copiedAttribute = transformValue(primary, kind) }}}
		if value, ok := d.copiedAttribute.(matrix.Vec3); ok {
			opts = append(opts, context_menu.ContextMenuOption{Label: item.paste, Call: func() {
				d.editTransform(kind, func(matrix.Vec3) matrix.Vec3 { return value })
			}})
		}
		return append(opts, context_menu.ContextMenuOption{Label: item.reset, Call: func() { d.resetTransform(kind) }},
			context_menu.ContextMenuOption{Label: m.Label("editor.stage.resetAll", "Reset all transforms"), Call: d.resetAllTransforms})
	}
	return nil
}

func (d *WorkspaceDetailsUI) onRightClick(e *document.Element) {
	opts := d.attributeOptions(e.Attribute(copyPasteDataAttr))
	if len(opts) == 0 {
		return
	}
	w := d.workspace.Value()
	w.ed.BlurInterface()
	if _, err := context_menu.Show(w.Host, opts, w.Host.Window.Cursor.ScreenPosition(), w.ed.FocusInterface); err != nil {
		slog.Error("Could not open attribute menu", "error", err)
	}
}
