package mesh_terrain_workspace

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// Only fields declared here may be edited. The same descriptors build the
// markup, read committed controls and repopulate them after document changes.
type field = terrain.ToolField

var documentFields = []field{
	{ID: "docName", Label: "Name", Kind: "text", Help: "The terrain name determines the file name on first save."},
	{ID: "docCollision", Label: "Collision", Kind: "check", Help: "Generate collision when publishing the terrain to Stage."},
	{ID: "docSectionTriangleLimit", Label: "Face budget", Kind: "number", Help: "Split oversized sections for Clusters, Compile and Publish after the complete layer stack. Zero keeps authored sections."},
}
var layerFields = []field{
	{ID: "layerName", Label: "Name", Kind: "text", Help: "Rename the active layer."},
	{ID: "layerPriority", Label: "Priority", Kind: "number", Help: "Replay lower numbers first within each sibling group. Equal priorities follow stack order."},
	{ID: "layerBlend", Label: "Blend", Kind: "select", Help: "Use all displacements or keep only changes that raise or lower the surface."},
	{ID: "layerOpacity", Label: "Opacity", Kind: "number", Help: "Blend layer edits from 0 to 1. Keep topology edits at full opacity."},
	{ID: "layerMask", Label: "Mask", Kind: "text", Help: "Weight channel from an earlier layer. Leave blank to affect the whole mesh."},
	{ID: "layerInvertMask", Label: "Invert mask", Kind: "check", Help: "Use one minus the weight from the layer mask."},
}
var speciesFields = terrain.SpeciesFields()
var toolFields = terrain.ToolFields()

func key(id string) string { return strings.TrimLeft(id, "abcdefghijklmnopqrstuvwxyz") }

func fieldValue(model any, id string) reflect.Value {
	value := reflect.ValueOf(model).Elem()
	if strings.HasPrefix(id, "hlod") {
		return value.FieldByName(id[len("hlod2"):])
	}
	if strings.HasPrefix(id, "brush") {
		value = value.FieldByName("Brush")
	}
	return value.FieldByName(key(id))
}

func fieldText(v reflect.Value) string {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return ""
		}
		return fieldText(v.Elem())
	case reflect.Array:
		var parts []string
		for i := 0; i < v.Len(); i++ {
			parts = append(parts, fieldText(v.Index(i)))
		}
		return strings.Join(parts, " ")
	case reflect.Float32, reflect.Float64:
		return strconv.FormatFloat(v.Float(), 'g', -1, v.Type().Bits())
	default:
		return fmt.Sprint(v.Interface())
	}
}

func setValue(v reflect.Value, text string) error {
	text = strings.TrimSpace(text)
	switch v.Kind() {
	case reflect.Pointer:
		if text == "" {
			v.SetZero()
			return nil
		}
		value := reflect.New(v.Type().Elem())
		if err := setValue(value.Elem(), text); err != nil {
			return err
		}
		v.Set(value)
	case reflect.Array:
		parts := strings.Fields(strings.ReplaceAll(text, ",", " "))
		if len(parts) != v.Len() {
			return fmt.Errorf("enter %d numbers", v.Len())
		}
		value := reflect.New(v.Type()).Elem()
		for i, s := range parts {
			if err := setValue(value.Index(i), s); err != nil {
				return err
			}
		}
		v.Set(value)
	case reflect.Int:
		n, err := strconv.Atoi(text)
		if err != nil {
			return fmt.Errorf("enter a whole number")
		}
		v.SetInt(int64(n))
	case reflect.Float32, reflect.Float64:
		x, err := strconv.ParseFloat(text, v.Type().Bits())
		if err != nil || matrix.IsInf(x, 0) || matrix.IsNaN(x) {
			return fmt.Errorf("enter a finite number")
		}
		v.SetFloat(x)
	case reflect.Bool:
		v.SetBool(text == "true")
	case reflect.String:
		v.SetString(text)
	default:
		return fmt.Errorf("unsupported terrain property")
	}
	return nil
}

func (w *Workspace) fillFields(fields []field, model any) {
	for _, f := range fields {
		v := fieldValue(model, f.ID)
		switch f.Kind {
		case "vector", "color":
			for i := 0; i < v.Len(); i++ {
				w.el(f.ID + strconv.Itoa(i)).UI.ToInput().SetTextWithoutEvent(fieldText(v.Index(i)))
			}
		case "check":
			w.el(f.ID).UI.ToCheckbox().SetCheckedWithoutEvent(v.Bool())
		case "select":
			control := w.el(f.ID).UI.ToSelect()
			control.ClearOptions()
			options := choices(w.op.Tool, f.ID)
			for _, name := range options {
				control.AddOption(terrainChoice(w.messages(), name), name)
			}
			if v.String() == "" {
				control.PickOptionWithoutEvent(0)
			} else {
				control.PickOptionWithoutEvent(slices.Index(options, v.String()))
			}
		default:
			w.el(f.ID).UI.ToInput().SetTextWithoutEvent(fieldText(v))
		}
	}
}

func (w *Workspace) editField(e *document.Element) {
	id := e.Attribute("data-field")
	kind := e.Attribute("data-kind")
	var text string
	switch kind {
	case "check":
		text = strconv.FormatBool(e.UI.ToCheckbox().IsChecked())
	case "select":
		text = e.UI.ToSelect().Value()
	default:
		text = e.UI.ToInput().Text()
	}
	edit := func(model any) error {
		v := fieldValue(model, id)
		if axis := e.Attribute("data-axis"); axis != "" {
			i, _ := strconv.Atoi(axis)
			v = v.Index(i)
		}
		return setValue(v, text)
	}
	switch {
	case strings.HasPrefix(id, "op"), strings.HasPrefix(id, "brush"):
		previous := w.op
		if err := edit(&w.op); err != nil {
			w.status(w.terrainDiagnostic(err))
			w.showTool()
			return
		}
		w.op.ClearIncompatiblePaintPoints(previous.Mode)
		if strings.HasPrefix(id, "opCage") {
			if err := w.op.ResampleCage(previous); err != nil {
				w.op = previous
				w.status(w.terrainDiagnostic(err))
				w.showTool()
				return
			}
			w.showPoints()
		}
		if id == "brushIsolate" && w.op.Brush.Isolate && w.op.Selection == nil {
			if w.view.graph != nil {
				w.op.Selection = w.view.graph.resolve(w.view.elements)
			}
			if w.op.Selection == nil {
				w.status(w.messages().Label("editor.terrain.chooseVerticesOrFacesInMeshInspector", "Choose vertices or faces in Mesh Inspector, then enable Isolate selection."))
			}
		}
		// A numeric value (for instance the split radius) can expose a
		// different set of controls just as a mode selection can.
		if id == "brushAction" || id == "opMode" && terrain.IsPaintTool(w.op.Tool) || !slices.Equal(terrain.VisibleToolControls(previous), terrain.VisibleToolControls(w.op)) {
			w.showTool()
		}
		if id == "opChannel" || id == "opMask" {
			w.view.channel = ""
		}
		if w.preview != nil {
			w.refreshTrial()
		} else if id == "opChannel" || id == "opMask" || id == "opMode" || id == "brushPaintView" || id == "brushFlatShading" || id == "brushIsolate" {
			w.view.refresh()
		} else {
			w.view.showPath()
		}
	case strings.HasPrefix(id, "plant"):
		w.editSpecies(edit)
	case strings.HasPrefix(id, "layer"):
		w.editLayer(edit)
	case strings.HasPrefix(id, "hlod"):
		i := int(id[len("hlod")]) - '2'
		w.outcome(w.session.Edit(func(d *terrain.Document) error {
			if i < 0 || i >= len(d.HLODLevels) {
				return fmt.Errorf("HLOD level %d is unavailable", i+2)
			}
			return edit(&d.HLODLevels[i])
		}), "HLOD level updated.")
	case strings.HasPrefix(id, "doc"):
		w.outcome(w.session.Edit(func(d *terrain.Document) error {
			if err := edit(d); err != nil {
				return err
			}
			if id == "docHLODDistance" && d.HLODDistance == 0 {
				d.HLODLevels = nil
			}
			return nil
		}), "Terrain settings updated.")
	}
}

// Localize only the UI copy. Callers such as automation retain the original error.
func (w *Workspace) terrainDiagnostic(err error) string {
	if d, ok := err.(*localization.Diagnostic); ok && len(d.Args) == 1 {
		switch d.Format {
		case "output %d requires Water with nonnegative bank width and offset":
			return w.messages().FormatLabel("editor.terrain.edits.water", "output {value} requires Water with nonnegative bank width and offset", localization.Args{"value": d.Args[0]})
		case "output %d needs a unique channel name":
			return w.messages().FormatLabel("editor.terrain.edits.unique", "output {value} needs a unique channel name", localization.Args{"value": d.Args[0]})
		case "invalid output blend %q":
			return w.messages().FormatLabel("editor.terrain.edits.blend", "invalid output blend {value}", localization.Args{"value": fmt.Sprintf("%q", d.Args[0])})
		case "output %d needs finite settings and opacity in [0,1]":
			return w.messages().FormatLabel("editor.terrain.edits.opacity", "output {value} needs finite settings and opacity in [0,1]", localization.Args{"value": d.Args[0]})
		case "texture output %d expects sample, coverage, constant, height, red, green, blue or alpha":
			return w.messages().FormatLabel("editor.terrain.edits.texture", "texture output {value} expects sample, coverage, constant, height, red, green, blue or alpha", localization.Args{"value": d.Args[0]})
		case "%s output needs sample, coverage or constant":
			return w.messages().FormatLabel("editor.terrain.edits.tool", "{value} output needs sample, coverage or constant", localization.Args{"value": d.Args[0]})
		case "output %s needs a source mesh":
			return w.messages().FormatLabel("editor.terrain.edits.source", "output {value} needs a source mesh", localization.Args{"value": d.Args[0]})
		case "terrain needs a static material, got %q":
			return w.messages().FormatLabel("editor.terrain.edits.static", "terrain needs a static material, got {value}", localization.Args{"value": fmt.Sprintf("%q", d.Args[0])})
		}
	}
	text := err.Error()
	var n int
	if strings.HasPrefix(text, "enter ") {
		if _, e := fmt.Sscanf(text, "enter %d numbers", &n); e == nil && text == fmt.Sprintf("enter %d numbers", n) {
			return w.messages().FormatLabel("editor.terrain.report.enterNumbers", "enter {count} numbers", localization.Args{"count": n})
		}
	}
	if strings.HasPrefix(text, "HLOD level ") {
		if _, e := fmt.Sscanf(text, "HLOD level %d is unavailable", &n); e == nil && text == fmt.Sprintf("HLOD level %d is unavailable", n) {
			return w.messages().FormatLabel("editor.terrain.report.noHlod", "HLOD level {level} is unavailable", localization.Args{"level": n})
		}
	}
	return terrainFeedback(w.messages(), text)
}
