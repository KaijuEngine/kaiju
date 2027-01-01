package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"strings"

	"kaijuengine.com/localization"
)

// Keep validation errors unchanged for automation and translate them only
// when displaying a PCG, mesh or raster input in the inspector.
func (w *Workspace) inputDiagnostic(err error) string {
	if err == nil {
		return ""
	}
	text := err.Error()
	switch text {
	case "select a generated operation first":
		return w.messages().Label("editor.terrain.input.selectAGeneratedOperationFirst", "select a generated operation first")
	case "no points in this group":
		return w.messages().Label("editor.terrain.input.noPointsInThisGroup", "no points in this group")
	case "enter three finite numbers for X Y Z":
		return w.messages().Label("editor.terrain.input.enterThreeFiniteNumbersForXY", "enter three finite numbers for X Y Z")
	case "finish the terrain preview or stroke first":
		return w.messages().Label("editor.terrain.input.finishTheTerrainPreviewOrStrokeFirst", "finish the terrain preview or stroke first")
	case "choose a strength in [0,1]":
		return w.messages().Label("editor.terrain.input.chooseAStrengthIn01", "choose a strength in [0,1]")
	case "use nonzero scales":
		return w.messages().Label("editor.terrain.input.useNonzeroScales", "use nonzero scales")
	case "reload, query or reset this point batch first":
		return w.messages().Label("editor.terrain.input.reloadQueryOrResetThisPointBatch", "reload, query or reset this point batch first")
	case "use at most 4096 points":
		return w.messages().Label("editor.terrain.input.useAtMost4096Points", "use at most 4096 points")
	case "select a point first":
		return w.messages().Label("editor.terrain.input.selectAPointFirst", "select a point first")
	case "unknown PCG point action":
		return w.messages().Label("editor.terrain.input.unknownPcgPointAction", "unknown PCG point action")
	case "choose an existing point number":
		return w.messages().Label("editor.terrain.input.chooseAnExistingPointNumber", "choose an existing point number")
	case "enter a weight in [0,1]":
		return w.messages().Label("editor.terrain.input.enterAWeightIn01", "enter a weight in [0,1]")
	case "enter a weight channel name":
		return w.messages().Label("editor.terrain.input.enterAWeightChannelName", "enter a weight channel name")
	case "query or add a point first":
		return w.messages().Label("editor.terrain.input.queryOrAddAPointFirst", "query or add a point first")
	case "point position overflow":
		return w.messages().Label("editor.terrain.input.pointPositionOverflow", "point position overflow")
	case "use at most 128 weight channels":
		return w.messages().Label("editor.terrain.input.useAtMost128WeightChannels", "use at most 128 weight channels")
	case "the source layer changed, reload or query these points again":
		return w.messages().Label("editor.terrain.input.theSourceLayerChangedReloadOrQuery", "the source layer changed, reload or query these points again")
	case "query or add points first":
		return w.messages().Label("editor.terrain.input.queryOrAddPointsFirst", "query or add points first")
	case "unknown PCG commit action":
		return w.messages().Label("editor.terrain.input.unknownPcgCommitAction", "unknown PCG commit action")
	case "set a weight on this point first":
		return w.messages().Label("editor.terrain.input.setAWeightOnThisPointFirst", "set a weight on this point first")
	case "select a box preview region first":
		return w.messages().Label("editor.terrain.input.selectABoxPreviewRegionFirst", "select a box preview region first")
	case "choose a nonempty source mesh first":
		return w.messages().Label("editor.terrain.input.chooseANonemptySourceMeshFirst", "choose a nonempty source mesh first")
	case "finish the stroke or review the proposal before editing a source":
		return w.messages().Label("editor.terrain.input.finishTheStrokeOrReviewTheProposal", "finish the stroke or review the proposal before editing a source")
	case "open the mesh snapshot before editing it":
		return w.messages().Label("editor.terrain.input.openTheMeshSnapshotBeforeEditingIt", "open the mesh snapshot before editing it")
	case "enter an ID starting at 1":
		return w.messages().Label("editor.terrain.input.enterAnIdStartingAt1", "enter an ID starting at 1")
	case "enter a nonnegative 32-bit normal group ID":
		return w.messages().Label("editor.terrain.input.enterANonnegative32BitNormalGroup", "enter a nonnegative 32-bit normal group ID")
	case "keep at least one triangle or clear the source mesh":
		return w.messages().Label("editor.terrain.input.keepAtLeastOneTriangleOrClear", "keep at least one triangle or clear the source mesh")
	case "unknown source mesh edit":
		return w.messages().Label("editor.terrain.input.unknownSourceMeshEdit", "unknown source mesh edit")
	case "choose a mesh or raster snapshot":
		return w.messages().Label("editor.terrain.input.chooseAMeshOrRasterSnapshot", "choose a mesh or raster snapshot")
	case "null is not a terrain snapshot value":
		return w.messages().Label("editor.terrain.input.nullIsNotATerrainSnapshotValue", "null is not a terrain snapshot value")
	case "terrain snapshot exceeds 512 MiB":
		return w.messages().Label("editor.terrain.input.terrainSnapshotExceeds512Mib", "terrain snapshot exceeds 512 MiB")
	case "finish the active stroke or proposal before replacing a tool input":
		return w.messages().Label("editor.terrain.input.finishTheActiveStrokeOrProposalBefore", "finish the active stroke or proposal before replacing a tool input")
	case "choose a separate .json snapshot file":
		return w.messages().Label("editor.terrain.input.chooseASeparateJsonSnapshotFile", "choose a separate .json snapshot file")
	case "no mesh or raster to export":
		return w.messages().Label("editor.terrain.input.noMeshOrRasterToExport", "no mesh or raster to export")
	case "provide at least one input edit":
		return w.messages().Label("editor.terrain.input.provideAtLeastOneInputEdit", "provide at least one input edit")
	case "keep at least one source triangle":
		return w.messages().Label("editor.terrain.input.keepAtLeastOneSourceTriangle", "keep at least one source triangle")
	case "vertex index out of range":
		return w.messages().Label("editor.terrain.input.vertexIndexOutOfRange", "vertex index out of range")
	case "face index out of range":
		return w.messages().Label("editor.terrain.input.faceIndexOutOfRange", "face index out of range")
	case "provide vertex properties":
		return w.messages().Label("editor.terrain.input.provideVertexProperties", "provide vertex properties")
	case "provide an existing channel and weight value":
		return w.messages().Label("editor.terrain.input.provideAnExistingChannelAndWeightValue", "provide an existing channel and weight value")
	case "too many vertices":
		return w.messages().Label("editor.terrain.input.tooManyVertices", "too many vertices")
	case "remove only unused vertices":
		return w.messages().Label("editor.terrain.input.removeOnlyUnusedVertices", "remove only unused vertices")
	case "provide three corners within the face limit":
		return w.messages().Label("editor.terrain.input.provideThreeCornersWithinTheFaceLimit", "provide three corners within the face limit")
	case "provide face corners or section":
		return w.messages().Label("editor.terrain.input.provideFaceCornersOrSection", "provide face corners or section")
	case "provide three distinct one-based vertex numbers":
		return w.messages().Label("editor.terrain.input.provideThreeDistinctOneBasedVertexNumbers", "provide three distinct one-based vertex numbers")
	case "provide a pivot":
		return w.messages().Label("editor.terrain.input.provideAPivot", "provide a pivot")
	case "provide a channel name":
		return w.messages().Label("editor.terrain.input.provideAChannelName", "provide a channel name")
	case "choose a new channel within the 128-channel limit":
		return w.messages().Label("editor.terrain.input.chooseANewChannelWithinThe128", "choose a new channel within the 128-channel limit")
	case "invalid raster dimensions":
		return w.messages().Label("editor.terrain.input.invalidRasterDimensions", "invalid raster dimensions")
	case "invalid raster value":
		return w.messages().Label("editor.terrain.input.invalidRasterValue", "invalid raster value")
	case "expected one RGBA color per raster sample":
		return w.messages().Label("editor.terrain.input.expectedOneRgbaColorPerRasterSample", "expected one RGBA color per raster sample")
	case "invalid raster color":
		return w.messages().Label("editor.terrain.input.invalidRasterColor", "invalid raster color")
	case "too many weight channels":
		return w.messages().Label("editor.terrain.input.tooManyWeightChannels", "too many weight channels")
	}
	if cause := errors.Unwrap(err); cause != nil {
		prefix, ok := strings.CutSuffix(text, ": "+cause.Error())
		if action, source := strings.CutPrefix(prefix, "source "); ok && source {
			return w.messages().FormatLabel("editor.terrain.input.sourceEdit", "source {action}: {detail}", localization.Args{"action": action, "detail": w.inputDiagnostic(cause)})
		}
		if idx, edit := strings.CutPrefix(prefix, "input edit "); ok && edit {
			return w.messages().FormatLabel("editor.terrain.input.inputEdit", "input edit {index}: {detail}", localization.Args{"index": idx, "detail": w.inputDiagnostic(cause)})
		}
		if localized := w.inputDiagnostic(cause); localized != cause.Error() {
			if ok {
				return prefix + ": " + localized
			}
			return localized
		}
	}
	if name, ok := strings.CutPrefix(text, "unknown weight channel "); ok {
		return w.messages().FormatLabel("editor.terrain.input.unknownChannel", "unknown weight channel {name}", localization.Args{"name": name})
	}
	if name, ok := strings.CutPrefix(text, "invalid weight channel "); ok {
		return w.messages().FormatLabel("editor.terrain.input.invalidChannel", "invalid weight channel {name}", localization.Args{"name": name})
	}
	var x, y, n int
	if _, e := fmt.Sscanf(text, "choose vertex 1 to %d and face 1 to %d", &x, &y); e == nil && text == fmt.Sprintf("choose vertex 1 to %d and face 1 to %d", x, y) {
		return w.messages().FormatLabel("editor.terrain.input.sourceRange", "choose vertex 1 to {vertices} and face 1 to {faces}", localization.Args{"vertices": x, "faces": y})
	}
	if _, e := fmt.Sscanf(text, "raster dimensions %d x %d must contain 1 to %d samples", &x, &y, &n); e == nil && text == fmt.Sprintf("raster dimensions %d x %d must contain 1 to %d samples", x, y, n) {
		return w.messages().FormatLabel("editor.terrain.input.size", "raster dimensions {width} x {height} must contain 1 to {max} samples", localization.Args{"width": x, "height": y, "max": n})
	}
	if _, e := fmt.Sscanf(text, "input edit %d needs finite RGBA components", &n); e == nil && text == fmt.Sprintf("input edit %d needs finite RGBA components", n) {
		return w.messages().FormatLabel("editor.terrain.input.rgba", "input edit {id} needs finite RGBA components", localization.Args{"id": n})
	}
	if _, e := fmt.Sscanf(text, "input edit %d needs a valid raster sample index and value or RGBA color", &n); e == nil && text == fmt.Sprintf("input edit %d needs a valid raster sample index and value or RGBA color", n) {
		return w.messages().FormatLabel("editor.terrain.input.sample", "input edit {id} needs a valid raster sample index and value or RGBA color", localization.Args{"id": n})
	}
	return w.terrainDiagnostic(err)
}
