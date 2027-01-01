package motion_workspace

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
	case "Motion document changed, inspect and retry":
		return w.messages().Label("editor.animUI.motionError.MotionDocumentChangedInspectAndRetry", "Motion document changed, inspect and retry")
	case "Motion source changed or moved, discard and reopen before reviewing":
		return w.messages().Label("editor.animUI.motionError.MotionSourceChangedOrMovedDiscardAndReopenBefore", "Motion source changed or moved, discard and reopen before reviewing")
	case "Motion source changed or moved, reopen before publishing":
		return w.messages().Label("editor.animUI.motionError.MotionSourceChangedOrMovedReopenBeforePublishing", "Motion source changed or moved, reopen before publishing")
	case "a counter needs numeric text":
		return w.messages().Label("editor.animUI.motionError.ACounterNeedsNumericText", "a counter needs numeric text")
	case "accept or discard the proposal first":
		return w.messages().Label("editor.animUI.motionError.AcceptOrDiscardTheProposalFirst", "accept or discard the proposal first")
	case "add a second key to set the duration":
		return w.messages().Label("editor.animUI.motionError.AddASecondKeyToSetTheDuration", "add a second key to set the duration")
	case "add a shadow or glow before animating blur":
		return w.messages().Label("editor.animUI.motionError.AddAShadowOrGlowBeforeAnimatingBlur", "add a shadow or glow before animating blur")
	case "cannot convert bound position":
		return w.messages().Label("editor.animUI.motionError.CannotConvertBoundPosition", "cannot convert bound position")
	case "cannot sample track":
		return w.messages().Label("editor.animUI.motionError.CannotSampleTrack", "cannot sample track")
	case "choose a canvas mode":
		return w.messages().Label("editor.animUI.motionError.ChooseACanvasMode", "choose a canvas mode")
	case "choose a valid object and destination group":
		return w.messages().Label("editor.animUI.motionError.ChooseAValidObjectAndDestinationGroup", "choose a valid object and destination group")
	case "close Motion Output before editing":
		return w.messages().Label("editor.animUI.motionError.CloseMotionOutputBeforeEditing", "close Motion Output before editing")
	case "duration is parameter driven":
		return w.messages().Label("editor.animUI.motionError.DurationIsParameterDriven", "duration is parameter driven")
	case "edit the follow path or animate a parent instead":
		return w.messages().Label("editor.animUI.motionError.EditTheFollowPathOrAnimateAParentInstead", "edit the follow path or animate a parent instead")
	case "end must follow the last unit's start":
		return w.messages().Label("editor.animUI.motionError.EndMustFollowTheLastUnitSStart", "end must follow the last unit's start")
	case "enter non-negative seconds":
		return w.messages().Label("editor.animUI.motionError.EnterNonNegativeSeconds", "enter non-negative seconds")
	case "enter sample times in seconds separated by commas":
		return w.messages().Label("editor.animUI.motionError.EnterSampleTimesInSecondsSeparatedByCommas", "enter sample times in seconds separated by commas")
	case "enter start time in seconds":
		return w.messages().Label("editor.animUI.motionError.EnterStartTimeInSeconds", "enter start time in seconds")
	case "enter video time in seconds":
		return w.messages().Label("editor.animUI.motionError.EnterVideoTimeInSeconds", "enter video time in seconds")
	case "expected changes, canvas, before, after, accept or discard":
		return w.messages().Label("editor.animUI.motionError.ExpectedChangesCanvasBeforeAfterAcceptOrDiscard", "expected changes, canvas, before, after, accept or discard")
	case "finish editing before changing history":
		return w.messages().Label("editor.animUI.motionError.FinishEditingBeforeChangingHistory", "finish editing before changing history")
	case "finish editing or reviewing before saving":
		return w.messages().Label("editor.animUI.motionError.FinishEditingOrReviewingBeforeSaving", "finish editing or reviewing before saving")
	case "finish the active Motion edit first":
		return w.messages().Label("editor.animUI.motionError.FinishTheActiveMotionEditFirst", "finish the active Motion edit first")
	case "finish the active edit first":
		return w.messages().Label("editor.animUI.motionError.FinishTheActiveEditFirst", "finish the active edit first")
	case "invalid Motion workspace command":
		return w.messages().Label("editor.animUI.motionError.InvalidMotionWorkspaceCommand", "invalid Motion workspace command")
	case "key a solid color or animate a parent instead":
		return w.messages().Label("editor.animUI.motionError.KeyASolidColorOrAnimateAParentInstead", "key a solid color or animate a parent instead")
	case "key is already unbound":
		return w.messages().Label("editor.animUI.motionError.KeyIsAlreadyUnbound", "key is already unbound")
	case "key time is parameter driven":
		return w.messages().Label("editor.animUI.motionError.KeyTimeIsParameterDriven", "key time is parameter driven")
	case "key value is parameter driven • edit Inputs or Unlink first":
		return w.messages().Label("editor.animUI.motionError.KeyValueIsParameterDrivenEditInputsOrUnlink", "key value is parameter driven • edit Inputs or Unlink first")
	case "linked Motion changed, discard and review a new proposal":
		return w.messages().Label("editor.animUI.motionError.LinkedMotionChangedDiscardAndReviewANewProposal", "linked Motion changed, discard and review a new proposal")
	case "linked Motion changed, inspect and retry":
		return w.messages().Label("editor.animUI.motionError.LinkedMotionChangedInspectAndRetry", "linked Motion changed, inspect and retry")
	case "linked content changed, reopen and review before rendering":
		return w.messages().Label("editor.animUI.motionError.LinkedContentChangedReopenAndReviewBeforeRendering", "linked content changed, reopen and review before rendering")
	case "missing Motion input page":
		return w.messages().Label("editor.animUI.motionError.MissingMotionInputPage", "missing Motion input page")
	case "missing animated shape":
		return w.messages().Label("editor.animUI.motionError.MissingAnimatedShape", "missing animated shape")
	case "no Motion proposal is pending":
		return w.messages().Label("editor.animUI.motionError.NoMotionProposalIsPending", "no Motion proposal is pending")
	case "no artist output job is running":
		return w.messages().Label("editor.animUI.motionError.NoArtistOutputJobIsRunning", "no artist output job is running")
	case "offset is parameter driven":
		return w.messages().Label("editor.animUI.motionError.OffsetIsParameterDriven", "offset is parameter driven")
	case "open Motion FX first":
		return w.messages().Label("editor.animUI.motionError.OpenMotionFxFirst", "open Motion FX first")
	case "pause Motion FX before editing at the playhead":
		return w.messages().Label("editor.animUI.motionError.PauseMotionFxBeforeEditingAtThePlayhead", "pause Motion FX before editing at the playhead")
	case "place Exit after the previous movement":
		return w.messages().Label("editor.animUI.motionError.PlaceExitAfterThePreviousMovement", "place Exit after the previous movement")
	case "position already animated • edit its first key in Motion":
		return w.messages().Label("editor.animUI.motionError.PositionAlreadyAnimatedEditItsFirstKeyInMotion", "position already animated • edit its first key in Motion")
	case "position has animated axes or a path • move a parent group instead":
		return w.messages().Label("editor.animUI.motionError.PositionHasAnimatedAxesOrAPathMoveA", "position has animated axes or a path • move a parent group instead")
	case "proposals require a live draft and a separate save":
		return w.messages().Label("editor.animUI.motionError.ProposalsRequireALiveDraftAndASeparateSave", "proposals require a live draft and a separate save")
	case "refresh the timeline first":
		return w.messages().Label("editor.animUI.motionError.RefreshTheTimelineFirst", "refresh the timeline first")
	case "remove group tracks before ungrouping":
		return w.messages().Label("editor.animUI.motionError.RemoveGroupTracksBeforeUngrouping", "remove group tracks before ungrouping")
	case "review the pending proposal first":
		return w.messages().Label("editor.animUI.motionError.ReviewThePendingProposalFirst", "review the pending proposal first")
	case "select a single group to ungroup":
		return w.messages().Label("editor.animUI.motionError.SelectASingleGroupToUngroup", "select a single group to ungroup")
	case "select a text track or several animated objects":
		return w.messages().Label("editor.animUI.motionError.SelectATextTrackOrSeveralAnimatedObjects", "select a text track or several animated objects")
	case "select a track":
		return w.messages().Label("editor.animUI.motionError.SelectATrack", "select a track")
	case "select an object with a follow track":
		return w.messages().Label("editor.animUI.motionError.SelectAnObjectWithAFollowTrack", "select an object with a follow track")
	case "select one object to animate":
		return w.messages().Label("editor.animUI.motionError.SelectOneObjectToAnimate", "select one object to animate")
	case "select text to spread letters or words":
		return w.messages().Label("editor.animUI.motionError.SelectTextToSpreadLettersOrWords", "select text to spread letters or words")
	case "set filters and locks before proposing":
		return w.messages().Label("editor.animUI.motionError.SetFiltersAndLocksBeforeProposing", "set filters and locks before proposing")
	case "spread is parameter driven":
		return w.messages().Label("editor.animUI.motionError.SpreadIsParameterDriven", "spread is parameter driven")
	case "start a lesson first":
		return w.messages().Label("editor.animUI.motionError.StartALessonFirst", "start a lesson first")
	case "start is parameter driven":
		return w.messages().Label("editor.animUI.motionError.StartIsParameterDriven", "start is parameter driven")
	case "this transform uses a binding • edit the parameter or move a parent group":
		return w.messages().Label("editor.animUI.motionError.ThisTransformUsesABindingEditTheParameterOr", "this transform uses a binding • edit the parameter or move a parent group")
	case "timeline not available during a live edit":
		return w.messages().Label("editor.animUI.motionError.TimelineNotAvailableDuringALiveEdit", "timeline not available during a live edit")
	case "unknown key":
		return w.messages().Label("editor.animUI.motionError.UnknownKey", "unknown key")
	case "unknown output control":
		return w.messages().Label("editor.animUI.motionError.UnknownOutputControl", "unknown output control")
	case "unlock the animation target first":
		return w.messages().Label("editor.animUI.motionError.UnlockTheAnimationTargetFirst", "unlock the animation target first")
	case "use Design to translate a follow path":
		return w.messages().Label("editor.animUI.motionError.UseDesignToTranslateAFollowPath", "use Design to translate a follow path")
	case "use a number, [x,y], #hex or $parameter":
		return w.messages().Label("editor.animUI.motionError.UseANumberXYHexOrParameter", "use a number, [x,y], #hex or $parameter")
	case "use motion.current before changing the workspace":
		return w.messages().Label("editor.animUI.motionError.UseMotionCurrentBeforeChangingTheWorkspace", "use motion.current before changing the workspace")
	case "wait for the output job or cancel it first":
		return w.messages().Label("editor.animUI.motionError.WaitForTheOutputJobOrCancelItFirst", "wait for the output job or cancel it first")
	}
	return text
}
