package animation_workspace

import (
	"errors"
)

// Keep errors readable by automation and logs while deferring display
// formatting until the editor presents the failure.
type displayError struct {
	cause   error
	display func(*Workspace) string
}

func (e *displayError) Error() string { return e.cause.Error() }
func (e *displayError) Unwrap() error { return e.cause }

func (w *Workspace) errorText(err error) string {
	var e *displayError
	if errors.As(err, &e) {
		return e.display(w)
	}
	return w.diagnostic(err.Error())
}

func (w *Workspace) diagnostic(text string) string {
	switch text {
	case "Self is reserved for the player":
		return w.messages().Label("editor.animUI.error.SelfIsReservedForThePlayer", "Self is reserved for the player")
	case "a zero reference scale needs an absolute channel":
		return w.messages().Label("editor.animUI.error.AZeroReferenceScaleNeedsAnAbsoluteChannel", "a zero reference scale needs an absolute channel")
	case "animation changed or has unsaved edits, inspect animation.current first":
		return w.messages().Label("editor.animUI.error.AnimationChangedOrHasUnsavedEditsInspectAnimationCurrent", "animation changed or has unsaved edits, inspect animation.current first")
	case "choose a Stage entity":
		return w.messages().Label("editor.animUI.error.ChooseAStageEntity", "choose a Stage entity")
	case "choose a crossing channel":
		return w.messages().Label("editor.animUI.error.ChooseACrossingChannel", "choose a crossing channel")
	case "choose a different destination or mode":
		return w.messages().Label("editor.animUI.error.ChooseADifferentDestinationOrMode", "choose a different destination or mode")
	case "choose the player entity first":
		return w.messages().Label("editor.animUI.error.ChooseThePlayerEntityFirst", "choose the player entity first")
	case "enter a new path in the Clip panel before saving a copy":
		return w.messages().Label("editor.animUI.error.EnterANewPathInTheClipPanelBefore", "enter a new path in the Clip panel before saving a copy")
	case "enter the marker name":
		return w.messages().Label("editor.animUI.error.EnterTheMarkerName", "enter the marker name")
	case "enter unique track numbers separated by commas":
		return w.messages().Label("editor.animUI.error.EnterUniqueTrackNumbersSeparatedByCommas", "enter unique track numbers separated by commas")
	case "finish editing the animation first":
		return w.messages().Label("editor.animUI.error.FinishEditingTheAnimationFirst", "finish editing the animation first")
	case "finish the current Stage edit first":
		return w.messages().Label("editor.animUI.error.FinishTheCurrentStageEditFirst", "finish the current Stage edit first")
	case "no animation loaded":
		return w.messages().Label("editor.animUI.error.NoAnimationLoaded", "no animation loaded")
	case "open Animation or publish a preview first":
		return w.messages().Label("editor.animUI.error.OpenAnimationOrPublishAPreviewFirst", "open Animation or publish a preview first")
	case "save this clip before assigning it":
		return w.messages().Label("editor.animUI.error.SaveThisClipBeforeAssigningIt", "save this clip before assigning it")
	case "select a track first":
		return w.messages().Label("editor.animUI.error.SelectATrackFirst", "select a track first")
	case "source no longer exists, save a copy":
		return w.messages().Label("editor.animUI.error.SourceNoLongerExistsSaveACopy", "source no longer exists, save a copy")
	case "time outside the clip":
		return w.messages().Label("editor.animUI.error.TimeOutsideTheClip", "time outside the clip")
	case "no matching enabled channel":
		return w.messages().Label("editor.animUI.error.NoMatchingEnabledChannel", "no matching enabled channel")
	case "world axis must be x, y or z":
		return w.messages().Label("editor.animUI.error.WorldAxisMustBeXYOrZ", "world axis must be x, y or z")
	case "non-finite point":
		return w.messages().Label("editor.animUI.error.NonFinitePoint", "non-finite point")
	case "non-finite obstacle bounds":
		return w.messages().Label("editor.animUI.error.NonFiniteObstacleBounds", "non-finite obstacle bounds")
	case "unknown check kind":
		return w.messages().Label("editor.animUI.error.UnknownCheckKind", "unknown check kind")
	case "reduce samples or choose a smaller obstacle subtree":
		return w.messages().Label("editor.animUI.error.ReduceSamplesOrChooseASmallerObstacleSubtree", "reduce samples or choose a smaller obstacle subtree")
	case "samples must be between 2 and 4097":
		return w.messages().Label("editor.animUI.error.SamplesMustBeBetween2And4097", "samples must be between 2 and 4097")
	case "point must be finite":
		return w.messages().Label("editor.animUI.error.PointMustBeFinite", "point must be finite")
	case "select a bound animation target to measure a path":
		return w.messages().Label("editor.animUI.error.SelectABoundAnimationTargetToMeasureAPath", "select a bound animation target to measure a path")
	}
	return text
}
func (w *Workspace) inputCaption(id string) string {
	switch id {
	case "From":
		return w.messages().Label("editor.anim.from", "From")
	case "To":
		return w.messages().Label("editor.anim.to", "To")
	case "Time":
		return w.messages().Label("editor.motion.time", "Time")
	case "Tolerance":
		return w.messages().Label("editor.anim.tolerance", "Tolerance")
	case "Value":
		return w.messages().Label("editor.anim.value", "Value")
	}
	return id
}
