package automation

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	mt "kaijuengine.com/editor/mesh_terrain"
)

// Keep the lightweight catalog useful on its own. The inspector and
// foliage palette use different methods from replayable mesh operations.
func terrainToolDiscovery(id string) (any, error) {
	tools := mt.Tools()
	catalog := make([]Args, 0, len(tools)+2)
	for _, t := range tools {
		entry := Args{"id": t.ID, "group": t.Group, "name": t.Name, "method": "terrain.patch", "op": "tool"}
		if t.ID == id {
			describeTerrainOperation(entry, t)
			return entry, nil
		}
		catalog = append(catalog, entry)
	}
	foliage := Args{"id": "foliage", "group": "Foliage", "name": "Foliage", "method": "terrain.patch", "op": "foliage"}
	inspect := Args{"id": "inspect", "group": "Edit", "name": "Mesh Inspector", "method": "terrain.inspect"}
	switch id {
	case "":
		return append(catalog, foliage, inspect), nil
	case "foliage":
		foliage["usage"] = "Create a species with its project mesh ID. Supply index to edit an existing species. Select candidate IDs with terrain.select_foliage before moving or erasing individual plants."
		foliage["required"] = []string{"op", "species.mesh"}
		fields := Args{
			"mesh":     Args{"type": "string", "help": "Static mesh asset ID from Content."},
			"material": Args{"type": "string", "help": "Project material ID for all placements."},
		}
		for _, f := range mt.SpeciesFields() {
			key := strings.TrimPrefix(f.ID, "plant")
			name := strings.ToLower(key[:1]) + key[1:]
			fields[name] = Args{"name": f.Label, "type": terrainFieldType("KaijuTerrainSpecies", name), "help": f.Help}
		}
		foliage["fields"] = Args{"species": Args{"type": "table", "fields": fields}, "index": Args{"type": "integer", "help": "One-based species to update. Omit to append."}}
		foliage["placementFields"] = terrainClasses["KaijuPlantEdit"]
		foliage["placementOp"] = "editFoliage"
		foliage["modes"] = []string{"single", "paint", "move", "erase", "reapply", "fill", "reset"}
		foliage["template"] = Args{"op": "foliage", "species": Args{"density": .05, "spacing": 1, "maxSlope": 45, "minScale": .8, "maxScale": 1.2, "alignNormal": true, "randomYaw": true}}
		foliage["placementTemplate"] = Args{"op": "editFoliage", "index": 1, "edit": Args{"action": "single", "center": []int{0, 0, 0}}}
		foliage["constraints"] = []string{"Paint uses positive radius. Signed strength adds or removes density. Fill paints the whole mask.", "Move requires candidates. Erase requires candidates or positive radius. Reapply removes scatter overrides in the selection or brush area.", "Reset requires candidate IDs from terrain.inspect{detail='pins',index=1}. It removes manual pins or restores procedural plants, even for hidden species, exclusions and detached pins."}
		foliage["limits"] = Args{"species": 128, "candidates": 1000000, "placements": 100000}
		return foliage, nil
	case "inspect":
		inspect["usage"] = "Inspect the current draft or pass a saved path. Request detail='topology' for bounds, sections and edge counts. Read evaluated vertex attributes with terrain.sample using a one-based vertex index."
		inspect["template"] = Args{"detail": "topology"}
		inspect["fields"] = terrainClasses["KaijuTerrainInspect"]
		inspect["sample"] = Args{"method": "terrain.sample", "vertex": 1}
		return inspect, nil
	default:
		return nil, fmt.Errorf("unknown Mesh Terrain tool %q, use terrain.tools() to list available IDs", id)
	}
}

// Use the same settings as the workspace. The template is a patch edit,
// so scripts can customize it without guessing at implicit zero values.
func describeTerrainOperation(entry Args, t mt.Tool) {
	id := t.ID
	controls := append(mt.ToolControls(id), "opLabel", "opHidden")
	switch id {
	case "boolean":
		controls = append(controls, "opDelta", "opScale", "opSegments")
	case "editAttributes":
		controls = append(controls, "opSection")
	case "paint", "vertexPaint":
		controls = append(controls, "opNormal")
	}
	edit := Args{"op": "tool", "tool": id}
	fields, brush := Args{}, Args{}
	defaults := mt.DefaultOperation(id)
	for _, f := range append(mt.ToolFields(), mt.ToolField{ID: "opHidden", Label: "Hidden", Help: "Skip the operation during evaluation."}) {
		if !slices.Contains(controls, f.ID) {
			continue
		}
		values := reflect.ValueOf(defaults)
		class, target, params := "KaijuTerrainEdit", fields, edit
		if strings.HasPrefix(f.ID, "brush") {
			values = reflect.ValueOf(defaults.Brush)
			class, target = "KaijuTerrainBrush", brush
			if edit["brush"] == nil {
				edit["brush"] = Args{}
			}
			params = edit["brush"].(Args)
		}
		key := strings.TrimLeft(f.ID, "abcdefghijklmnopqrstuvwxyz")
		field, ok := values.Type().FieldByName(key)
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		spec := Args{"name": f.Label, "help": f.Help, "type": terrainFieldType(class, name)}
		target[name] = spec
		v := values.FieldByIndex(field.Index)
		if v.Kind() != reflect.Pointer || !v.IsNil() {
			params[name] = v.Interface()
		}
		if f.Kind == "select" {
			options := mt.ToolChoices(id, f.ID)
			spec["choices"] = options
			if name == "mode" {
				entry["modes"] = options
			}
			if v.IsZero() && len(options) > 0 {
				params[name] = options[0]
			}
		}
		if value, ok := params[name]; ok {
			spec["default"] = value
		}
	}
	if len(brush) > 0 {
		fields["brush"] = Args{"type": "table", "fields": brush}
	}
	if slices.Contains(controls, "points") {
		fields["points"] = Args{"type": "number[][]", "help": "Ordered local XYZ triples. Brush paths stamp each point instead of center."}
	}
	if slices.Contains(controls, "source") {
		fields["mesh"] = Args{"type": "string", "help": "Static mesh asset ID, mutually exclusive with source."}
		fields["source"] = Args{"type": "table", "fields": terrainClasses["KaijuTerrainMesh"], "help": "Mesh snapshot with positions (XYZ triples) and indices (zero-based triangle list)."}
	}
	if slices.Contains(controls, "raster") {
		fields["texture"] = Args{"type": "string", "help": "Project texture asset ID."}
		fields["image"] = Args{"type": "string", "help": "PNG, JPEG or little-endian R16 under Content/ or Imports/. R16 needs r16Width and r16Height."}
		fields["r16Width"] = Args{"type": "integer"}
		fields["r16Height"] = Args{"type": "integer"}
		fields["raster"] = Args{"type": "table", "fields": terrainClasses["KaijuTerrainRaster"], "help": "Width, height and row-major values as {width=2,height=2,values={0,1,1,0}}. Supply only one of image, texture and raster."}
	}
	entry["fields"], entry["template"] = fields, edit
	entry["usage"] = "Use the template to include workspace defaults. Give operations unique labels within named layers. Inspect current edits before updating only the requested fields."
	entry["example"] = terrainToolExample(t)
	entry["update"] = Args{"op": "update", "targetLabel": t.Name + " 1", "hidden": true}
	entry["workspaceHelp"] = mt.ToolInstruction(id)
	entry["limits"] = Args{"vertices": mt.MaxVertices, "triangles": mt.MaxTriangles, "sections": mt.MaxSections, "channels": 128}
	terrainToolRequirements(entry, t)
}

// Keep example assets inline so this works in a new private draft, too.
func terrainToolExample(t mt.Tool) string {
	lines := []string{"local terrain = kaiju.terrain", "local d = terrain.inspect()", "local edit = terrain.tools{tool='" + t.ID + "'}.template", "edit.label = '" + t.Name + " 1'"}
	switch t.ID {
	case "heightmap", "texture":
		lines = append(lines, "edit.raster = {width=2,height=2,values={0,1,1,0}}")
	case "convert", "mesh":
		lines = append(lines, "edit.source = {positions={{-2,1,-1},{0,1,2},{2,1,-1}},indices={0,1,2}}")
	case "spline", "splineRemesh":
		lines = append(lines, "edit.points = {{-3,1,-3},{3,1,3}}")
	case "paintSmooth":
		lines = append(lines, "edit.channel = assert(d.channels[1], 'Paint an attribute first')")
	}
	return strings.Join(append(lines, "terrain.patch{revision=d.revision,edits={edit}}"), "\n")
}

func terrainFieldType(class, name string) string {
	for _, field := range terrainClasses[class] {
		if field.Name == name {
			return field.Type
		}
	}
	return ""
}

func terrainToolRequirements(entry Args, t mt.Tool) {
	required := []string{"op", "tool"}
	var rules []string
	limits := entry["limits"].(Args)
	if t.Group == "Sculpt" || t.Group == "Paint" && t.ID != "attribute" {
		rules = append(rules, "Use a positive radius for stamps, falloff from 0 to 1 and nonzero strength for an effect. Negative strength reverses displacement or restores paint.")
		limits["iterations"] = 100
		if t.ID != "paint" && t.ID != "vertexPaint" {
			required = append(required, "radius")
		}
	}
	if t.Group == "Shapes" || t.Group == "Create" || t.Group == "Edit" || t.ID == "boolean" || t.ID == "texture" || t.ID == "remesh" || t.ID == "splineRemesh" {
		rules = append(rules, "Use a separate unmasked layer at full opacity for topology or section changes.")
	}
	if t.Group == "Shapes" && t.ID != "plane" {
		limits["segments"] = 1024
		rules = append(rules, "Use positive full dimensions. The disc lies in XZ. Revolved shapes use at least three radial segments.")
	}
	switch t.ID {
	case "heightmap", "texture":
		entry["requireOneOf"] = []string{"texture", "image", "raster"}
		if t.ID == "texture" {
			required = append(required, "radius")
			limits["iterations"] = 8
			rules = append(rules, "Up to eight adaptive refinement passes. Zero disables refinement.")
		}
	case "mesh", "convert":
		entry["requireOneOf"] = []string{"mesh", "source"}
	case "spline", "splineRemesh":
		required = append(required, "points", "radius")
		rules = append(rules, "Use at least two points, three for closed paths. Y is elevation, XZ defines the path.")
	case "brush", "patch":
		required = append(required, "radius")
	case "lattice":
		required = append(required, "radius")
		rules = append(rules, "Omit points for the default bend or provide eight offsets, varying X fastest then Y then Z.")
	case "boolean":
		entry["requireOneOf"] = []string{"radius", "size", "mesh", "source"}
		rules = append(rules, "A source cutter must be closed and consistently wound. It overrides primitive settings. Trim leaves an opening. Add and subtract generate caps.")
	case "paint", "vertexPaint":
		if t.ID == "paint" {
			required = append(required, "channel")
		}
		rules = append(rules, "Brush and smooth need a positive radius. Lasso needs at least three points and projects along normal. For triangle, flood or section supply brush.hitFace or a center near the target face.")
		entry["requiredByMode"] = Args{"brush": []string{"radius"}, "smooth": []string{"radius"}, "lasso": []string{"points"}}
	case "paintSmooth":
		required = append(required, "channel")
		rules = append(rules, "Choose an existing channel listed by terrain.inspect().")
	case "paintErase":
		required = append(required, "channel")
		rules = append(rules, "Vertex order and indices must match the layer input.")
	case "attribute":
		required = append(required, "channel")
		entry["requiredByAction"] = Args{"copy": []string{"brush.name"}, "rename": []string{"brush.name"}}
		rules = append(rules, "Rename and copy require brush.name. Pack writes to brush.channels drawn from rgba. Height and slope use value as the start and strength as the signed transition width.")
	case "erase", "sculptMax":
		rules = append(rules, "Vertex order and indices must match the layer input.")
	case "merge":
		rules = append(rules, "Pair modes require distinct existing section and otherSection IDs.")
	case "heightFlatten":
		rules = append(rules, "Value is a local Y coordinate, or a nonnegative radius when brush.sphereCenter is set.")
	case "twist":
		rules = append(rules, "Strength is an angle in radians around normal.")
	case "move", "pull", "pullSharp":
		rules = append(rules, "Set delta to the drag vector. Strength scales its displacement.")
	case "slopeErode":
		rules = append(rules, "brush.slope is the angle of repose in degrees. Set erosionBias to -1 to deposit or +1 to remove material.")
	case "stitch":
		rules = append(rules, "Fill needs a simple closed boundary of at most 4096 edges. Bridge needs two oppositely wound borders.")
	}
	if t.ID == "remesh" || t.ID == "splineRemesh" {
		limits["iterations"] = 8
		entry["requiredByMode"] = Args{"remesh": []string{"frequency"}}
		rules = append(rules, "Use up to eight passes. Adaptive remesh mode requires positive frequency as the target edge length.")
	}
	entry["required"] = required
	if len(rules) > 0 {
		entry["constraints"] = rules
	}
}
