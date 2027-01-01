package mesh_terrain_workspace

import (
	"fmt"
	"strings"

	"kaijuengine.com/localization"
)

// Standalone workspaces can run without an editor catalog. Like Label, keep
// their English copy and substitute each named argument exactly once per match.
type terrainText struct{ messages *localization.Messages }

func (t terrainText) Format(key, english string, args localization.Args) string {
	if t.messages.Locale() != "" {
		return t.messages.Format(key, args)
	}
	pairs := make([]string, 0, 2*len(args))
	for name, value := range args {
		pairs = append(pairs, "{"+name+"}", fmt.Sprint(value))
	}
	return strings.NewReplacer(pairs...).Replace(english)
}

func (w *Workspace) messages() *localization.Messages {
	if w.Host == nil {
		return nil
	}
	return w.Host.Messages
}

// terrainLabel translates built-in descriptors for display. The underlying
// tool, group, and field identifiers remain stable for files and automation.
func terrainLabel(m *localization.Messages, text string) string {
	switch text {
	case "Default":
		return m.Label("editor.terrain.default", text)
	case "None":
		return m.Label("editor.terrain.none", text)
	case "Pick mesh":
		return m.Label("editor.terrain.pickMesh", text)
	case "Action":
		return m.Label("editor.terrain.action", text)
	case "Adjacent edges":
		return m.Label("editor.terrain.adjacentEdges", text)
	case "Adjust density":
		return m.Label("editor.terrain.adjustDensity", text)
	case "Align to normal":
		return m.Label("editor.terrain.alignToNormal", text)
	case "Alpha angle":
		return m.Label("editor.terrain.alphaAngle", text)
	case "Alpha coverage":
		return m.Label("editor.terrain.alphaCoverage", text)
	case "Alpha limit":
		return m.Label("editor.terrain.alphaLimit", text)
	case "Alpha mask":
		return m.Label("editor.terrain.alphaMask", text)
	case "Angle limit":
		return m.Label("editor.terrain.angleLimit", text)
	case "Angle shift":
		return m.Label("editor.terrain.angleShift", text)
	case "Arrow":
		return m.Label("editor.terrain.arrow", text)
	case "Attribute Editor":
		return m.Label("editor.terrain.attributeEditor", text)
	case "Attribute Paint":
		return m.Label("editor.terrain.attributePaint", text)
	case "Axis":
		return m.Label("editor.terrain.axis", text)
	case "Back faces":
		return m.Label("editor.terrain.backFaces", text)
	case "Bake Transform":
		return m.Label("editor.terrain.bakeTransform", text)
	case "Bank angle":
		return m.Label("editor.terrain.bankAngle", text)
	case "Bank offset":
		return m.Label("editor.terrain.bankOffset", text)
	case "Bank width":
		return m.Label("editor.terrain.bankWidth", text)
	case "Bed ramp":
		return m.Label("editor.terrain.bedRamp", text)
	case "Blend":
		return m.Label("editor.terrain.blend", text)
	case "Blue limit":
		return m.Label("editor.terrain.blueLimit", text)
	case "Blue mask":
		return m.Label("editor.terrain.blueMask", text)
	case "Body length":
		return m.Label("editor.terrain.bodyLength", text)
	case "Boolean":
		return m.Label("editor.terrain.boolean", text)
	case "Boundary":
		return m.Label("editor.terrain.boundary", text)
	case "Bounds padding":
		return m.Label("editor.terrain.boundsPadding", text)
	case "Box":
		return m.Label("editor.terrain.box", text)
	case "Brush":
		return m.Label("editor.terrain.brush", text)
	case "Brush group":
		return m.Label("editor.terrain.brushGroup", text)
	case "Cap slices":
		return m.Label("editor.terrain.capSlices", text)
	case "Capsule":
		return m.Label("editor.terrain.capsule", text)
	case "Cell size":
		return m.Label("editor.terrain.cellSize", text)
	case "Cells X":
		return m.Label("editor.terrain.cellsX", text)
	case "Cells Y":
		return m.Label("editor.terrain.cellsY", text)
	case "Cells Z":
		return m.Label("editor.terrain.cellsZ", text)
	case "Center":
		return m.Label("editor.terrain.center", text)
	case "Center rows":
		return m.Label("editor.terrain.centerRows", text)
	case "Centered":
		return m.Label("editor.terrain.centered", text)
	case "Channel":
		return m.Label("editor.terrain.channel", text)
	case "Check colors":
		return m.Label("editor.terrain.checkColors", text)
	case "Check height":
		return m.Label("editor.terrain.checkHeight", text)
	case "Check masks":
		return m.Label("editor.terrain.checkMasks", text)
	case "Check slope":
		return m.Label("editor.terrain.checkSlope", text)
	case "Check spacing":
		return m.Label("editor.terrain.checkSpacing", text)
	case "Circle radius":
		return m.Label("editor.terrain.circleRadius", text)
	case "Clusters":
		return m.Label("editor.terrain.clusters", text)
	case "Collision":
		return m.Label("editor.terrain.collision", text)
	case "Column":
		return m.Label("editor.terrain.column", text)
	case "Components":
		return m.Label("editor.terrain.components", text)
	case "Cone":
		return m.Label("editor.terrain.cone", text)
	case "Connected only":
		return m.Label("editor.terrain.connectedOnly", text)
	case "Contour":
		return m.Label("editor.terrain.contour", text)
	case "Convert Mesh":
		return m.Label("editor.terrain.convertMesh", text)
	case "Corner angle":
		return m.Label("editor.terrain.cornerAngle", text)
	case "Corner radius":
		return m.Label("editor.terrain.cornerRadius", text)
	case "Corner slices":
		return m.Label("editor.terrain.cornerSlices", text)
	case "Coverage image":
		return m.Label("editor.terrain.coverageImage", text)
	case "Coverage source":
		return m.Label("editor.terrain.coverageSource", text)
	case "Create":
		return m.Label("editor.terrain.create", text)
	case "Ctrl brush":
		return m.Label("editor.terrain.ctrlBrush", text)
	case "Cursor alpha":
		return m.Label("editor.terrain.cursorAlpha", text)
	case "Cut grid":
		return m.Label("editor.terrain.cutGrid", text)
	case "Cutter":
		return m.Label("editor.terrain.cutter", text)
	case "Cutter threshold":
		return m.Label("editor.terrain.cutterThreshold", text)
	case "Cylinder":
		return m.Label("editor.terrain.cylinder", text)
	case "Cylinder length":
		return m.Label("editor.terrain.cylinderLength", text)
	case "Damp pinch":
		return m.Label("editor.terrain.dampPinch", text)
	case "Density":
		return m.Label("editor.terrain.density", text)
	case "Density / m²":
		return m.Label("editor.terrain.densityM", text)
	case "Density factor":
		return m.Label("editor.terrain.densityFactor", text)
	case "Depth":
		return m.Label("editor.terrain.depth", text)
	case "Destination":
		return m.Label("editor.terrain.destination", text)
	case "Detail error":
		return m.Label("editor.terrain.detailError", text)
	case "Diffuse":
		return m.Label("editor.terrain.diffuse", text)
	case "Direction":
		return m.Label("editor.terrain.direction", text)
	case "Disc":
		return m.Label("editor.terrain.disc", text)
	case "Distance":
		return m.Label("editor.terrain.distance", text)
	case "Draw Spline":
		return m.Label("editor.terrain.drawSpline", text)
	case "Draw mode":
		return m.Label("editor.terrain.drawMode", text)
	case "Draw on":
		return m.Label("editor.terrain.drawOn", text)
	case "Duplicate":
		return m.Label("editor.terrain.duplicate", text)
	case "Edge length":
		return m.Label("editor.terrain.edgeLength", text)
	case "Edit":
		return m.Label("editor.terrain.edit", text)
	case "Edit Attributes":
		return m.Label("editor.terrain.editAttributes", text)
	case "Edit Pivot":
		return m.Label("editor.terrain.editPivot", text)
	case "Elements":
		return m.Label("editor.terrain.elements", text)
	case "Embedding":
		return m.Label("editor.terrain.embedding", text)
	case "End angle":
		return m.Label("editor.terrain.endAngle", text)
	case "End offset":
		return m.Label("editor.terrain.endOffset", text)
	case "End rotation":
		return m.Label("editor.terrain.endRotation", text)
	case "End scale":
		return m.Label("editor.terrain.endScale", text)
	case "Erase":
		return m.Label("editor.terrain.erase", text)
	case "Erase Paint":
		return m.Label("editor.terrain.erasePaint", text)
	case "Erase RGBA":
		return m.Label("editor.terrain.eraseRGBA", text)
	case "Erase density":
		return m.Label("editor.terrain.eraseDensity", text)
	case "Erase pressure":
		return m.Label("editor.terrain.erasePressure", text)
	case "Erosion bias":
		return m.Label("editor.terrain.erosionBias", text)
	case "Even extrusion":
		return m.Label("editor.terrain.evenExtrusion", text)
	case "Exclude":
		return m.Label("editor.terrain.exclude", text)
	case "Exclude over":
		return m.Label("editor.terrain.excludeOver", text)
	case "Expand":
		return m.Label("editor.terrain.expand", text)
	case "Extent":
		return m.Label("editor.terrain.extent", text)
	case "Extent down":
		return m.Label("editor.terrain.extentDown", text)
	case "Extent up":
		return m.Label("editor.terrain.extentUp", text)
	case "Extra points":
		return m.Label("editor.terrain.extraPoints", text)
	case "Eye":
		return m.Label("editor.terrain.eye", text)
	case "Face budget":
		return m.Label("editor.terrain.faceBudget", text)
	case "Face limit":
		return m.Label("editor.terrain.faceLimit", text)
	case "Fade rings":
		return m.Label("editor.terrain.fadeRings", text)
	case "Falloff":
		return m.Label("editor.terrain.falloff", text)
	case "Favor seams":
		return m.Label("editor.terrain.favorSeams", text)
	case "Filter":
		return m.Label("editor.terrain.filter", text)
	case "Fit to surface":
		return m.Label("editor.terrain.fitToSurface", text)
	case "Fit tolerance":
		return m.Label("editor.terrain.fitTolerance", text)
	case "Flat shading":
		return m.Label("editor.terrain.flatShading", text)
	case "Flatten":
		return m.Label("editor.terrain.flatten", text)
	case "Flip edges":
		return m.Label("editor.terrain.flipEdges", text)
	case "Flow":
		return m.Label("editor.terrain.flow", text)
	case "Flow speed":
		return m.Label("editor.terrain.flowSpeed", text)
	case "Foliage":
		return m.Label("editor.terrain.foliage", text)
	case "Frame up":
		return m.Label("editor.terrain.frameUp", text)
	case "Frame width":
		return m.Label("editor.terrain.frameWidth", text)
	case "Freeze target":
		return m.Label("editor.terrain.freezeTarget", text)
	case "Frequency":
		return m.Label("editor.terrain.frequency", text)
	case "Frequency Z":
		return m.Label("editor.terrain.frequencyZ", text)
	case "From section":
		return m.Label("editor.terrain.fromSection", text)
	case "From stroke":
		return m.Label("editor.terrain.fromStroke", text)
	case "Gain":
		return m.Label("editor.terrain.gain", text)
	case "Gamma":
		return m.Label("editor.terrain.gamma", text)
	case "Global bounds":
		return m.Label("editor.terrain.globalBounds", text)
	case "Green limit":
		return m.Label("editor.terrain.greenLimit", text)
	case "Green mask":
		return m.Label("editor.terrain.greenMask", text)
	case "Grey":
		return m.Label("editor.terrain.grey", text)
	case "Grid columns":
		return m.Label("editor.terrain.gridColumns", text)
	case "Group layer":
		return m.Label("editor.terrain.groupLayer", text)
	case "Groups":
		return m.Label("editor.terrain.groups", text)
	case "Grow rectangle":
		return m.Label("editor.terrain.growRectangle", text)
	case "HLOD cell size":
		return m.Label("editor.terrain.hlodCellSize", text)
	case "HLOD distance":
		return m.Label("editor.terrain.hlodDistance", text)
	case "HLOD edge length":
		return m.Label("editor.terrain.hlodEdgeLength", text)
	case "HLOD level 2":
		return m.Label("editor.terrain.hlodLevel2", text)
	case "HLOD level 3":
		return m.Label("editor.terrain.hlodLevel3", text)
	case "HLOD level 4":
		return m.Label("editor.terrain.hlodLevel4", text)
	case "Hard edges":
		return m.Label("editor.terrain.hardEdges", text)
	case "Head length":
		return m.Label("editor.terrain.headLength", text)
	case "Head radius":
		return m.Label("editor.terrain.headRadius", text)
	case "Height Flatten":
		return m.Label("editor.terrain.heightFlatten", text)
	case "Height Sculpt":
		return m.Label("editor.terrain.heightSculpt", text)
	case "Height Smooth":
		return m.Label("editor.terrain.heightSmooth", text)
	case "Height blend":
		return m.Label("editor.terrain.heightBlend", text)
	case "Height source":
		return m.Label("editor.terrain.heightSource", text)
	case "Height step":
		return m.Label("editor.terrain.heightStep", text)
	case "Hidden":
		return m.Label("editor.terrain.hidden", text)
	case "Hide cutter wire":
		return m.Label("editor.terrain.hideCutterWire", text)
	case "Hide source":
		return m.Label("editor.terrain.hideSource", text)
	case "Hit color":
		return m.Label("editor.terrain.hitColor", text)
	case "Hole radius":
		return m.Label("editor.terrain.holeRadius", text)
	case "Import Heightmap":
		return m.Label("editor.terrain.importHeightmap", text)
	case "Inflate":
		return m.Label("editor.terrain.inflate", text)
	case "Inner radius":
		return m.Label("editor.terrain.innerRadius", text)
	case "Instance bounds":
		return m.Label("editor.terrain.instanceBounds", text)
	case "Instance mode":
		return m.Label("editor.terrain.instanceMode", text)
	case "Interpolate offset":
		return m.Label("editor.terrain.interpolateOffset", text)
	case "Interpolate rotation":
		return m.Label("editor.terrain.interpolateRotation", text)
	case "Interpolate scale":
		return m.Label("editor.terrain.interpolateScale", text)
	case "Invert mask":
		return m.Label("editor.terrain.invertMask", text)
	case "Isolate selection":
		return m.Label("editor.terrain.isolateSelection", text)
	case "Iterations":
		return m.Label("editor.terrain.iterations", text)
	case "Keep UV flow":
		return m.Label("editor.terrain.keepUVFlow", text)
	case "Label":
		return m.Label("editor.terrain.label", text)
	case "Lacunarity":
		return m.Label("editor.terrain.lacunarity", text)
	case "Latitudes":
		return m.Label("editor.terrain.latitudes", text)
	case "Lattice":
		return m.Label("editor.terrain.lattice", text)
	case "Lazy":
		return m.Label("editor.terrain.lazy", text)
	case "Local bounds":
		return m.Label("editor.terrain.localBounds", text)
	case "Local direction":
		return m.Label("editor.terrain.localDirection", text)
	case "Lock borders":
		return m.Label("editor.terrain.lockBorders", text)
	case "Major radius":
		return m.Label("editor.terrain.majorRadius", text)
	case "Major slices":
		return m.Label("editor.terrain.majorSlices", text)
	case "Mask":
		return m.Label("editor.terrain.mask", text)
	case "Mask cutoff":
		return m.Label("editor.terrain.maskCutoff", text)
	case "Mask tolerance":
		return m.Label("editor.terrain.maskTolerance", text)
	case "Max edge":
		return m.Label("editor.terrain.maxEdge", text)
	case "Max height":
		return m.Label("editor.terrain.maxHeight", text)
	case "Max scale / X":
		return m.Label("editor.terrain.maxScaleX", text)
	case "Max scale Y":
		return m.Label("editor.terrain.maxScaleY", text)
	case "Max scale Z":
		return m.Label("editor.terrain.maxScaleZ", text)
	case "Max slope":
		return m.Label("editor.terrain.maxSlope", text)
	case "Max tilt":
		return m.Label("editor.terrain.maxTilt", text)
	case "Merge":
		return m.Label("editor.terrain.merge", text)
	case "Mesh":
		return m.Label("editor.terrain.mesh", text)
	case "Mesh Inspector":
		return m.Label("editor.terrain.meshInspector", text)
	case "Min coverage":
		return m.Label("editor.terrain.minCoverage", text)
	case "Min height":
		return m.Label("editor.terrain.minHeight", text)
	case "Min scale / X":
		return m.Label("editor.terrain.minScaleX", text)
	case "Min scale Y":
		return m.Label("editor.terrain.minScaleY", text)
	case "Min scale Z":
		return m.Label("editor.terrain.minScaleZ", text)
	case "Min slope":
		return m.Label("editor.terrain.minSlope", text)
	case "Min span":
		return m.Label("editor.terrain.minSpan", text)
	case "Min weight":
		return m.Label("editor.terrain.minWeight", text)
	case "Mirror corners":
		return m.Label("editor.terrain.mirrorCorners", text)
	case "Mode":
		return m.Label("editor.terrain.mode", text)
	case "Modifiers":
		return m.Label("editor.terrain.modifiers", text)
	case "Move":
		return m.Label("editor.terrain.move", text)
	case "Move and paint":
		return m.Label("editor.terrain.moveAndPaint", text)
	case "Move axes":
		return m.Label("editor.terrain.moveAxes", text)
	case "Name":
		return m.Label("editor.terrain.name", text)
	case "Noise":
		return m.Label("editor.terrain.noise", text)
	case "Normals":
		return m.Label("editor.terrain.normals", text)
	case "Offset":
		return m.Label("editor.terrain.offset", text)
	case "Offset along":
		return m.Label("editor.terrain.offsetAlong", text)
	case "Offset jitter":
		return m.Label("editor.terrain.offsetJitter", text)
	case "Offset range":
		return m.Label("editor.terrain.offsetRange", text)
	case "Only sculpted":
		return m.Label("editor.terrain.onlySculpted", text)
	case "Opacity":
		return m.Label("editor.terrain.opacity", text)
	case "Operator padding":
		return m.Label("editor.terrain.operatorPadding", text)
	case "Oriented":
		return m.Label("editor.terrain.oriented", text)
	case "Outer weight":
		return m.Label("editor.terrain.outerWeight", text)
	case "Outline only":
		return m.Label("editor.terrain.outlineOnly", text)
	case "Output":
		return m.Label("editor.terrain.output", text)
	case "PCG Write":
		return m.Label("editor.terrain.pcgWrite", text)
	case "Paint":
		return m.Label("editor.terrain.paint", text)
	case "Paint view":
		return m.Label("editor.terrain.paintView", text)
	case "Patch":
		return m.Label("editor.terrain.patch", text)
	case "Path label":
		return m.Label("editor.terrain.pathLabel", text)
	case "Pattern":
		return m.Label("editor.terrain.pattern", text)
	case "Pen radius":
		return m.Label("editor.terrain.penRadius", text)
	case "Pen strength":
		return m.Label("editor.terrain.penStrength", text)
	case "Physics surfaces":
		return m.Label("editor.terrain.physicsSurfaces", text)
	case "Picked face":
		return m.Label("editor.terrain.pickedFace", text)
	case "Pinch":
		return m.Label("editor.terrain.pinch", text)
	case "Pitch angle":
		return m.Label("editor.terrain.pitchAngle", text)
	case "Pivot":
		return m.Label("editor.terrain.pivot", text)
	case "Placement":
		return m.Label("editor.terrain.placement", text)
	case "Plane":
		return m.Label("editor.terrain.plane", text)
	case "Plane origin":
		return m.Label("editor.terrain.planeOrigin", text)
	case "Point spacing":
		return m.Label("editor.terrain.pointSpacing", text)
	case "Points X":
		return m.Label("editor.terrain.pointsX", text)
	case "Points Y":
		return m.Label("editor.terrain.pointsY", text)
	case "Points Z":
		return m.Label("editor.terrain.pointsZ", text)
	case "Post passes":
		return m.Label("editor.terrain.postPasses", text)
	case "Post smoothing":
		return m.Label("editor.terrain.postSmoothing", text)
	case "Priority":
		return m.Label("editor.terrain.priority", text)
	case "Profile":
		return m.Label("editor.terrain.profile", text)
	case "Project down":
		return m.Label("editor.terrain.projectDown", text)
	case "Project to input":
		return m.Label("editor.terrain.projectToInput", text)
	case "Projection offset":
		return m.Label("editor.terrain.projectionOffset", text)
	case "Pull":
		return m.Label("editor.terrain.pull", text)
	case "Pull Sharp":
		return m.Label("editor.terrain.pullSharp", text)
	case "Quads per section":
		return m.Label("editor.terrain.quadsPerSection", text)
	case "RGBA weights":
		return m.Label("editor.terrain.rgbaWeights", text)
	case "RVT main pass":
		return m.Label("editor.terrain.rvtMainPass", text)
	case "RVT priority":
		return m.Label("editor.terrain.rvtPriority", text)
	case "Radial cells":
		return m.Label("editor.terrain.radialCells", text)
	case "Radial origin":
		return m.Label("editor.terrain.radialOrigin", text)
	case "Radial sides":
		return m.Label("editor.terrain.radialSides", text)
	case "Radius":
		return m.Label("editor.terrain.radius", text)
	case "Random angle":
		return m.Label("editor.terrain.randomAngle", text)
	case "Random yaw":
		return m.Label("editor.terrain.randomYaw", text)
	case "Ray density":
		return m.Label("editor.terrain.rayDensity", text)
	case "Reach":
		return m.Label("editor.terrain.reach", text)
	case "Read weights":
		return m.Label("editor.terrain.readWeights", text)
	case "Recenter pivot":
		return m.Label("editor.terrain.recenterPivot", text)
	case "Rectangle":
		return m.Label("editor.terrain.rectangle", text)
	case "Red limit":
		return m.Label("editor.terrain.redLimit", text)
	case "Red mask":
		return m.Label("editor.terrain.redMask", text)
	case "Relative size":
		return m.Label("editor.terrain.relativeSize", text)
	case "Relative transforms":
		return m.Label("editor.terrain.relativeTransforms", text)
	case "Remesh":
		return m.Label("editor.terrain.remesh", text)
	case "Resample UVs":
		return m.Label("editor.terrain.resampleUVs", text)
	case "Resection":
		return m.Label("editor.terrain.resection", text)
	case "Reset erases":
		return m.Label("editor.terrain.resetErases", text)
	case "Reset moves":
		return m.Label("editor.terrain.resetMoves", text)
	case "Reset offset":
		return m.Label("editor.terrain.resetOffset", text)
	case "Reset rotation":
		return m.Label("editor.terrain.resetRotation", text)
	case "Reset scale":
		return m.Label("editor.terrain.resetScale", text)
	case "River width":
		return m.Label("editor.terrain.riverWidth", text)
	case "Rotation":
		return m.Label("editor.terrain.rotation", text)
	case "Rotation jitter":
		return m.Label("editor.terrain.rotationJitter", text)
	case "Round corners":
		return m.Label("editor.terrain.roundCorners", text)
	case "Row extent":
		return m.Label("editor.terrain.rowExtent", text)
	case "Row spacing":
		return m.Label("editor.terrain.rowSpacing", text)
	case "Row step":
		return m.Label("editor.terrain.rowStep", text)
	case "Rows":
		return m.Label("editor.terrain.rows", text)
	case "Scale":
		return m.Label("editor.terrain.scale", text)
	case "Scale jitter":
		return m.Label("editor.terrain.scaleJitter", text)
	case "Scaling":
		return m.Label("editor.terrain.scaling", text)
	case "Sculpt":
		return m.Label("editor.terrain.sculpt", text)
	case "Sculpt Max":
		return m.Label("editor.terrain.sculptMax", text)
	case "Sculpt View":
		return m.Label("editor.terrain.sculptView", text)
	case "Sculpt source layer":
		return m.Label("editor.terrain.sculptSourceLayer", text)
	case "SculptN":
		return m.Label("editor.terrain.sculptn", text)
	case "Second edge":
		return m.Label("editor.terrain.secondEdge", text)
	case "Second radius":
		return m.Label("editor.terrain.secondRadius", text)
	case "Section":
		return m.Label("editor.terrain.section", text)
	case "Sections":
		return m.Label("editor.terrain.sections", text)
	case "Sections X":
		return m.Label("editor.terrain.sectionsX", text)
	case "Sections Y":
		return m.Label("editor.terrain.sectionsY", text)
	case "Sections Z":
		return m.Label("editor.terrain.sectionsZ", text)
	case "Seed":
		return m.Label("editor.terrain.seed", text)
	case "Segments":
		return m.Label("editor.terrain.segments", text)
	case "Separate caps":
		return m.Label("editor.terrain.separateCaps", text)
	case "Shaded":
		return m.Label("editor.terrain.shaded", text)
	case "Shaft length":
		return m.Label("editor.terrain.shaftLength", text)
	case "Shaft radius":
		return m.Label("editor.terrain.shaftRadius", text)
	case "Shallow shelf":
		return m.Label("editor.terrain.shallowShelf", text)
	case "Shapes":
		return m.Label("editor.terrain.shapes", text)
	case "Sharp angle":
		return m.Label("editor.terrain.sharpAngle", text)
	case "Shift UV flow":
		return m.Label("editor.terrain.shiftUVFlow", text)
	case "Shift falloff":
		return m.Label("editor.terrain.shiftFalloff", text)
	case "Shift passes":
		return m.Label("editor.terrain.shiftPasses", text)
	case "Shift seams":
		return m.Label("editor.terrain.shiftSeams", text)
	case "Shift strength":
		return m.Label("editor.terrain.shiftStrength", text)
	case "Show bounds":
		return m.Label("editor.terrain.showBounds", text)
	case "Show guide":
		return m.Label("editor.terrain.showGuide", text)
	case "Show snap edges":
		return m.Label("editor.terrain.showSnapEdges", text)
	case "Side":
		return m.Label("editor.terrain.side", text)
	case "Simplify cutter":
		return m.Label("editor.terrain.simplifyCutter", text)
	case "Single mode":
		return m.Label("editor.terrain.singleMode", text)
	case "Single radius":
		return m.Label("editor.terrain.singleRadius", text)
	case "Size":
		return m.Label("editor.terrain.size", text)
	case "Skip mips":
		return m.Label("editor.terrain.skipMips", text)
	case "Skip rotation":
		return m.Label("editor.terrain.skipRotation", text)
	case "Slices":
		return m.Label("editor.terrain.slices", text)
	case "Slope (°)":
		return m.Label("editor.terrain.slopeDegrees", text)
	case "Slope Erode":
		return m.Label("editor.terrain.slopeErode", text)
	case "Slope weighting":
		return m.Label("editor.terrain.slopeWeighting", text)
	case "Smooth":
		return m.Label("editor.terrain.smooth", text)
	case "Smooth Fill":
		return m.Label("editor.terrain.smoothFill", text)
	case "Smooth Paint":
		return m.Label("editor.terrain.smoothPaint", text)
	case "Smooth normal":
		return m.Label("editor.terrain.smoothNormal", text)
	case "Smoothing":
		return m.Label("editor.terrain.smoothing", text)
	case "Smoothness":
		return m.Label("editor.terrain.smoothness", text)
	case "Snap angle":
		return m.Label("editor.terrain.snapAngle", text)
	case "Snap boundary":
		return m.Label("editor.terrain.snapBoundary", text)
	case "Snap distance":
		return m.Label("editor.terrain.snapDistance", text)
	case "Soft":
		return m.Label("editor.terrain.soft", text)
	case "Softness":
		return m.Label("editor.terrain.softness", text)
	case "Solid preview":
		return m.Label("editor.terrain.solidPreview", text)
	case "Source":
		return m.Label("editor.terrain.source", text)
	case "Spacing":
		return m.Label("editor.terrain.spacing", text)
	case "Sphere":
		return m.Label("editor.terrain.sphere", text)
	case "Spline Remesh":
		return m.Label("editor.terrain.splineRemesh", text)
	case "Split":
		return m.Label("editor.terrain.split", text)
	case "Stairs":
		return m.Label("editor.terrain.stairs", text)
	case "Start angle":
		return m.Label("editor.terrain.startAngle", text)
	case "Step":
		return m.Label("editor.terrain.step", text)
	case "Step count":
		return m.Label("editor.terrain.stepCount", text)
	case "Step size":
		return m.Label("editor.terrain.stepSize", text)
	case "Stitch":
		return m.Label("editor.terrain.stitch", text)
	case "Stop at UVs":
		return m.Label("editor.terrain.stopAtUVs", text)
	case "Stop at normals":
		return m.Label("editor.terrain.stopAtNormals", text)
	case "Stream distance":
		return m.Label("editor.terrain.streamDistance", text)
	case "Strength":
		return m.Label("editor.terrain.strength", text)
	case "Stroke":
		return m.Label("editor.terrain.stroke", text)
	case "Swap with":
		return m.Label("editor.terrain.swapWith", text)
	case "Symmetry":
		return m.Label("editor.terrain.symmetry", text)
	case "Target":
		return m.Label("editor.terrain.target", text)
	case "Terrain threshold":
		return m.Label("editor.terrain.terrainThreshold", text)
	case "Texture":
		return m.Label("editor.terrain.texture", text)
	case "Torus":
		return m.Label("editor.terrain.torus", text)
	case "Translation":
		return m.Label("editor.terrain.translation", text)
	case "Tube radius":
		return m.Label("editor.terrain.tubeRadius", text)
	case "Tube slices":
		return m.Label("editor.terrain.tubeSlices", text)
	case "Turn angle":
		return m.Label("editor.terrain.turnAngle", text)
	case "Twist":
		return m.Label("editor.terrain.twist", text)
	case "UV scale":
		return m.Label("editor.terrain.uvScale", text)
	case "Uniform scale":
		return m.Label("editor.terrain.uniformScale", text)
	case "Unscaled bounds":
		return m.Label("editor.terrain.unscaledBounds", text)
	case "Vertex Paint":
		return m.Label("editor.terrain.vertexPaint", text)
	case "Visibility":
		return m.Label("editor.terrain.visibility", text)
	case "Water":
		return m.Label("editor.terrain.water", text)
	case "Water depth":
		return m.Label("editor.terrain.waterDepth", text)
	case "Water material":
		return m.Label("editor.terrain.waterMaterial", text)
	case "Weight blend":
		return m.Label("editor.terrain.weightBlend", text)
	case "Weight texel size":
		return m.Label("editor.terrain.weightTexelSize", text)
	case "Weight textures":
		return m.Label("editor.terrain.weightTextures", text)
	case "Weld edges":
		return m.Label("editor.terrain.weldEdges", text)
	case "Winding test":
		return m.Label("editor.terrain.windingTest", text)
	case "Wireframe":
		return m.Label("editor.terrain.wireframe", text)
	case "World UV scale":
		return m.Label("editor.terrain.worldUVScale", text)
	case "World bounds":
		return m.Label("editor.terrain.worldBounds", text)
	case "World space":
		return m.Label("editor.terrain.worldSpace", text)
	case "Set width and depth with X and Z. Quads per section multiplies resolution by layout. Snap boundary joins adjacent edges within the distance and angle limits.":
		return m.Label("editor.terrain.setWidthAndDepthWithXAnd", text)
	case "Drag to brush. Ctrl reverses the brush. Shift smooths. Apply stamps at Center.":
		return m.Label("editor.terrain.dragToBrushCtrlReversesTheBrush", text)
	case "Apply appends a new operation to the active layer. Update replaces the selected operation.":
		return m.Label("editor.terrain.applyAppendsANewOperationToThe", text)
	case "Load a height image. Y sets the elevation range. Set segments to 0 for native resolution.":
		return m.Label("editor.terrain.loadAHeightImageYSetsThe", text)
	}
	return text
}
