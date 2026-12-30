package stage_workspace

import (
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"weak"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	cs "kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/ui/markup/document"
)

// A row belongs to one inspector rebuild. History stores authored trees,
// never a pointer to an element that can move on append or reorder.
type componentRow struct {
	entry                  *entity_data_binding.EntityDataEntry
	index, depth, position int
	schema                 cs.Field
	value, parent          reflect.Value
	nested, header         bool
	path, label            string
}

func (r componentRow) indent() string { return strings.Repeat("  ", min(r.depth, 5)) }
func (r componentRow) key() string    { return fmt.Sprintf("%p:%s", r.entry, r.path) }

func (dui *WorkspaceDetailsUI) isOpen(r componentRow) bool {
	if dui.componentQuery != "" {
		return true
	}
	if open, ok := dui.nestedOpen[r.key()]; ok {
		return open
	}
	return !r.parent.IsValid() || r.position == 0
}

func (dui *WorkspaceDetailsUI) componentRows(g *entity_data_binding.EntityDataEntry, component bool) []componentRow {
	if g.BoundData == nil {
		return nil
	}
	var rows []componentRow
	var visit func(componentRow)
	visit = func(r componentRow) {
		if r.schema.Hidden {
			return
		}
		r.header = r.schema.Composite() || r.parent.IsValid()
		rows = append(rows, r)
		if !r.header || !dui.isOpen(r) {
			return
		}
		child := componentRow{entry: g, index: r.index, nested: true, depth: r.depth + 1}
		switch r.schema.Kind {
		case cs.Struct:
			for _, f := range r.schema.Fields {
				child.schema = f
				child.value = go_binding.FieldValue(r.value, f.Name)
				child.path = r.path + "." + f.Name
				child.label = propertyWordBoundary.ReplaceAllString(f.Name, "$1 $2")
				visit(child)
			}
		case cs.List, cs.Array:
			child.schema = *r.schema.Element
			child.parent = r.value
			for j := range r.value.Len() {
				child.position = j
				child.value = r.value.Index(j)
				child.path = fmt.Sprintf("%s[%d]", r.path, j+1)
				child.label = fmt.Sprintf("[%d]", j+1)
				for _, f := range child.schema.Fields {
					if !f.Hidden && f.Kind == cs.String && strings.EqualFold(f.Name, "name") {
						child.label += " " + go_binding.FieldValue(child.value, f.Name).String()
						break
					}
				}
				visit(child)
			}
		default:
			child.schema = r.schema
			child.value = r.value
			child.path = r.path
			child.label = "Value"
			rows = append(rows, child)
		}
	}
	for i, f := range g.Fields {
		r := componentRow{entry: g, index: i, value: reflect.ValueOf(g.BoundData).Elem().Field(f.Idx), schema: f.Schema, label: f.Name, path: f.Name}
		if component && f.Schema.Composite() {
			r.nested = true
			visit(r)
		} else {
			rows = append(rows, r)
		}
	}
	return rows
}

func (dui *WorkspaceDetailsUI) showNestedHeader(row *document.Element, r componentRow) {
	bar := row.Children[10]
	bar.UI.Show()
	title := bar.Children[0]
	text := r.indent() + r.label
	if r.schema.Element != nil {
		text += fmt.Sprintf(" (%d)", r.value.Len())
	}
	title.Children[1].InnerLabel().SetText(text)
	if !dui.isOpen(r) {
		title.Children[0].InnerLabel().SetText("\ue5cc")
	}
	row.SetAttribute("data-search", strings.ToLower(r.path+" "+text))
	dui.bindProperty(row, strings.TrimSpace(r.path+" "+r.schema.Tip))
	for _, button := range bar.Children[1:] {
		show := r.parent.IsValid()
		switch button.Attribute("data-op") {
		case "add":
			show = r.schema.Kind == cs.List
		case "up":
			show = show && r.position > 0
		case "down":
			show = show && r.position+1 < r.parent.Len()
		case "duplicate", "remove":
			show = show && r.parent.Kind() == reflect.Slice
		}
		button.UI.SetVisibility(show)
		if show {
			dui.workspace.Value().tooltips.BindRow(button)
		}
	}
}

func (dui *WorkspaceDetailsUI) nestedAction(e *document.Element) {
	r, ok := dui.nestedRows[e.Parent.Value().Parent.Value()]
	if !ok {
		return
	}
	op := e.Attribute("data-op")
	if op == "toggle" {
		dui.nestedOpen[r.key()] = !dui.isOpen(r)
		dui.reload()
		return
	}
	dui.changeNested(r, e, op)
}

func (r componentRow) listEdit(op string) error {
	if op == "add" && r.schema.Kind == cs.List {
		x := reflect.New(r.value.Type().Elem()).Elem()
		if err := go_binding.ApplyDefault(x, *r.schema.Element); err != nil {
			return err
		}
		r.value.Set(reflect.Append(r.value, x))
		return nil
	}
	a, i := r.parent, r.position
	if !a.IsValid() || i < 0 || i >= a.Len() {
		return fmt.Errorf("invalid list index")
	}
	switch op {
	case "up", "down":
		j := i - 1
		if op == "down" {
			j = i + 1
		}
		if j < 0 || j >= a.Len() {
			return fmt.Errorf("cannot move item")
		}
		tmp := reflect.New(a.Type().Elem()).Elem()
		tmp.Set(a.Index(i))
		a.Index(i).Set(a.Index(j))
		a.Index(j).Set(tmp)
	case "remove", "duplicate":
		if a.Kind() != reflect.Slice {
			return fmt.Errorf("fixed array length")
		}
		if op == "remove" {
			reflect.Copy(a.Slice(i, a.Len()-1), a.Slice(i+1, a.Len()))
			a.Index(a.Len() - 1).SetZero()
			a.SetLen(a.Len() - 1)
		} else {
			x := reflect.New(a.Type().Elem()).Elem()
			if err := go_binding.Assign(x, r.schema, go_binding.SavedValue(a.Index(i), r.schema), nil); err != nil {
				return err
			}
			a.Set(reflect.Append(a, x))
			reflect.Copy(a.Slice(i+2, a.Len()), a.Slice(i+1, a.Len()-1))
			a.Index(i + 1).Set(x)
		}
	default:
		return fmt.Errorf("invalid list operation %q", op)
	}
	return nil
}

func (dui *WorkspaceDetailsUI) changeNested(r componentRow, e *document.Element, op string) bool {
	w := dui.workspace.Value()
	entity := dui.nestedOwner
	if entity == nil {
		return false
	}
	target := r.entry
	field := target.Fields[r.index]
	version := target.Version
	root := reflect.ValueOf(target.BoundData).Elem().Field(field.Idx)
	before := go_binding.SavedValue(root, field.Schema)
	if op != "" {
		if err := r.listEdit(op); err != nil {
			slog.Warn("list edit", "field", r.path, "error", err)
			return false
		}
		if op == "add" {
			dui.nestedOpen[r.key()] = true
			dui.nestedOpen[fmt.Sprintf("%s[%d]", r.key(), r.value.Len())] = true
		}
	} else {
		tmp := reflect.New(r.value.Type()).Elem()
		tmp.Set(r.value)
		if !reflectAssignChanges(e, tmp) || go_binding.CheckBounds(tmp, r.schema) != nil {
			if reload := dui.TargetedElementValueReload[r.value]; reload != nil {
				reload()
			}
			return false
		}
		r.value.Set(tmp)
	}
	after := go_binding.SavedValue(root, field.Schema)
	if reflect.DeepEqual(before, after) {
		if op != "" {
			dui.reload()
		}
		return true
	}
	notify := func() {
		data_binding_renderer.Updated(target, weak.Make(w.Host), entity)
		dui.resetGI(entity.StageData.Description.Mesh)
	}
	h := &detailsDataChangeHistory{From: before, To: after, ValueChangeProcedure: func(v reflect.Value) {
		if _, err := restoreComponentValue(target, version, field.Name, v.Interface()); err != nil {
			slog.Warn("restore nested field", "error", err)
			return
		}
		notify()
		dui.reload()
	}}
	notify()
	w.ed.History().Add(h)
	if op != "" || strings.EqualFold(r.schema.Name, "name") {
		dui.reload()
	}
	return true
}
