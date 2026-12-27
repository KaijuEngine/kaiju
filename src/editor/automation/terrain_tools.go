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
			if id == "transform" {
				entry["selection"] = "Optional selection={vertices={1,2},faces={3},action='transform',geometry=true,pivot={0,0,0}} uses one-based input IDs. Use delta, rotation and scale for transform. Offset and extrude take selection.amount in terrain units. Inset and outset use a fraction. Delete, clean and disconnect edit topology. Read live terrain.view().selection.edit."
			}
			return entry, nil
		}
		catalog = append(catalog, entry)
	}
	foliage := Args{"id": "foliage", "group": "Foliage", "name": "Foliage", "method": "terrain.patch", "op": "foliage"}
	inspect := Args{"id": "inspect", "group": "Edit", "name": "Mesh Inspector", "method": "terrain.inspect"}
	inspect["viewport"] = "With the live inspector active, terrain.set_view{mode='Shaded',diagnostics={material='checkerboard',uvSeams=true,indices='edge'},selection={mode='face',drag='path'}} enables Mesh Inspector overlays. Read terrain.view() for options. terrain.pick returns the current elementID."
	inspect["uvSets"] = "Choose a saved name from terrain.view().uvSets with terrain.set_view{diagnostics={uvSet='Rock'}}. The active inspector shows its UVs and tangent frame. terrain.pick reports uv and activeUV. Use uvSet='' to return to UV0."
	switch id {
	case "":
		return append(catalog, foliage, inspect), nil
	case "foliage":
		foliage["usage"] = "Create a species with its project mesh ID. Use the template for workspace defaults and set seed to the next 1-based species index. Supply index or unique name to update a species. Select candidate IDs with terrain.select_foliage before moving or erasing individual plants. In the live inspector, terrain.set_tool accepts a one-based placement within the selected species instead of candidates."
		foliage["required"] = []string{"op", "species.mesh"}
		fields := Args{
			"mesh":                      Args{"type": "string", "help": "Static mesh asset ID from Content."},
			"material":                  Args{"type": "string", "help": "Project material ID for all placements."},
			"runtimeVirtualTexture":     Args{"type": "string", "help": "RVT asset ID written by each published placement. Empty clears all targets."},
			"additionalVirtualTextures": Args{"type": "string[]", "help": "Up to three more distinct RVT asset IDs for this species."},
		}
		for _, f := range mt.SpeciesFields() {
			key := strings.TrimPrefix(f.ID, "plant")
			name := strings.ToLower(key[:1]) + key[1:]
			fields[name] = Args{"name": f.Label, "type": terrainFieldType("KaijuTerrainSpecies", name), "help": f.Help}
			if f.Kind == "select" {
				choices := mt.ToolChoices("foliage", f.ID)
				fields[name].(Args)["choices"] = choices
				fields[name].(Args)["default"] = choices[0]
			}
		}
		defaults := mt.DefaultOperation("foliage")
		foliage["fields"] = Args{
			"species":  Args{"type": "table", "fields": fields},
			"index":    Args{"type": "integer", "help": "One-based species to update. Omit both selectors to append."},
			"name":     Args{"type": "string", "help": "Unique species name instead of index."},
			"radius":   Args{"type": "number", "name": "Radius", "default": defaults.Radius, "help": "Brush radius in terrain units. Supply edit.radius in editFoliage or settings.radius in terrain.set_tool."},
			"strength": Args{"type": "number", "name": "Strength", "default": defaults.Strength, "help": "Density paint strength. Use negative values to remove density. Supply edit.strength or settings.strength."},
		}
		foliage["speciesOps"] = []string{"foliage", "duplicateFoliage", "removeFoliage"}
		foliage["duplicateTemplate"] = Args{"op": "duplicateFoliage", "index": 1}
		foliage["placementFields"] = terrainClasses["KaijuPlantEdit"]
		foliage["placementOp"] = "editFoliage"
		foliage["modes"] = []string{"single", "paint", "move", "erase", "reapply", "fill", "reset", "reattach", "snap", "transform", "resetTransform"}
		foliage["workspaceModes"] = mt.FoliageModes()
		foliage["template"] = Args{"op": "foliage", "species": Args{"name": "Species", "seed": 1, "density": .05, "spacing": 1, "maxSlope": 45, "minScale": .8, "maxScale": 1.2, "alignNormal": true, "randomYaw": true}}
		foliage["placementTemplate"] = Args{"op": "editFoliage", "index": 1, "edit": Args{"action": "single", "center": []int{0, 0, 0}}}
		foliage["constraints"] = []string{
			"Set brushGroup on several visible species to paint, fill, place singles, erase or reapply them together. Explicit candidates always target just the selected species. Single mode cycle advances through visible group members.",
			"With no reapply options checked, restore procedural moves, exclusions and suppressed manual pins. Check reapplyMoves or reapplyExclusions to restore only those overrides. The other reapply options check stored pins and mark failures suppressed until moved or rechecked.",
			"Paint uses positive radius. Signed strength adds or removes density. Fill paints the whole mask. Use negative strength to clear it.",
			"Move requires candidates. Use terrain.select_foliage{index=1,all=true} for the entire species. Erase requires candidates or positive radius. Reapply removes scatter overrides in the selection or brush area.",
			"Reset requires candidate IDs from terrain.inspect{detail='pins',index=1}. It removes manual pins or restores procedural plants, even for hidden species, exclusions and detached pins.",
			"Reattach snaps one stored pin, including a detached pin after topology changes, to the nearest surface at center. Supply its ID in candidates. Exclusions cannot be moved.",
			"Use terrain.select_foliage{index=1,invalid=true} to find detached or floating plants. Snap uses candidates and reattaches these plants at their last anchors or displaced locations.",
			"Area erase honors eraseDensity. Area reapply with reapplyDensity adjusts the original count by densityAdjustmentFactor. Explicit selections bypass density targets.",
			"Use action='transform' with candidates and any of rotation (absolute XYZ degrees), scale (positive XYZ) or offset (extra terrain-local XYZ translation). Omitted fields are preserved. Placement rows include override when edited.",
			"Use action='resetTransform' with candidates to restore all generated values or supply reset={'rotation','scale','offset'} with only the desired fields. Read detail='overrides',index=1 for all edited IDs including hidden plants. Reapply can reset each field by selection or radius.",
		}
		foliage["limits"] = Args{"species": 128, "candidates": 1000000, "placements": 100000}
		return foliage, nil
	case "inspect":
		inspect["usage"] = "Inspect the current draft or pass a saved path. Request detail='topology' for bounds, sections and edge counts. Read evaluated vertex attributes with terrain.sample using a one-based vertex index. In the live editor, use terrain.set_tool with tool='inspect' and one-based vertex or face. Read the artist's selection with terrain.inspector()."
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
	// The stack's Toggle button controls Hidden outside the property panel.
	controls := append(mt.ToolControls(id), "opHidden")
	edit := Args{"op": "tool", "tool": id}
	fields, brush := Args{}, Args{}
	defaults := mt.DefaultOperation(id)
	if t.Group == "Shapes" {
		edit["shapeVersion"] = defaults.ShapeVersion
		fields["shapeVersion"] = Args{"type": "integer", "default": defaults.ShapeVersion, "help": "Primitive generator revision. Keep the template value for new shapes. Omitted or zero replays legacy topology."}
	}
	visibility := func(control string, spec Args) {
		if visible, condition := mt.ToolControlVisibility(defaults, control); condition != "" {
			spec["visibleWhen"] = condition
			spec["visibleByDefault"] = visible
		}
	}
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
		spec := Args{"name": f.ShapeLabel(id), "help": f.Help, "type": terrainFieldType(class, name)}
		visibility(f.ID, spec)
		if name == "frequency" && id != "noise" {
			spec["name"] = "Target edge"
		}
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
		if mt.IsSculptStamp(id) {
			brush["sculptStamp"] = Args{"type": "boolean", "default": false, "help": "Set true to replay a viewport sculpt stamp. Omit for direct terrain-unit edits."}
		}
		fields["brush"] = Args{"type": "table", "fields": brush}
	}
	if mt.IsPaintTool(id) {
		fields["selection"] = Args{"type": "KaijuTerrainSelectionEdit", "help": "Use one-based vertices or faces with brush.isolate=true to limit painting to those elements."}
	} else if mt.IsSectionEdit(id) {
		fields["selection"] = Args{"type": "KaijuTerrainSelectionEdit", "help": "Use selection.faces for Split or selection.groups for Merge and Resection. IDs are one-based. Merge keeps the first group."}
	} else if id == "transform" {
		fields["selection"] = Args{"type": "KaijuTerrainSelectionEdit", "fields": terrainClasses["KaijuTerrainSelectionEdit"], "help": "Use one-based input IDs to edit selected elements. Read terrain.view().selection.edit for the current selection."}
	}
	if slices.Contains(controls, "outputs") {
		fields["outputs"] = Args{"type": "KaijuTerrainOutput[]", "fields": terrainClasses["KaijuTerrainOutput"], "help": "Write up to 128 channels during one modifier. Source sample uses the modifier value, coverage uses its influence and constant uses value. Texture, mesh projections and Boolean caps accept red, green, blue, alpha. Texture accepts height. Mesh sources also accept a named weight. Supply a complete array to replace the list, or clear={'outputs'} to remove it."}
		visibility("outputs", fields["outputs"].(Args))
	}
	if slices.Contains(controls, "points") {
		fields["points"] = Args{"type": "number[][]", "help": "Ordered local XYZ triples. Brush paths stamp each point instead of center."}
		visibility("points", fields["points"].(Args))
		if id == "water" {
			fields["waterKnots"] = Args{"type": "number[][]", "help": "Optional full width, depth and signed speed per local river knot. Clear waterKnots to restore the global settings."}
		}
		if id == "drawSpline" {
			fields["pathTangents"] = Args{"type": "number[][]", "help": "Optional tangent XYZ per point in curve or tangent mode. A zero vector uses automatic interpolation."}
		}
	}
	if slices.Contains(controls, "source") || slices.Contains(controls, "raster") {
		fields["inputPreset"] = Args{"type": "string", "help": "Reuse just the image or mesh from a named tool preset in this document. Supply instead of a new source or raster."}
	}
	if slices.Contains(controls, "source") {
		fields["mesh"] = Args{"type": "string", "help": "Static mesh asset ID, mutually exclusive with source."}
		fields["source"] = Args{"type": "table", "fields": terrainClasses["KaijuTerrainMesh"], "help": "Mesh snapshot with positions (XYZ triples) and indices (zero-based triangle list)."}
	}
	if slices.Contains(controls, "raster") {
		fields["texture"] = Args{"type": "string", "help": "Project texture ID, including embedded textures imported from a GLB."}
		fields["image"] = Args{"type": "string", "extensions": mt.RasterExtensions(), "help": "Project-relative image under Content/ or Imports/. Little-endian R16 needs r16Width and r16Height. Baked KTX uses the red channel."}
		fields["r16Width"] = Args{"type": "integer", "help": "Samples per row for a raw R16 image."}
		fields["r16Height"] = Args{"type": "integer", "help": "Rows in a raw R16 image."}
		fields["raster"] = Args{"type": "table", "fields": terrainClasses["KaijuTerrainRaster"], "help": "Width, height and row-major scalar values, optionally colors with one RGBA tuple per sample. Example {width=1,height=1,values={.5},colors={{0,.5,1,1}}}. To edit a pixel, use inputEdits={{kind='sample',index=1,color={1,0,0,1}}}. Supply only one of image, texture and raster."}
		for _, key := range []string{"texture", "image", "r16Width", "r16Height", "raster"} {
			visibility("raster", fields[key].(Args))
		}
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
	case "spline", "splineRemesh", "drawSpline", "water":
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
		rules = append(rules, "Use a positive radius or brush.adaptiveSize for stamps, falloff from 0 to 1 and nonzero strength for an effect.",
			"Set brush.filter to component or section to restrict the hit surface. Connected also requires a path inside the footprint. Lock boundaries protects open edges.",
			"Points are resolved stamps. In a visible workspace set brush.stroke, spacing in diameters, flow and lazy using terrain.set_tool. Use terrain.tool_action with action='previewStroke' and pointer samples, then terrain.review and terrain.accept or terrain.discard. Use seed for reproducible alphaRandom rotation.")
		limits["spacing"], limits["rayDensity"], limits["adaptiveSize"], limits["alphaRandom"], limits["shiftIterations"] = 1000, 10, 10, 360, 100
		gesture := Args{
			"sample": "Use terrain.pick point as center. Set brush.hitFace for connected stamps and triangle, flood or section paint.",
			"ctrl":   "Negate strength for an inverse stamp. Negative paint restores the layer input.",
			"shift":  Args{"tool": "smooth"},
		}
		switch t.ID {
		case "paint", "paintSmooth", "paintErase":
			gesture["shift"] = Args{"tool": "paintSmooth"}
			if t.ID == "paint" {
				gesture["ctrl"] = "Use zero target and positive strength to erase. For floodBrush set strength to zero. Legacy negative brush strength restores the layer input."
			}
		case "vertexPaint":
			gesture["shift"] = Args{"tool": "vertexPaint", "mode": "smooth"}
			gesture["ctrl"] = "Use brush.secondary to select restore, eraseColor (erase), soften or smooth for brush strokes."
		case "heightSculpt", "heightFlatten", "heightSmooth", "slopeErode":
			gesture["shift"] = Args{"tool": "heightSmooth"}
			gesture["direction"] = "Set normal and brush.planeOrigin to orient height. Set brush.sphereCenter to switch to radial height. Column projects the footprint along the height axis."
		case "flatten", "planeBrush":
			gesture["direction"] = "Keep the initial hit normal and brush.planeOrigin across the stroke. The default origin is the first point."
		case "sculptView":
			gesture["direction"] = "Use the opposite of camera forward as normal."
		case "move", "pull", "pullSharp":
			gesture["drag"] = "Use the previous point as center and delta to the next point. Set brush.moveAxis to constrain local movement."
		case "pinch", "twist", "sculptMax", "offset":
			gesture["direction"] = "Use the hit normal as normal."
		}
		entry["gesture"] = gesture
		if slices.Contains(mt.ToolControls(t.ID), "opIterations") {
			limits["iterations"] = 100
		}
		if t.ID != "paint" && t.ID != "vertexPaint" {
			required = append(required, "radius")
		}
	}
	if t.Group == "Shapes" || t.Group == "Create" || t.Group == "Edit" || t.ID == "boolean" || t.ID == "texture" || t.ID == "remesh" || t.ID == "splineRemesh" {
		rules = append(rules, "Use a separate unmasked layer at full opacity for topology or section changes.")
	}
	if t.Group == "Shapes" {
		fields := entry["fields"].(Args)
		for _, field := range []string{"segmentsY", "shapeSlices"} {
			if fields[field] != nil {
				limits[field] = 1024
			}
		}
		if t.ID == "box" {
			limits["segmentsX"], limits["segmentsZ"] = 1024, 1024
		} else if t.ID != "plane" {
			limits["segments"] = 1024
		}
		rules = append(rules, "Use positive full dimensions. Radial sides use at least three segments. Select scene placement and supply normal to align the local up direction. Groups become sections unless partition counts or a face limit override them.")
		switch t.ID {
		case "disc":
			rules = append(rules, "Punctured discs need a hole radius below the outer radius. Shape slices count radial intervals.")
		case "torus":
			rules = append(rules, "Use at least three tube slices and a tube radius below the major radius.")
		case "sphere":
			rules = append(rules, "In box mode segments sets subdivisions per edge. In latLong mode segments sets longitude, shapeSlices sets latitude intervals (at least two).")
		case "stairs":
			rules = append(rules, "Use less than 180 degrees per step. Total curved turn cannot exceed 360 degrees. Spiral allows multiple turns.")
		}
	}
	switch t.ID {
	case "resection":
		rules = append(rules, "With zero section counts and face limit, segments sets the X and Z divisions. Zero segments uses two divisions on each axis.")
	case "pattern":
		limits["iterations"] = mt.MaxSections
		limits["patternRows"] = mt.MaxSections
		rules = append(rules, "Delta spacing repeats transforms. Grid uses segments for columns and radial uses delta as its radius vector. For count, step or packed spacing, center is the layout origin and delta is an offset per copy. Count uses iterations for columns or copies. Grid uses patternRows or independent row spacing. Set delta to zero to place directly at center.", "A circle needs positive patternRadius. Step must be positive. Full circles omit the last endpoint. A random element is one section of the source. The copy count across all rows cannot exceed the section limit.")
	case "noise":
		limits["iterations"] = 12
		rules = append(rules, "Zero size and radius cover the mesh. Iterations controls octaves, capped at twelve. Zero uses four.")
	case "heightmap", "texture":
		entry["requireOneOf"] = []string{"texture", "image", "raster"}
		if t.ID == "texture" {
			required = append(required, "radius")
			limits["iterations"] = 8
			rules = append(rules, "Up to eight adaptive refinement passes. Zero disables refinement.")
		}
	case "mesh", "convert":
		entry["requireOneOf"] = []string{"mesh", "source"}
	case "drawSpline":
		required = append(required, "points")
		limits["segments"] = 64
		rules = append(rules, "Create a non-deforming path using two or more points, three for a loop. Set a unique label for later spline and splineRemesh tools to reference with pathLabel.")
	case "water":
		rules = append(rules, "Use two or more local points for a river or three for a lake, or reference a matching earlier Draw Spline using pathLabel. Ocean uses center and size XZ without altering the bed. An editable waterMaterial graph receives velocity in RG and depth in B.")
	case "spline", "splineRemesh":
		required = append(required, "radius")
		entry["requireOneOf"] = []string{"points", "pathLabel"}
		rules = append(rules, "A pathLabel names an earlier Draw Spline. It replaces local points and path shape during evaluation.")
		limits["segments"] = 64
		rules = append(rules, "Use at least two points, three for closed paths. XZ defines the path. Curves use up to 64 segments per span, default 12.")
		if t.ID == "spline" {
			rules = append(rules, "Y sets elevation. A positive value carves below this line. A channel also paints the submerged portion when carving.")
		}
	case "brush", "patch":
		required = append(required, "radius")
		if t.ID == "brush" {
			rules = append(rules, "Use sculptLayer to replay a named sculpt and paint group on the mesh source or incoming terrain. A hidden root can supply the brush without also applying to terrain.")
		} else {
			entry["requiredByMode"] = Args{"instances": []string{"points"}}
			rules = append(rules, "Each instance uses a point as its XYZ center. Weight mode requires a channel or outputs and leaves the surface unchanged.")
		}
	case "lattice":
		limits["cageX"], limits["cageY"], limits["cageZ"] = 32, 32, 32
		rules = append(rules, "Set radius or all three size components. Use 2–32 control points per axis. The template starts at 5 and zero uses the legacy 2. Omit points for the default bend or provide one local XYZ offset per intersection, varying X fastest then Y then Z.",
			"In the live workspace set_tool with a one-based point opens the cage. Read inspector().cage for grid dimensions and the selected position. Use set_view with selection.gizmo='move' to show local handles.")
	case "boolean":
		entry["requireOneOf"] = []string{"radius", "size", "mesh", "source"}
		limits["segments"] = 1024
		rules = append(rules, "A source cutter must be closed and consistently wound. It overrides primitive settings. Trim leaves an opening. Add and subtract generate caps.")
	case "paint", "vertexPaint":
		if t.ID == "paint" {
			required = append(required, "channel")
			rules = append(rules, "Use mode erase to paint toward zero. The separate paintErase tool restores the current layer's input. floodBrush sets every island with a vertex under radius to strength. Negative strength clears these islands.")
		} else {
			rules = append(rules, "Color utilities act once on the whole mesh. Set brush.channels to the target components. Swap exchanges sourceComponent and targetComponent. copyWeight reads channel. Hard edges split shared corners and require an unmasked full-opacity layer. For visibility supply brush.eye in terrain coordinates.")
			rules = append(rules, "Section fill optionally reads brush.groupLayer from captureGroups. Use brush.symmetry for mirrored stamps along a fixed axis or auto-detect matching positions.")
		}
		rules = append(rules, "Brush and smooth need a positive radius. Lasso needs at least three points and projects along normal. For triangle, flood or section supply brush.hitFace or a center near the target face.", "Switching into or out of lasso clears the point list unless the same edit supplies points.")
		entry["requiredByMode"] = Args{"brush": []string{"radius"}, "smooth": []string{"radius"}, "lasso": []string{"points"}}
		if t.ID == "paint" {
			req := entry["requiredByMode"].(Args)
			req["erase"], req["floodBrush"] = []string{"radius"}, []string{"radius"}
		}
		if t.ID == "vertexPaint" {
			req := entry["requiredByMode"].(Args)
			req["copyWeight"] = []string{"channel"}
			req["soften"], req["eraseColor"] = []string{"radius"}, []string{"radius"}
		}
	case "paintSmooth":
		required = append(required, "channel")
		rules = append(rules, "Choose an existing channel listed by terrain.inspect().")
	case "paintErase":
		required = append(required, "channel")
		rules = append(rules, "Vertex order and indices must match the layer input.")
	case "attribute":
		rules = append(rules, "Set channel for every action except clearUV. UV set names use the pair UV.<name>.U and UV.<name>.V. duplicateUV saves the active UVs and restoreUV activates a saved set. captureGroups writes section IDs to a fresh channel and splits shared corners. restoreGroups requires one integer ID per face. unpack creates a channel from brush.sourceComponent.")
		entry["requiredByAction"] = Args{"copy": []string{"brush.name"}, "rename": []string{"brush.name"}}
		rules = append(rules, "Rename and copy require brush.name. Pack writes to brush.channels drawn from rgba. Height and slope use value as the start and strength as the signed transition width.")
	case "erase", "sculptMax":
		rules = append(rules, "Vertex order and indices must match the layer input.")
	case "merge":
		rules = append(rules, "Pair modes require distinct existing section and otherSection IDs.")
	case "heightFlatten":
		rules = append(rules, "Value is height above the reference plane, or a nonnegative radius when brush.sphereCenter is set. Use brush.strokeStart for height at the first point. Snap rounds this height to an increment.")
	case "twist":
		rules = append(rules, "Strength is an angle in radians around normal.")
	case "move", "pull", "pullSharp":
		rules = append(rules, "Set delta to the drag vector. Strength scales its displacement.")
	case "slopeErode":
		rules = append(rules, "brush.slope is the angle of repose in degrees. Set erosionBias to -1 to deposit or +1 to remove material.")
	case "stitch":
		rules = append(rules, "Fill needs a simple closed boundary of at most 4096 edges. Bridge needs two oppositely wound borders.")
	}
	if t.ID == "mesh" || t.ID == "texture" {
		entry["requiredByMode"] = Args{"instances": []string{"points"}}
		rules = append(rules, "Mode instances uses 1 to 4096 ordered terrain-local points as centers. Each placement shares the source, transform, instanceMode and outputs. Mesh source offsets are relative to each center.")
	}
	if t.ID == "remesh" || t.ID == "splineRemesh" {
		limits["iterations"], limits["postIterations"] = 40, 40
		entry["requiredByMode"] = Args{"remesh": []string{"frequency"}, "simplify": []string{"frequency"}}
		rules = append(rules, "Use up to 40 refinement and 40 post passes. Remesh and simplify require a positive target edge length in frequency. For spherical remeshing use size={0,0,0} with a positive radius.")
	}
	entry["required"] = required
	if len(rules) > 0 {
		entry["constraints"] = rules
	}
}
