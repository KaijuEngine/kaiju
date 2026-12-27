package mesh_terrain

// ToolField describes an editable property shared by workspace and automation.
type ToolField struct{ ID, Label, Kind, Help string }

func (f ToolField) Axes() []int {
	if f.Kind == "vector" {
		return []int{0, 1, 2}
	}
	if f.Kind == "color" {
		return []int{0, 1, 2, 3}
	}
	return nil
}

func ToolFields() []ToolField {
	return []ToolField{
		{"opLabel", "Label", "text", "Name this operation in the layer stack. Leave blank to show only the tool name."},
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
		{"opSectionsX", "Sections X", "number", "Number of columns along X. On creation this partitions only the new geometry."},
		{"opSectionsY", "Sections Y", "number", "Number of vertical divisions along Y. Use to separate stacked surfaces."},
		{"opSectionsZ", "Sections Z", "number", "Number of rows along Z. On creation this partitions only the new geometry."},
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
		{"brushHitFace", "Picked face", "number", "One-based face for connected strokes and region paint. Zero finds the nearest vertex for a stroke or the nearest face center for region paint."},
		{"brushSide", "Side", "select", "Allow both directions or restrict flattening to raise or lower."},
		{"brushSnap", "Height step", "number", "Snap flattening to an increment. Zero disables snapping."},
		{"brushPlaneOrigin", "Plane origin", "text", "Lock the plane to X Y Z. Clear to use the stroke center."},
		{"brushSphereCenter", "Radial origin", "text", "Enter X Y Z for spherical heights. Clear for vertical height."},
		{"brushSlope", "Slope (°)", "text", "Slope limit from 0 to 89 degrees. Leave blank for 30."},
		{"brushErosionBias", "Erosion bias", "number", "Set to -1 to deposit material or +1 to remove it."},
		{"brushSmoothingBlend", "Smoothing", "number", "Blend smoothing into erosion, from 0 to 1."},
	}
}

func SpeciesFields() []ToolField {
	return []ToolField{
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
}
