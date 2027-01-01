package material_workspace

import (
	"regexp"
	"strings"

	"kaijuengine.com/localization"
)

var bakeFreezeGamePattern = regexp.MustCompile(`^cannot freeze gameplay parameter ([a-zA-Z_0-9.\-]+)$`)
var bakeWiderPattern = regexp.MustCompile(`^([a-zA-Z_0-9.\-]+) needs ([0-9]+) channels, choose a wider format than ([a-zA-Z_0-9.\-]+)$`)
var bakeUnknownNodePattern = regexp.MustCompile(`^unknown bake node ([a-zA-Z_0-9.\-]+)$`)
var bakeSnapshotTimePattern = regexp.MustCompile(`^([a-zA-Z_0-9.\-]+): supply an explicit snapshot time or multiple frames$`)
var bakeSelectMeshPattern = regexp.MustCompile(`^([a-zA-Z_0-9.\-]+): select a mesh to bake ([a-zA-Z_0-9.\-]+)$`)
var bakeOutsidePattern = regexp.MustCompile(`^([a-zA-Z_0-9.\-]+): UV varies outside the lookup axis$`)
var bakeFreezeStaticPattern = regexp.MustCompile(`^explicitly freeze static parameter ([a-zA-Z_0-9.\-]+) or move the bake boundary$`)
var bakeDynamicPattern = regexp.MustCompile(`^([a-zA-Z_0-9.\-]+): ([a-zA-Z_0-9.\-]+) requires dynamic or unsupported inputs$`)
var bakeUnusedPattern = regexp.MustCompile(`^unused frozen input ([a-zA-Z_0-9.\-]+)$`)

var numbersDiagnostic = regexp.MustCompile(`^Enter ([0-9]+) numbers separated by spaces$`)
var numberDiagnostic = regexp.MustCompile(`^Invalid number (.+)$`)
var replacedDiagnostic = regexp.MustCompile(`^replace texture (.+) in Material Studio first$`)
var parameterMissingDiagnostic = regexp.MustCompile(`^unknown parameter (.+)$`)
var usedInDiagnostic = regexp.MustCompile(`^Used in function (.+)$`)
var maskBaseDiagnostic = regexp.MustCompile(`^missing base image for mask (.+)$`)
var callFirstDiagnostic = regexp.MustCompile(`^add a call to (.+) before previewing its inputs$`)
var invocationDiagnostic = regexp.MustCompile(`^choose an invocation of (.+), for example (.+)$`)
var pathDiagnostic = regexp.MustCompile(`^invalid call path (.+)$`)
var invocationMissingDiagnostic = regexp.MustCompile(`^unknown invocation (.+)$`)
var cycleDiagnostic = regexp.MustCompile(`^dependency cycle at (.+)$`)
var finishNodeDiagnostic = regexp.MustCompile(`^finish connecting (.+) to preview it$`)
var numericPreviewDiagnostic = regexp.MustCompile(`^preview the numeric result of a (.+) operation$`)
var debugStaleDiagnostic = regexp.MustCompile(`^saved (.+), debug assets are stale: ([\s\S]+)$`)
var reloadDiagnostic = regexp.MustCompile(`^Saved\. The previous material is still active\. Correct the reload error and save again\. ([\s\S]+)$`)

// Translate editor diagnostics at the display boundary only. Preserve paths, identifiers, and unknown compiler messages.
func (w *Workspace) diagnostic(text string) string {
	msg := w.messages()
	switch text {
	case "open a different Studio material before changing this ID":
		return msg.Label("editor.material.more.openAnother", "open a different Studio material before changing this ID")
	case "Choose a preview mesh first.":
		return msg.Label("editor.material.more.pickMesh", "Choose a preview mesh first.")
	case "UV coordinates must be finite and within ±65536.":
		return msg.Label("editor.material.more.uvFinite", "UV coordinates must be finite and within ±65536.")
	case "UV chart work budget exceeded. Choose a simpler mesh.":
		return msg.Label("editor.material.more.uvWork", "UV chart work budget exceeded. Choose a simpler mesh.")
	case "UV chart limit exceeded. Choose a mesh below 524,288 triangles.":
		return msg.Label("editor.material.more.uvLimit", "UV chart limit exceeded. Choose a mesh below 524,288 triangles.")

	case "padding requires a mesh and 0..32 texels":
		return msg.Label("editor.material.more.bakemeshPadding", "padding requires a mesh and 0..32 texels")
	case "clip name exceeds 512 bytes":
		return msg.Label("editor.material.more.bakeclipLength", "clip name exceeds 512 bytes")
	case "choose a project mesh for the animation clip":
		return msg.Label("editor.material.more.bakeprojectMesh", "choose a project mesh for the animation clip")
	case "root motion and clip looping require an animation clip":
		return msg.Label("editor.material.more.bakerootClip", "root motion and clip looping require an animation clip")
	case "use linear or nearest sampling":
		return msg.Label("editor.material.more.bakesampling", "use linear or nearest sampling")
	case "UV tiles, mesh inputs and flipbooks require a UV bake":
		return msg.Label("editor.material.more.bakeuvBake", "UV tiles, mesh inputs and flipbooks require a UV bake")
	case "set time in [0,86400] seconds for a UV or LUT bake":
		return msg.Label("editor.material.more.bakebakeTime", "set time in [0,86400] seconds for a UV or LUT bake")
	case "select at least one optional layer":
		return msg.Label("editor.material.more.bakelayerNeeded", "select at least one optional layer")
	case "choose a frame width of 2..2048 and height of 1..2048":
		return msg.Label("editor.material.more.bakeframeSize", "choose a frame width of 2..2048 and height of 1..2048")
	case "use 1..32 UV tiles per axis and an origin in [-4096,4096]":
		return msg.Label("editor.material.more.baketiles", "use 1..32 UV tiles per axis and an origin in [-4096,4096]")
	case "each frame must divide evenly into its UV tiles":
		return msg.Label("editor.material.more.baketileSize", "each frame must divide evenly into its UV tiles")
	case "choose r8, rg8, rgba8, r16f, rg16f, rgba16f or rgba32f":
		return msg.Label("editor.material.more.bakeformat", "choose r8, rg8, rgba8, r16f, rg16f, rgba16f or rgba32f")
	case "use 1..256 frames and at most one column per frame":
		return msg.Label("editor.material.more.bakecolumns", "use 1..256 frames and at most one column per frame")
	case "flipbook FPS must be in [0.01,240]":
		return msg.Label("editor.material.more.bakefps", "flipbook FPS must be in [0.01,240]")
	case "use at least two frames for playback":
		return msg.Label("editor.material.more.bakeminimumFrames", "use at least two frames for playback")
	case "flipbook including unused cells exceeds 4096 per side or 4194304 total texels":
		return msg.Label("editor.material.more.bakeatlasLimit", "flipbook including unused cells exceeds 4096 per side or 4194304 total texels")
	case "last clip frame exceeds the 86400 second preview limit":
		return msg.Label("editor.material.more.bakeclipEnd", "last clip frame exceeds the 86400 second preview limit")
	case "choose a graph node and a scalar axis only for LUTs":
		return msg.Label("editor.material.more.bakelutAxis", "choose a graph node and a scalar axis only for LUTs")
	case "choose 2..4 scalar channel nodes":
		return msg.Label("editor.material.more.bakechannels", "choose 2..4 scalar channel nodes")
	case "format has too few channels for this pack":
		return msg.Label("editor.material.more.bakefewChannels", "format has too few channels for this pack")
	case "editable paint masks retain their original stroke resolution":
		return msg.Label("editor.material.more.bakemaskResolution", "editable paint masks retain their original stroke resolution")
	case "specify a texture parameter to downsize":
		return msg.Label("editor.material.more.bakesmaller", "specify a texture parameter to downsize")
	case "choose uv, lut, pack, resize or optional":
		return msg.Label("editor.material.more.bakebakeType", "choose uv, lut, pack, resize or optional")
	case "bake a scalar, UV, color, vector, position or normal wire":
		return msg.Label("editor.material.more.bakewireType", "bake a scalar, UV, color, vector, position or normal wire")
	case "choose an upstream scalar for the lookup axis":
		return msg.Label("editor.material.more.bakeupstream", "choose an upstream scalar for the lookup axis")
	case "bake expansion limit exceeded":
		return msg.Label("editor.material.more.bakeexpansion", "bake expansion limit exceeded")
	case "lookup axis must feed the selected node":
		return msg.Label("editor.material.more.bakefeed", "lookup axis must feed the selected node")
	case "flipbook output must depend on time":
		return msg.Label("editor.material.more.baketemporal", "flipbook output must depend on time")
	case "mesh bake needs position, normal or vertex color upstream":
		return msg.Label("editor.material.more.bakemeshInput", "mesh bake needs position, normal or vertex color upstream")
	case "a clip bake requires a position or world normal input":
		return msg.Label("editor.material.more.bakeclipInput", "a clip bake requires a position or world normal input")
	case "expected raw texture parameter":
		return msg.Label("editor.material.more.bakeraw", "expected raw texture parameter")
	case "unknown target":
		return msg.Label("editor.material.more.baketarget", "unknown target")

	case "Last valid preview":
		return msg.Label("editor.material.more.live", "Last valid preview")
	case "instructions":
		return msg.Label("editor.material.more.budget", "instructions")
	case "samples":
		return msg.Label("editor.material.more.samples", "samples")
	case "instance bytes":
		return msg.Label("editor.material.more.instanceBudget", "instance bytes")
	case "texture bytes":
		return msg.Label("editor.material.more.textureBudget", "texture bytes")
	case "Unknown texture dimensions":
		return msg.Label("editor.material.more.unknown", "Unknown texture dimensions")
	case "Pack raw mask channels with matching UVs and filters.":
		return msg.Label("editor.material.more.pack", "Pack raw mask channels with matching UVs and filters.")
	case "Reduce the largest data texture and compare at game distance.":
		return msg.Label("editor.material.more.reduce", "Reduce the largest data texture and compare at game distance.")
	case "Compare without an optional layer. Check gameplay tracks before approval.":
		return msg.Label("editor.material.more.optional", "Compare without an optional layer. Check gameplay tracks before approval.")
	case "Bake static UV patterns or a single-axis response into a lookup texture.":
		return msg.Label("editor.material.more.lookup", "Bake static UV patterns or a single-axis response into a lookup texture.")
	case "UVs unavailable for this mesh.":
		return msg.Label("editor.material.more.unavailable", "UVs unavailable for this mesh.")
	case "Some faces have zero UV area.":
		return msg.Label("editor.material.more.uvArea", "Some faces have zero UV area.")
	case "UVs outside the selected UV tiles cannot be painted.":
		return msg.Label("editor.material.more.uvOutside", "UVs outside the selected UV tiles cannot be painted.")
	case "Overlapping UVs share painted marks.":
		return msg.Label("editor.material.more.uvOverlap", "Overlapping UVs share painted marks.")
	case "No usable UV triangles in the selected UV tiles.":
		return msg.Label("editor.material.more.triangles", "No usable UV triangles in the selected UV tiles.")
	case "choose a usable UV grid.":
		return msg.Label("editor.material.more.uvGrid", "choose a usable UV grid.")
	case "no visible UVs in this grid. Try Fit to mesh":
		return msg.Label("editor.material.more.uvFit", "no visible UVs in this grid. Try Fit to mesh")
	case "mesh UVs exceed the supported tile range":
		return msg.Label("editor.material.more.uvRange", "mesh UVs exceed the supported tile range")
	case "choose a mesh with UVs":
		return msg.Label("editor.material.more.uvMesh", "choose a mesh with UVs")
	case "invalid mesh UV indices":
		return msg.Label("editor.material.more.uvIndices", "invalid mesh UV indices")
	case "source missing, save a copy":
		return msg.Label("editor.material.more.source", "source missing, save a copy")
	case "material build already in progress":
		return msg.Label("editor.material.more.busy", "material build already in progress")
	case "publish the alternative as a separate material to keep the master editable":
		return msg.Label("editor.material.more.separate", "publish the alternative as a separate material to keep the master editable")
	case "Material changed on disk. Reopen or save a copy.":
		return msg.Label("editor.material.more.changed", "Material changed on disk. Reopen or save a copy.")
	case "material id already in use":
		return msg.Label("editor.material.more.used", "material id already in use")
	case "wait for the live material preview":
		return msg.Label("editor.material.more.wait", "wait for the live material preview")
	case "release Compare and node preview before sampling":
		return msg.Label("editor.material.more.sampleStop", "release Compare and node preview before sampling")
	case "use a Studio, Daylight or Night rig for isolated measurements":
		return msg.Label("editor.material.more.rig", "use a Studio, Daylight or Night rig for isolated measurements")
	case "the preview changed during measurement, please repeat the gesture":
		return msg.Label("editor.material.more.repeat", "the preview changed during measurement, please repeat the gesture")
	case "Select two or more cards to align":
		return msg.Label("editor.material.more.align", "Select two or more cards to align")
	case "Select cards to group":
		return msg.Label("editor.material.more.group", "Select cards to group")
	case "Remove the graph reference first":
		return msg.Label("editor.material.more.removeRef", "Remove the graph reference first")
	case "choose Selected with an active Stage character":
		return msg.Label("editor.material.more.character", "choose Selected with an active Stage character")
	case "wait for preview before pinning":
		return msg.Label("editor.material.more.pin", "wait for preview before pinning")
	case "select a mesh in Stage first":
		return msg.Label("editor.material.more.mesh", "select a mesh in Stage first")
	case "empty preview mesh":
		return msg.Label("editor.material.more.empty", "empty preview mesh")
	case "release Compare before switching animated meshes":
		return msg.Label("editor.material.more.release", "release Compare before switching animated meshes")
	case "preview has no material program":
		return msg.Label("editor.material.more.program", "preview has no material program")
	case "expected grayscale mask":
		return msg.Label("editor.material.more.grayscale", "expected grayscale mask")
	case "mask upload needs a render device":
		return msg.Label("editor.material.more.device", "mask upload needs a render device")
	case "select a node to preview":
		return msg.Label("editor.material.more.node", "select a node to preview")
	case "connect all inputs of the previewed node":
		return msg.Label("editor.material.more.inputs", "connect all inputs of the previewed node")
	}
	for _, prefix := range []string{"instructions", "samples", "instance bytes", "texture bytes"} {
		if strings.HasPrefix(text, prefix+" ") && strings.Contains(text, " > ") {
			return w.diagnostic(prefix) + text[len(prefix):]
		}
	}
	if rest, ok := strings.CutPrefix(text, "Last valid preview · "); ok {
		return w.diagnostic("Last valid preview") + " · " + w.diagnostic(rest)
	}
	if rest, ok := strings.CutPrefix(text, "Unknown texture dimensions: "); ok {
		return w.diagnostic("Unknown texture dimensions") + ": " + rest
	}
	if rest, ok := strings.CutPrefix(text, "choose a usable UV grid. "); ok {
		return w.diagnostic("choose a usable UV grid.") + " " + w.diagnostic(rest)
	}
	if match := bakeFreezeGamePattern.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.bakefreezeGame", "cannot freeze gameplay parameter {name}", localization.Args{"name": match[1]})
	}
	if match := bakeWiderPattern.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.bakewider", "{type} needs {count} channels, choose a wider format than {format}", localization.Args{"type": match[1], "count": match[2], "format": match[3]})
	}
	if match := bakeUnknownNodePattern.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.bakeunknownNode", "unknown bake node {name}", localization.Args{"name": match[1]})
	}
	if match := bakeSnapshotTimePattern.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.bakesnapshotTime", "{name}: supply an explicit snapshot time or multiple frames", localization.Args{"name": match[1]})
	}
	if match := bakeSelectMeshPattern.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.bakeselectMesh", "{name}: select a mesh to bake {op}", localization.Args{"name": match[1], "op": match[2]})
	}
	if match := bakeOutsidePattern.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.bakeoutside", "{name}: UV varies outside the lookup axis", localization.Args{"name": match[1]})
	}
	if match := bakeFreezeStaticPattern.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.bakefreezeStatic", "explicitly freeze static parameter {name} or move the bake boundary", localization.Args{"name": match[1]})
	}
	if match := bakeDynamicPattern.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.bakedynamic", "{name}: {op} requires dynamic or unsupported inputs", localization.Args{"name": match[1], "op": match[2]})
	}
	if match := bakeUnusedPattern.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.bakeunused", "unused frozen input {name}", localization.Args{"name": match[1]})
	}
	if match := numbersDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.numbers", "Enter {count} numbers separated by spaces", localization.Args{"count": match[1]})
	}
	if match := numberDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.number", "Invalid number {value}", localization.Args{"value": match[1]})
	}
	if match := replacedDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.replaced", "replace texture {id} in Material Studio first", localization.Args{"id": match[1]})
	}
	if match := parameterMissingDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.parameterMissing", "unknown parameter {id}", localization.Args{"id": match[1]})
	}
	if match := usedInDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.usedIn", "Used in function {id}", localization.Args{"id": match[1]})
	}
	if match := maskBaseDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.maskBase", "missing base image for mask {id}", localization.Args{"id": match[1]})
	}
	if match := callFirstDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.callFirst", "add a call to {id} before previewing its inputs", localization.Args{"id": match[1]})
	}
	if match := invocationDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.invocation", "choose an invocation of {id}, for example {path}", localization.Args{"id": match[1], "path": match[2]})
	}
	if match := pathDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.path", "invalid call path {id}", localization.Args{"id": match[1]})
	}
	if match := invocationMissingDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.invocationMissing", "unknown invocation {id}", localization.Args{"id": match[1]})
	}
	if match := cycleDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.cycle", "dependency cycle at {id}", localization.Args{"id": match[1]})
	}
	if match := finishNodeDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.finishNode", "finish connecting {id} to preview it", localization.Args{"id": match[1]})
	}
	if match := numericPreviewDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.numericPreview", "preview the numeric result of a {type} operation", localization.Args{"type": match[1]})
	}
	if match := debugStaleDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.debugStale", "saved {path}, debug assets are stale: {error}", localization.Args{"path": match[1], "error": match[2]})
	}
	if match := reloadDiagnostic.FindStringSubmatch(text); match != nil {
		return msg.FormatLabel("editor.material.more.reload", "Saved. The previous material is still active. Correct the reload error and save again. {error}", localization.Args{"error": match[1]})
	}
	return w.compilerDiagnostic(text)
}
