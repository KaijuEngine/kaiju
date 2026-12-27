package mesh_terrain_workspace

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

// Only fields declared here may be edited. The same descriptors build the
// markup, read committed controls and repopulate them after document changes.
type field struct{ ID, Label, Kind, Help string }

func (f field) Axes() []int {
	if f.Kind == "vector" {
		return []int{0, 1, 2}
	}
	if f.Kind == "color" {
		return []int{0, 1, 2, 3}
	}
	return nil
}

var documentFields = []field{
	{"docName", "Name", "text", "The terrain name determines the file name on first save."},
	{"docCollision", "Collision", "check", "Generate collision when publishing the terrain to Stage."},
}
var layerFields = []field{
	{"layerName", "Name", "text", "Rename the active layer."},
	{"layerBlend", "Blend", "select", "Use all displacements or keep only changes that raise or lower the surface."},
	{"layerOpacity", "Opacity", "number", "Blend layer edits from 0 to 1. Keep topology edits at full opacity."},
	{"layerMask", "Mask", "text", "Weight channel from an earlier layer. Leave blank to affect the whole mesh."},
	{"layerInvertMask", "Invert mask", "check", "Use one minus the weight from the layer mask."},
}
var speciesFields = []field{
	{"plantName", "Name", "text", "Label for this set of placements."},
	{"plantMask", "Channel", "text", "Paint this channel with Attribute Paint. Leave blank for the entire mesh."},
	{"plantDensity", "Density / m²", "number", "Candidates per square meter before channel, slope and spacing checks."},
	{"plantSpacing", "Spacing", "number", "Minimum distance between two instances of this species."},
	{"plantMinSlope", "Min slope", "number", "Minimum inclination from the upward axis, in degrees."},
	{"plantMaxSlope", "Max slope", "number", "Maximum inclination in degrees. Values above 90 include overhangs."},
	{"plantMinHeight", "Min height", "number", "Minimum Y. Set both heights to zero for no height limits."},
	{"plantMaxHeight", "Max height", "number", "Maximum Y. Set both heights to zero for no height limits."},
	{"plantMinScale", "Min scale", "number", "Smallest uniform scale."},
	{"plantMaxScale", "Max scale", "number", "Largest uniform scale."},
	{"plantOffset", "Offset", "number", "Distance from the surface along its normal."},
	{"plantSeed", "Seed", "number", "Change the seed to randomize placement."},
	{"plantAlignNormal", "Align to normal", "check", "Tilt plants to follow surface slope."},
	{"plantRandomYaw", "Random yaw", "check", "Turn each instance independently."},
	{"plantHidden", "Hidden", "check", "Keep these settings but omit this species from the preview and Stage."},
}
var toolFields = []field{
	{"opMode", "Mode", "select", "Select how this tool combines its result with the mesh."},
	{"opCutter", "Cutter", "select", "Choose a solid shape. For a horizontal tunnel, rotate a cylinder or capsule by 90 degrees around X."},
	{"opCenter", "Center", "vector", "Local XYZ position. Click the surface to position a tool."},
	{"opSize", "Size", "vector", "Full width, height and depth. Height scales imported heights."},
	{"opSegments", "Segments", "number", "Cells per axis, radial sides or step count. Set to zero for the source heightmap resolution."},
	{"opSegmentsX", "Cells X", "number", "Override the horizontal cell count. Zero uses Segments."},
	{"opSegmentsZ", "Cells Z", "number", "Override the depth cell count. Zero uses Segments."},
	{"opRadius", "Radius", "number", "Brush or modifier radius in terrain units."},
	{"opStrength", "Strength", "number", "Displacement or blending strength. A negative displacement reverses the direction."},
	{"opFalloff", "Falloff", "number", "Fraction of the radius used for the transition, from 0 to 1."},
	{"brushProfile", "Profile", "select", "Transition curve across the falloff region."},
	{"opNormal", "Direction", "vector", "Normal for projection, deformation or cutting."},
	{"opDelta", "Translation", "vector", "Movement along local X, Y and Z."},
	{"opRotation", "Rotation", "vector", "Euler angles in degrees."},
	{"opScale", "Scale", "vector", "Per-axis scale about the current pivot."},
	{"opSection", "Section", "number", "Section ID for normal smoothing or destination for a split or pair merge. A split into zero creates a new section."},
	{"opOtherSection", "From section", "number", "Pair merges this section into the destination section."},
	{"opSectionsX", "Sections X", "number", "Number of columns along X. Set to zero for automatic partitioning."},
	{"opSectionsY", "Sections Y", "number", "Number of vertical divisions along Y. Use to separate stacked surfaces."},
	{"opSectionsZ", "Sections Z", "number", "Number of rows along Z. Set to zero for automatic partitioning."},
	{"opMaxTriangles", "Face limit", "number", "Maximum triangles per section. Set to zero to disable the limit."},
	{"opFrequency", "Frequency", "number", "Noise frequency or target edge length for remeshing."},
	{"opIterations", "Iterations", "number", "Passes, copies or octaves."},
	{"opSeed", "Seed", "number", "Change the seed for a different noise pattern."},
	{"opValue", "Target", "number", "The target height, channel value, reference level or stitch tolerance."},
	{"opColor", "RGBA", "color", "Vertex color values from zero to one in red, green, blue, alpha order."},
	{"brushChannels", "Components", "text", "Vertex color components to paint. Pack copies a weight channel into these components for use in Material Studio."},
	{"brushAction", "Action", "select", "Modify a named channel across the entire mesh."},
	{"opChannel", "Channel", "text", "Weight channel name. For modifiers, leave blank to displace geometry."},
	{"brushName", "Destination", "text", "Target name for Copy or Rename."},
	{"opMask", "Mask", "text", "Limit influence by a painted channel. Leave blank to use no mask."},
	{"brushInvertMask", "Invert mask", "check", "Use one minus the mask weight."},
	{"brushConnected", "Connected only", "check", "Stay on the connected surface under the brush."},
	{"brushSide", "Side", "select", "Allow both directions or restrict flattening to raise or lower."},
	{"brushSnap", "Height step", "number", "Snap flattening to an increment. Zero disables snapping."},
	{"brushPlaneOrigin", "Plane origin", "text", "Lock the plane to X Y Z. Clear to use the stroke center."},
	{"brushSphereCenter", "Radial origin", "text", "Enter X Y Z for spherical heights. Clear for vertical height."},
	{"brushSlope", "Slope (°)", "text", "Slope limit from 0 to 89 degrees. Leave blank for 30."},
	{"brushErosionBias", "Erosion bias", "number", "Set to -1 to deposit material or +1 to remove it."},
	{"brushSmoothingBlend", "Smoothing", "number", "Blend smoothing into erosion, from 0 to 1."},
}

func key(id string) string { return strings.TrimLeft(id, "abcdefghijklmnopqrstuvwxyz") }

func fieldValue(model any, id string) reflect.Value {
	value := reflect.ValueOf(model).Elem()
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
				control.AddOption(name, name)
			}
			if v.String() == "" {
				control.PickOptionWithoutEvent(0)
			} else {
				control.PickOptionByLabelWithoutEvent(v.String())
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
		previousMode := w.op.Mode
		if err := edit(&w.op); err != nil {
			w.status(err.Error())
			w.showTool()
			return
		}
		if id == "opMode" || id == "opCutter" {
			if previousMode == "lasso" && w.op.Mode != "lasso" {
				w.op.Points = nil
			}
			w.showTool()
		}
		if w.preview != nil {
			w.refreshTrial()
		} else if id == "opChannel" || id == "opMask" || id == "opMode" {
			w.view.refresh()
		} else {
			w.view.showPath()
		}
	case strings.HasPrefix(id, "plant"):
		w.editSpecies(edit)
	case strings.HasPrefix(id, "layer"):
		w.editLayer(edit)
	case strings.HasPrefix(id, "doc"):
		w.outcome(w.session.Edit(func(d *terrain.Document) error { return edit(d) }), "Terrain settings updated.")
	}
}
