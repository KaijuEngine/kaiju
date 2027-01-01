package ui_workspace

import (
	"regexp"
	"strings"
	"sync"

	"kaijuengine.com/localization"
)

// KUI, CSS and automation share English diagnostics with the CLI. Translate
// recognized messages only when presenting them in Studio. Never rewrite the
// underlying error, source or report, or interpret user values as templates.
func studioDiagnostic(m *localization.Messages, text string) string {
	if text == "" || m == nil || m.Locale() == "" {
		return text
	}
	return renderStudioDiagnostic(m, text, 0)
}

func renderStudioDiagnostic(m *localization.Messages, text string, depth int) string {
	switch text {
	case "sample a point inside the viewport":
		return m.Label("editor.studio.diagnosticSampleAPointInsideTheViewport", "sample a point inside the viewport")
	case "extract the slot's content instead of its assignment":
		return m.Label("editor.studio.diagnosticExtractTheSlotSContentInstead", "extract the slot's content instead of its assignment")
	case "choose a child of the screen":
		return m.Label("editor.studio.diagnosticChooseAChildOfTheScreen", "choose a child of the screen")
	case "Sample data must be a JSON object":
		return m.Label("editor.studio.diagnosticSampleDataMustBeAJson", "Sample data must be a JSON object")
	case "UI sample data differs from the preview, refresh ui.current":
		return m.Label("editor.studio.diagnosticUiSampleDataDiffersFromThe", "UI sample data differs from the preview, refresh ui.current")
	case "UI Studio changed, inspect ui.current again":
		return m.Label("editor.studio.diagnosticUiStudioChangedInspectUiCurrent", "UI Studio changed, inspect ui.current again")
	case "UI dependencies changed":
		return m.Label("editor.studio.diagnosticUiDependenciesChanged", "UI dependencies changed")
	case "dismiss a proposal in UI Studio first (limit 8)":
		return m.Label("editor.studio.diagnosticDismissAProposalInUiStudio", "dismiss a proposal in UI Studio first (limit 8)")
	case "a proposal with this name is already in Review":
		return m.Label("editor.studio.diagnosticAProposalWithThisNameIs", "a proposal with this name is already in Review")
	case "Screen or sample changed. Create a fresh proposal from ui.current.":
		return m.Label("editor.studio.diagnosticScreenOrSampleChangedCreateA", "Screen or sample changed. Create a fresh proposal from ui.current.")
	case "Scenarios or protections changed. Refresh the proposal.":
		return m.Label("editor.studio.diagnosticScenariosOrProtectionsChangedRefreshThe", "Scenarios or protections changed. Refresh the proposal.")
	case "Use unique change numbers separated by commas, or clear the field for all changes.":
		return m.Label("editor.studio.diagnosticUseUniqueChangeNumbersSeparatedBy", "Use unique change numbers separated by commas, or clear the field for all changes.")
	case "Select a shared proposal.":
		return m.Label("editor.studio.diagnosticSelectASharedProposal", "Select a shared proposal.")
	case "Save the screen before managing protections.":
		return m.Label("editor.studio.diagnosticSaveTheScreenBeforeManagingProtections", "Save the screen before managing protections.")
	case "Select a protection to release.":
		return m.Label("editor.studio.diagnosticSelectAProtectionToRelease", "Select a protection to release.")
	case "Enter at most 32 widths.":
		return m.Label("editor.studio.diagnosticEnterAtMost32Widths", "Enter at most 32 widths.")
	case "Enter logical widths separated by commas.":
		return m.Label("editor.studio.diagnosticEnterLogicalWidthsSeparatedByCommas", "Enter logical widths separated by commas.")
	case "Render your design before running scenarios.":
		return m.Label("editor.studio.diagnosticRenderYourDesignBeforeRunningScenarios", "Render your design before running scenarios.")
	case "Pin a scenario first.":
		return m.Label("editor.studio.diagnosticPinAScenarioFirst", "Pin a scenario first.")
	case "Select a scenario.":
		return m.Label("editor.studio.diagnosticSelectAScenario", "Select a scenario.")
	case "The screen changed. Replay again.":
		return m.Label("editor.studio.diagnosticTheScreenChangedReplayAgain", "The screen changed. Replay again.")
	case "Scenario settings changed. Reload first.":
		return m.Label("editor.studio.diagnosticScenarioSettingsChangedReloadFirst", "Scenario settings changed. Reload first.")
	case "Replay a scenario with an approved image first.":
		return m.Label("editor.studio.diagnosticReplayAScenarioWithAnApproved", "Replay a scenario with an approved image first.")
	case "Replay a scenario before approving its image.":
		return m.Label("editor.studio.diagnosticReplayAScenarioBeforeApprovingIts", "Replay a scenario before approving its image.")
	case "Save the screen and replay before approving a reference.":
		return m.Label("editor.studio.diagnosticSaveTheScreenAndReplayBefore", "Save the screen and replay before approving a reference.")
	case "Replay the current screen first.":
		return m.Label("editor.studio.diagnosticReplayTheCurrentScreenFirst", "Replay the current screen first.")
	case "Open a document first.":
		return m.Label("editor.studio.diagnosticOpenADocumentFirst", "Open a document first.")
	case "Render your design before pinning a scenario.":
		return m.Label("editor.studio.diagnosticRenderYourDesignBeforePinningA", "Render your design before pinning a scenario.")
	case "Choose a new name. This scenario already exists.":
		return m.Label("editor.studio.diagnosticChooseANewNameThisScenario", "Choose a new name. This scenario already exists.")
	case "Select two layers to keep separate.":
		return m.Label("editor.studio.diagnosticSelectTwoLayersToKeepSeparate", "Select two layers to keep separate.")
	case "Select the exact first occurrence, then Shift-click the second layer.":
		return m.Label("editor.studio.diagnosticSelectTheExactFirstOccurrenceThen", "Select the exact first occurrence, then Shift-click the second layer.")
	case "Both layers must be visible on the canvas.":
		return m.Label("editor.studio.diagnosticBothLayersMustBeVisibleOn", "Both layers must be visible on the canvas.")
	case "Select a requirement to remove.":
		return m.Label("editor.studio.diagnosticSelectARequirementToRemove", "Select a requirement to remove.")
	case "Render the design before adding checks.":
		return m.Label("editor.studio.diagnosticRenderTheDesignBeforeAddingChecks", "Render the design before adding checks.")
	case "Play an action and pause, or replay the scenario first.":
		return m.Label("editor.studio.diagnosticPlayAnActionAndPauseOr", "Play an action and pause, or replay the scenario first.")
	case "Enter a frame budget in milliseconds.":
		return m.Label("editor.studio.diagnosticEnterAFrameBudgetInMilliseconds", "Enter a frame budget in milliseconds.")
	case "Enter a safe inset in pixels.":
		return m.Label("editor.studio.diagnosticEnterASafeInsetInPixels", "Enter a safe inset in pixels.")
	case "This requirement already exists.":
		return m.Label("editor.studio.diagnosticThisRequirementAlreadyExists", "This requirement already exists.")
	case "Nonzero blur is unsupported. Use offset, spread and inset.":
		return m.Label("editor.studio.diagnosticNonzeroBlurIsUnsupportedUseOffset", "Nonzero blur is unsupported. Use offset, spread and inset.")
	case "No native processor implementation.":
		return m.Label("editor.studio.diagnosticNoNativeProcessorImplementation", "No native processor implementation.")
	case "Use longhands for frames. Shorthand accepts only none or initial.":
		return m.Label("editor.studio.diagnosticUseLonghandsForFramesShorthandAccepts", "Use longhands for frames. Shorthand accepts only none or initial.")
	case "measured text exceeds its containing box":
		return m.Label("editor.studio.diagnosticMeasuredTextExceedsItsContainingBox", "measured text exceeds its containing box")
	case "interactive control has no text or label":
		return m.Label("editor.studio.diagnosticInteractiveControlHasNoTextOr", "interactive control has no text or label")
	case "control was not reached by Tab":
		return m.Label("editor.studio.diagnosticControlWasNotReachedByTab", "control was not reached by Tab")
	case "control has no visible box in the viewport":
		return m.Label("editor.studio.diagnosticControlHasNoVisibleBoxIn", "control has no visible box in the viewport")
	case "expected path to be absent":
		return m.Label("editor.studio.diagnosticExpectedPathToBeAbsent", "expected path to be absent")
	case "missing rendered path":
		return m.Label("editor.studio.diagnosticMissingRenderedPath", "missing rendered path")
	case "missing performance samples":
		return m.Label("editor.studio.diagnosticMissingPerformanceSamples", "missing performance samples")
	case "missing rendered bounds":
		return m.Label("editor.studio.diagnosticMissingRenderedBounds", "missing rendered bounds")
	case "expected a nontransparent box intersecting the viewport":
		return m.Label("editor.studio.diagnosticExpectedANontransparentBoxIntersectingThe", "expected a nontransparent box intersecting the viewport")
	case "center is outside the viewport or rejected by the element's native hit test":
		return m.Label("editor.studio.diagnosticCenterIsOutsideTheViewportOr", "center is outside the viewport or rejected by the element's native hit test")
	case "not reached by Tab":
		return m.Label("editor.studio.diagnosticNotReachedByTab", "not reached by Tab")
	case "expected a nonempty active box":
		return m.Label("editor.studio.diagnosticExpectedANonemptyActiveBox", "expected a nonempty active box")
	case "unknown requirement":
		return m.Label("editor.studio.diagnosticUnknownRequirement", "unknown requirement")
	case "expected a scenario name of 1–128 bytes on a single line":
		return m.Label("editor.studio.diagnosticExpectedAScenarioNameOf1", "expected a scenario name of 1–128 bytes on a single line")
	case "safe insets must be nonnegative and leave space inside the viewport":
		return m.Label("editor.studio.diagnosticSafeInsetsMustBeNonnegativeAnd", "safe insets must be nonnegative and leave space inside the viewport")
	case "expected normalized image tolerance in 0..1":
		return m.Label("editor.studio.diagnosticExpectedNormalizedImageToleranceIn0", "expected normalized image tolerance in 0..1")
	case "at most 128 requirements per scenario":
		return m.Label("editor.studio.diagnosticAtMost128RequirementsPerScenario", "at most 128 requirements per scenario")
	case "at most one HUD requirement per scenario":
		return m.Label("editor.studio.diagnosticAtMostOneHudRequirementPer", "at most one HUD requirement per scenario")
	case "choose recorded inputs or steps":
		return m.Label("editor.studio.diagnosticChooseRecordedInputsOrSteps", "choose recorded inputs or steps")
	case "requirement field too long":
		return m.Label("editor.studio.diagnosticRequirementFieldTooLong", "requirement field too long")
	case "expected a rendered path":
		return m.Label("editor.studio.diagnosticExpectedARenderedPath", "expected a rendered path")
	case "invalid minimum or maximum":
		return m.Label("editor.studio.diagnosticInvalidMinimumOrMaximum", "invalid minimum or maximum")
	case "hud minimum contrast must be in 1..21":
		return m.Label("editor.studio.diagnosticHudMinimumContrastMustBeIn", "hud minimum contrast must be in 1..21")
	case "safe minimum cannot be negative":
		return m.Label("editor.studio.diagnosticSafeMinimumCannotBeNegative", "safe minimum cannot be negative")
	case "expected a second distinct rendered path":
		return m.Label("editor.studio.diagnosticExpectedASecondDistinctRenderedPath", "expected a second distinct rendered path")
	case "action requires a handler name in value":
		return m.Label("editor.studio.diagnosticActionRequiresAHandlerNameIn", "action requires a handler name in value")
	case "style requires property and value":
		return m.Label("editor.studio.diagnosticStyleRequiresPropertyAndValue", "style requires property and value")
	case "metric requires bounds, scroll or textarea line metrics and min or max":
		return m.Label("editor.studio.diagnosticMetricRequiresBoundsScrollOrTextarea", "metric requires bounds, scroll or textarea line metrics and min or max")
	case "performance requires updateMs/renderMs/frameMs/peakMs/allocBytes and nonnegative max":
		return m.Label("editor.studio.diagnosticPerformanceRequiresUpdatemsRendermsFramemsPeakms", "performance requires updateMs/renderMs/frameMs/peakMs/allocBytes and nonnegative max")
	case "invalid scenario worker response":
		return m.Label("editor.studio.diagnosticInvalidScenarioWorkerResponse", "invalid scenario worker response")
	case "incomplete scenario capture":
		return m.Label("editor.studio.diagnosticIncompleteScenarioCapture", "incomplete scenario capture")
	case "incomplete HUD evidence":
		return m.Label("editor.studio.diagnosticIncompleteHudEvidence", "incomplete HUD evidence")
	case "provide at least one enum option":
		return m.Label("editor.studio.diagnosticProvideAtLeastOneEnumOption", "provide at least one enum option")
	case "expected a single <kui version=\"1\"> document":
		return m.Label("editor.studio.diagnosticExpectedASingleKuiVersion1", "expected a single <kui version=\"1\"> document")
	case "<body> must be the last child of <kui>":
		return m.Label("editor.studio.diagnosticBodyMustBeTheLastChild", "<body> must be the last child of <kui>")
	case "missing <body>":
		return m.Label("editor.studio.diagnosticMissingBody", "missing <body>")
	case "use either inline CSS or src":
		return m.Label("editor.studio.diagnosticUseEitherInlineCssOrSrc", "use either inline CSS or src")
	case "unknown declaration":
		return m.Label("editor.studio.diagnosticUnknownDeclaration", "unknown declaration")
	case "nested body":
		return m.Label("editor.studio.diagnosticNestedBody", "nested body")
	case "only fragment links are supported":
		return m.Label("editor.studio.diagnosticOnlyFragmentLinksAreSupported", "only fragment links are supported")
	case "slot assignment must be a direct child of use":
		return m.Label("editor.studio.diagnosticSlotAssignmentMustBeADirect", "slot assignment must be a direct child of use")
	case "invalid static CSS":
		return m.Label("editor.studio.diagnosticInvalidStaticCss", "invalid static CSS")
	case "CSS nesting limit exceeded":
		return m.Label("editor.studio.diagnosticCssNestingLimitExceeded", "CSS nesting limit exceeded")
	case "expected one static project ID in url()":
		return m.Label("editor.studio.diagnosticExpectedOneStaticProjectIdIn", "expected one static project ID in url()")
	case "CSS url() requires a project texture ID":
		return m.Label("editor.studio.diagnosticCssUrlRequiresAProjectTexture", "CSS url() requires a project texture ID")
	case "template directives unavailable in KUI":
		return m.Label("editor.studio.diagnosticTemplateDirectivesUnavailableInKui", "template directives unavailable in KUI")
	case "KUI dependency limit exceeded":
		return m.Label("editor.studio.diagnosticKuiDependencyLimitExceeded", "KUI dependency limit exceeded")
	case "expanded KUI size, node or depth limit exceeded":
		return m.Label("editor.studio.diagnosticExpandedKuiSizeNodeOrDepth", "expanded KUI size, node or depth limit exceeded")
	case "KUI expansion limit exceeded":
		return m.Label("editor.studio.diagnosticKuiExpansionLimitExceeded", "KUI expansion limit exceeded")
	case "expected project texture ID":
		return m.Label("editor.studio.diagnosticExpectedProjectTextureId", "expected project texture ID")
	case "expanded KUI size limit exceeded":
		return m.Label("editor.studio.diagnosticExpandedKuiSizeLimitExceeded", "expanded KUI size limit exceeded")
	case "bind requires an unconditional control outside repeats, slots and component uses":
		return m.Label("editor.studio.diagnosticBindRequiresAnUnconditionalControlOutside", "bind requires an unconditional control outside repeats, slots and component uses")
	case "a bound label must contain only text":
		return m.Label("editor.studio.diagnosticABoundLabelMustContainOnly", "a bound label must contain only text")
	case "bound inputs require a static type":
		return m.Label("editor.studio.diagnosticBoundInputsRequireAStaticType", "bound inputs require a static type")
	case "KUI data limit exceeded":
		return m.Label("editor.studio.diagnosticKuiDataLimitExceeded", "KUI data limit exceeded")
	case "expanded text exceeds KUI size limit":
		return m.Label("editor.studio.diagnosticExpandedTextExceedsKuiSizeLimit", "expanded text exceeds KUI size limit")
	case "escape at end of input":
		return m.Label("editor.studio.diagnosticEscapeAtEndOfInput", "escape at end of input")
	case "unterminated string":
		return m.Label("editor.studio.diagnosticUnterminatedString", "unterminated string")
	case "newline in string":
		return m.Label("editor.studio.diagnosticNewlineInString", "newline in string")
	case "unterminated URL":
		return m.Label("editor.studio.diagnosticUnterminatedUrl", "unterminated URL")
	case "invalid URL":
		return m.Label("editor.studio.diagnosticInvalidUrl", "invalid URL")
	case "unterminated comment":
		return m.Label("editor.studio.diagnosticUnterminatedComment", "unterminated comment")
	case "invalid escape":
		return m.Label("editor.studio.diagnosticInvalidEscape", "invalid escape")
	case "unclosed block or function":
		return m.Label("editor.studio.diagnosticUnclosedBlockOrFunction", "unclosed block or function")
	case "unmatched closing delimiter":
		return m.Label("editor.studio.diagnosticUnmatchedClosingDelimiter", "unmatched closing delimiter")
	case "expected rule block":
		return m.Label("editor.studio.diagnosticExpectedRuleBlock", "expected rule block")
	case "expected declaration or nested rule":
		return m.Label("editor.studio.diagnosticExpectedDeclarationOrNestedRule", "expected declaration or nested rule")
	case "expected an open component":
		return m.Label("editor.studio.diagnosticExpectedAnOpenComponent", "expected an open component")
	case "component is outside this screen":
		return m.Label("editor.studio.diagnosticComponentIsOutsideThisScreen", "component is outside this screen")
	case "save the component before returning":
		return m.Label("editor.studio.diagnosticSaveTheComponentBeforeReturning", "save the component before returning")
	case "UI Studio requires a project":
		return m.Label("editor.studio.diagnosticUiStudioRequiresAProject", "UI Studio requires a project")
	case "UI draft belongs to another project session":
		return m.Label("editor.studio.diagnosticUiDraftBelongsToAnotherProject", "UI draft belongs to another project session")
	case "UI texture inputs exceed 256 MiB":
		return m.Label("editor.studio.diagnosticUiTextureInputsExceed256Mib", "UI texture inputs exceed 256 MiB")
	case "UI source exists, open it instead":
		return m.Label("editor.studio.diagnosticUiSourceExistsOpenItInstead", "UI source exists, open it instead")
	case "UI source changed on disk, reopen it":
		return m.Label("editor.studio.diagnosticUiSourceChangedOnDiskReopen", "UI source changed on disk, reopen it")
	case "supply a key or a selector and optional maxWidth in 1..4096":
		return m.Label("editor.studio.diagnosticSupplyAKeyOrASelector", "supply a key or a selector and optional maxWidth in 1..4096")
	case "unknown UI state":
		return m.Label("editor.studio.diagnosticUnknownUiState", "unknown UI state")
	case "use a frame offset selector when editing keyframes":
		return m.Label("editor.studio.diagnosticUseAFrameOffsetSelectorWhen", "use a frame offset selector when editing keyframes")
	case "invalid UI selector":
		return m.Label("editor.studio.diagnosticInvalidUiSelector", "invalid UI selector")
	case "keyframe requires a timeline name and a selector of from, to or 0%..100%":
		return m.Label("editor.studio.diagnosticKeyframeRequiresATimelineNameAnd", "keyframe requires a timeline name and a selector of from, to or 0%..100%")
	case "expected one CSS selector":
		return m.Label("editor.studio.diagnosticExpectedOneCssSelector", "expected one CSS selector")
	case "UI revision changed, inspect the current draft before editing":
		return m.Label("editor.studio.diagnosticUiRevisionChangedInspectTheCurrent", "UI revision changed, inspect the current draft before editing")
	case "expected 1 to 128 UI edits":
		return m.Label("editor.studio.diagnosticExpected1To128UiEdits", "expected 1 to 128 UI edits")
	case "UI transaction exceeds 128 edits after expanding layer operations":
		return m.Label("editor.studio.diagnosticUiTransactionExceeds128EditsAfter", "UI transaction exceeds 128 edits after expanding layer operations")
	case "no more UI history in this direction":
		return m.Label("editor.studio.diagnosticNoMoreUiHistoryInThis", "no more UI history in this direction")
	case "cannot remove the root":
		return m.Label("editor.studio.diagnosticCannotRemoveTheRoot", "cannot remove the root")
	case "text requires a leaf element":
		return m.Label("editor.studio.diagnosticTextRequiresALeafElement", "text requires a leaf element")
	case "use source editing to preserve embedded comments":
		return m.Label("editor.studio.diagnosticUseSourceEditingToPreserveEmbedded", "use source editing to preserve embedded comments")
	case "cannot move a node into itself or a descendant":
		return m.Label("editor.studio.diagnosticCannotMoveANodeIntoItself", "cannot move a node into itself or a descendant")
	case "expected a lowercase, non-key UI attribute":
		return m.Label("editor.studio.diagnosticExpectedALowercaseNonKeyUi", "expected a lowercase, non-key UI attribute")
	case "expected 1 to 128 layer keys":
		return m.Label("editor.studio.diagnosticExpected1To128LayerKeys", "expected 1 to 128 layer keys")
	case "select layers below the screen root":
		return m.Label("editor.studio.diagnosticSelectLayersBelowTheScreenRoot", "select layers below the screen root")
	case "select adjacent layers to group":
		return m.Label("editor.studio.diagnosticSelectAdjacentLayersToGroup", "select adjacent layers to group")
	case "grouping requires siblings":
		return m.Label("editor.studio.diagnosticGroupingRequiresSiblings", "grouping requires siblings")
	case "UI variation base changed, refresh the proposal":
		return m.Label("editor.studio.diagnosticUiVariationBaseChangedRefreshThe", "UI variation base changed, refresh the proposal")
	case "expected at most 128 UI protections":
		return m.Label("editor.studio.diagnosticExpectedAtMost128UiProtections", "expected at most 128 UI protections")
	case "UI style nesting exceeds review limit":
		return m.Label("editor.studio.diagnosticUiStyleNestingExceedsReviewLimit", "UI style nesting exceeds review limit")
	case "UI style addresses exceed 2 MiB review limit":
		return m.Label("editor.studio.diagnosticUiStyleAddressesExceed2Mib", "UI style addresses exceed 2 MiB review limit")
	case "select 1 to 128 UI changes":
		return m.Label("editor.studio.diagnosticSelect1To128UiChanges", "select 1 to 128 UI changes")
	case "selection conflicts with the draft or requires related changes":
		return m.Label("editor.studio.diagnosticSelectionConflictsWithTheDraftOr", "selection conflicts with the draft or requires related changes")
	}
	if depth >= 8 {
		return text
	}
	for _, rule := range diagnosticRules() {
		if !strings.HasPrefix(text, rule.prefix) {
			continue
		}
		parts := rule.rx.FindStringSubmatch(text)
		if parts == nil {
			continue
		}
		args := make(localization.Args, len(parts)-1)
		for i, name := range rule.rx.SubexpNames()[1:] {
			value := parts[i+1]
			if name == "detail" {
				value = renderStudioDiagnostic(m, value, depth+1)
			}
			args[name] = value
		}
		return rule.render(m, args)
	}
	// Nested source paths are identifiers. Keep them and translate only the cause.
	if prefix, detail, ok := strings.Cut(text, ": "); ok {
		if localized := renderStudioDiagnostic(m, detail, depth+1); localized != detail {
			return prefix + ": " + localized
		}
	}
	return text
}

type diagnosticRule struct {
	prefix string
	rx     *regexp.Regexp
	render func(*localization.Messages, localization.Args) string
}

var diagnosticRules = sync.OnceValue(func() []diagnosticRule {
	return []diagnosticRule{
		{"Screen saved. Retry Save to retain scenarios. ", regexp.MustCompile("^Screen saved\\. Retry Save to retain scenarios\\. (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticScreenSavedRetrySaveToRetain", "Screen saved. Retry Save to retain scenarios. {detail}", args)
		}},
		{"Cannot save. ", regexp.MustCompile("^Cannot save\\. (?P<path>.+?) requires a compatible component\\. (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticCannotSavePathRequiresACompatible", "Cannot save. {path} requires a compatible component. {detail}", args)
		}},
		{"Width ", regexp.MustCompile("^Width (?P<width>[0-9]+)\\. (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticWidthWidthDetail", "Width {width}. {detail}", args)
		}},
		{"requirement ", regexp.MustCompile("^requirement (?P<index>[0-9]+): (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticRequirementIndexDetail", "requirement {index}: {detail}", args)
		}},
		{"<", regexp.MustCompile("^<(?P<tag>.+?)> at byte (?P<offset>[0-9]+): (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticTagAtByteOffsetDetail", "<{tag}> at byte {offset}: {detail}", args)
		}},
		{"enum ", regexp.MustCompile("^enum (?P<name>.+?): (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticEnumNameDetail", "enum {name}: {detail}", args)
		}},
		{"key ", regexp.MustCompile("^key (?P<name>.+?): (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticKeyNameDetail", "key {name}: {detail}", args)
		}},
		{"CSS at byte ", regexp.MustCompile("^CSS at byte (?P<offset>[0-9]+): (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticCssAtByteOffsetDetail", "CSS at byte {offset}: {detail}", args)
		}},
		{"instance ", regexp.MustCompile("^instance (?P<name>.+?): (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInstanceNameDetail", "instance {name}: {detail}", args)
		}},
		{"resolve ", regexp.MustCompile("^resolve (?P<name>.+?): (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticResolveNameDetail", "resolve {name}: {detail}", args)
		}},
		{"stylesheet ", regexp.MustCompile("^stylesheet (?P<name>.+?): (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticStylesheetNameDetail", "stylesheet {name}: {detail}", args)
		}},
		{"component ", regexp.MustCompile("^component (?P<name>.+?): (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticComponentNameDetail", "component {name}: {detail}", args)
		}},
		{"text at byte ", regexp.MustCompile("^text at byte (?P<offset>[0-9]+): (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticTextAtByteOffsetDetail", "text at byte {offset}: {detail}", args)
		}},
		{"binding ", regexp.MustCompile("^binding (?P<field>.+?) on (?P<key>.+?): (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticBindingFieldOnKeyDetail", "binding {field} on {key}: {detail}", args)
		}},
		{"KUI input: ", regexp.MustCompile("^KUI input: (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticKuiInputDetail", "KUI input: {detail}", args)
		}},
		{"edit ", regexp.MustCompile("^edit (?P<index>[0-9]+) \\((?P<op>.+?)\\): (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticEditIndexOpDetail", "edit {index} ({op}): {detail}", args)
		}},
		{"invalid CSS block ", regexp.MustCompile("^invalid CSS block (?P<selector>.+?): (?P<detail>.+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidCssBlockSelectorDetail", "invalid CSS block {selector}: {detail}", args)
		}},
		{"add a ", regexp.MustCompile("^add a (?P<type>.+?) field named (?P<name>.+?) in Data first$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticAddATypeFieldNamedName", "add a {type} field named {name} in Data first", args)
		}},
		{"target ", regexp.MustCompile("^target (?P<w>.+?) × (?P<h>.+?) is smaller than 24 × 24 logical pixels$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticTargetWHIsSmallerThan", "target {w} × {h} is smaller than 24 × 24 logical pixels", args)
		}},
		{"expected action ", regexp.MustCompile("^expected action (?P<name>.+?) was not dispatched$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticExpectedActionNameWasNotDispatched", "expected action {name} was not dispatched", args)
		}},
		{"expected focus here, actual ", regexp.MustCompile("^expected focus here, actual (?P<path>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticExpectedFocusHereActualPath", "expected focus here, actual {path}", args)
		}},
		{"missing rendered property ", regexp.MustCompile("^missing rendered property (?P<property>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticMissingRenderedPropertyProperty", "missing rendered property {property}", args)
		}},
		{"expected ", regexp.MustCompile("^expected (?P<property>.+?) (?P<expected>.+?), actual (?P<actual>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticExpectedPropertyExpectedActualActual", "expected {property} {expected}, actual {actual}", args)
		}},
		{"missing metric ", regexp.MustCompile("^missing metric (?P<property>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticMissingMetricProperty", "missing metric {property}", args)
		}},
		{"missing or empty second box ", regexp.MustCompile("^missing or empty second box (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticMissingOrEmptySecondBoxName", "missing or empty second box {name}", args)
		}},
		{"overlaps ", regexp.MustCompile("^overlaps (?P<name>.+?) by (?P<x>.+?) × (?P<y>.+?) px$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticOverlapsNameByXYPx", "overlaps {name} by {x} × {y} px", args)
		}},
		{"nearest edge ", regexp.MustCompile("^nearest edge (?P<distance>.+?) px, required at least (?P<min>.+?) px$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticNearestEdgeDistancePxRequiredAt", "nearest edge {distance} px, required at least {min} px", args)
		}},
		{"image RMS ", regexp.MustCompile("^image RMS (?P<rms>.+?) exceeds (?P<tolerance>.+?) \\((?P<pixels>[0-9]+) pixels changed\\)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticImageRmsRmsExceedsTolerancePixels", "image RMS {rms} exceeds {tolerance} ({pixels} pixels changed)", args)
		}},
		{"recording exceeds ", regexp.MustCompile("^recording exceeds (?P<count>[0-9]+) frames$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticRecordingExceedsCountFrames", "recording exceeds {count} frames", args)
		}},
		{"invalid position, scroll or delta on frame ", regexp.MustCompile("^invalid position, scroll or delta on frame (?P<index>[0-9]+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidPositionScrollOrDeltaOn", "invalid position, scroll or delta on frame {index}", args)
		}},
		{"invalid navigation on frame ", regexp.MustCompile("^invalid navigation on frame (?P<index>[0-9]+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidNavigationOnFrameIndex", "invalid navigation on frame {index}", args)
		}},
		{"too many key events on frame ", regexp.MustCompile("^too many key events on frame (?P<index>[0-9]+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticTooManyKeyEventsOnFrame", "too many key events on frame {index}", args)
		}},
		{"invalid key or unsupported Ctrl/Meta on frame ", regexp.MustCompile("^invalid key or unsupported Ctrl/Meta on frame (?P<index>[0-9]+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidKeyOrUnsupportedCtrlMeta", "invalid key or unsupported Ctrl/Meta on frame {index}", args)
		}},
		{"unknown requirement kind ", regexp.MustCompile("^unknown requirement kind (?P<kind>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnknownRequirementKindKind", "unknown requirement kind {kind}", args)
		}},
		{"unexpected fields for ", regexp.MustCompile("^unexpected fields for (?P<kind>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnexpectedFieldsForKind", "unexpected fields for {kind}", args)
		}},
		{"enum option ", regexp.MustCompile("^enum option (?P<index>[0-9]+) is empty$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticEnumOptionIndexIsEmpty", "enum option {index} is empty", args)
		}},
		{"duplicate enum option ", regexp.MustCompile("^duplicate enum option (?P<value>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticDuplicateEnumOptionValue", "duplicate enum option {value}", args)
		}},
		{"expected UTF-8 KUI source up to ", regexp.MustCompile("^expected UTF-8 KUI source up to (?P<limit>[0-9]+) bytes without NUL$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticExpectedUtf8KuiSourceUp", "expected UTF-8 KUI source up to {limit} bytes without NUL", args)
		}},
		{"incomplete KUI at byte ", regexp.MustCompile("^incomplete KUI at byte (?P<offset>[0-9]+), expected </(?P<tag>.+?)>$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticIncompleteKuiAtByteOffsetExpected", "incomplete KUI at byte {offset}, expected </{tag}>", args)
		}},
		{"unexpected text at byte ", regexp.MustCompile("^unexpected text at byte (?P<offset>[0-9]+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnexpectedTextAtByteOffset", "unexpected text at byte {offset}", args)
		}},
		{"KUI node or depth limit exceeded at byte ", regexp.MustCompile("^KUI node or depth limit exceeded at byte (?P<offset>[0-9]+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticKuiNodeOrDepthLimitExceeded", "KUI node or depth limit exceeded at byte {offset}", args)
		}},
		{"invalid or duplicate attribute at byte ", regexp.MustCompile("^invalid or duplicate attribute at byte (?P<offset>[0-9]+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidOrDuplicateAttributeAtByte", "invalid or duplicate attribute at byte {offset}", args)
		}},
		{"invalid or duplicate attribute ", regexp.MustCompile("^invalid or duplicate attribute (?P<name>.+?) at byte (?P<offset>[0-9]+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidOrDuplicateAttributeNameAt", "invalid or duplicate attribute {name} at byte {offset}", args)
		}},
		{"unexpected </", regexp.MustCompile("^unexpected </(?P<tag>.+?)> at byte (?P<offset>[0-9]+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnexpectedTagAtByteOffset", "unexpected </{tag}> at byte {offset}", args)
		}},
		{"unexpected token at byte ", regexp.MustCompile("^unexpected token at byte (?P<offset>[0-9]+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnexpectedTokenAtByteOffset", "unexpected token at byte {offset}", args)
		}},
		{"expected a ", regexp.MustCompile("^expected a (?P<kind>.+?) project content ID$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticExpectedAKindProjectContentId", "expected a {kind} project content ID", args)
		}},
		{"inconsistent asset type for ", regexp.MustCompile("^inconsistent asset type for (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInconsistentAssetTypeForName", "inconsistent asset type for {name}", args)
		}},
		{"invalid property ", regexp.MustCompile("^invalid property (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidPropertyName", "invalid property {name}", args)
		}},
		{"duplicate property ", regexp.MustCompile("^duplicate property (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticDuplicatePropertyName", "duplicate property {name}", args)
		}},
		{"unexpected attribute ", regexp.MustCompile("^unexpected attribute (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnexpectedAttributeName", "unexpected attribute {name}", args)
		}},
		{"unknown type ", regexp.MustCompile("^unknown type (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnknownTypeName", "unknown type {name}", args)
		}},
		{"invalid or duplicate Go action ", regexp.MustCompile("^invalid or duplicate Go action (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidOrDuplicateGoActionName", "invalid or duplicate Go action {name}", args)
		}},
		{"invalid or duplicate key ", regexp.MustCompile("^invalid or duplicate key (?P<name>.+?) at byte (?P<offset>[0-9]+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidOrDuplicateKeyNameAt", "invalid or duplicate key {name} at byte {offset}", args)
		}},
		{"body cannot have ", regexp.MustCompile("^body cannot have (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticBodyCannotHaveName", "body cannot have {name}", args)
		}},
		{"invalid or duplicate slot ", regexp.MustCompile("^invalid or duplicate slot (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidOrDuplicateSlotName", "invalid or duplicate slot {name}", args)
		}},
		{"missing image source on ", regexp.MustCompile("^missing image source on (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticMissingImageSourceOnName", "missing image source on {name}", args)
		}},
		{"unsupported tag <", regexp.MustCompile("^unsupported tag <(?P<tag>.+?)> at byte (?P<offset>[0-9]+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnsupportedTagTagAtByteOffset", "unsupported tag <{tag}> at byte {offset}", args)
		}},
		{"expected repeat and by fields on ", regexp.MustCompile("^expected repeat and by fields on (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticExpectedRepeatAndByFieldsOn", "expected repeat and by fields on {name}", args)
		}},
		{"invalid if field ", regexp.MustCompile("^invalid if field (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidIfFieldName", "invalid if field {name}", args)
		}},
		{"reserved attribute ", regexp.MustCompile("^reserved attribute (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticReservedAttributeName", "reserved attribute {name}", args)
		}},
		{"expected image content ID on ", regexp.MustCompile("^expected image content ID on (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticExpectedImageContentIdOnName", "expected image content ID on {name}", args)
		}},
		{"invalid event or undeclared action ", regexp.MustCompile("^invalid event or undeclared action (?P<event>.+?)=(?P<value>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidEventOrUndeclaredActionEvent", "invalid event or undeclared action {event}={value}", args)
		}},
		{"missing CSS value for ", regexp.MustCompile("^missing CSS value for (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticMissingCssValueForName", "missing CSS value for {name}", args)
		}},
		{"external resource directive @", regexp.MustCompile("^external resource directive @(?P<name>.+?) is unavailable$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticExternalResourceDirectiveNameIsUnavailable", "external resource directive @{name} is unavailable", args)
		}},
		{"no rendered component at ", regexp.MustCompile("^no rendered component at (?P<path>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticNoRenderedComponentAtPath", "no rendered component at {path}", args)
		}},
		{"expanded KUI exceeds ", regexp.MustCompile("^expanded KUI exceeds (?P<limit>[0-9]+) bytes$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticExpandedKuiExceedsLimitBytes", "expanded KUI exceeds {limit} bytes", args)
		}},
		{"inconsistent dependency type for ", regexp.MustCompile("^inconsistent dependency type for (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInconsistentDependencyTypeForName", "inconsistent dependency type for {name}", args)
		}},
		{"component cycle at ", regexp.MustCompile("^component cycle at (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticComponentCycleAtName", "component cycle at {name}", args)
		}},
		{"resolver required for ", regexp.MustCompile("^resolver required for (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticResolverRequiredForName", "resolver required for {name}", args)
		}},
		{"KUI dependency size or encoding error for ", regexp.MustCompile("^KUI dependency size or encoding error for (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticKuiDependencySizeOrEncodingError", "KUI dependency size or encoding error for {name}", args)
		}},
		{"repeat ", regexp.MustCompile("^repeat (?P<name>.+?) requires a list$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticRepeatNameRequiresAList", "repeat {name} requires a list", args)
		}},
		{"repeat ", regexp.MustCompile("^repeat (?P<name>.+?) requires object items$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticRepeatNameRequiresObjectItems", "repeat {name} requires object items", args)
		}},
		{"repeat ", regexp.MustCompile("^repeat (?P<name>.+?) requires string or numeric keys$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticRepeatNameRequiresStringOrNumeric", "repeat {name} requires string or numeric keys", args)
		}},
		{"empty or duplicate item key ", regexp.MustCompile("^empty or duplicate item key (?P<key>.+?) in (?P<list>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticEmptyOrDuplicateItemKeyKey", "empty or duplicate item key {key} in {list}", args)
		}},
		{"empty or duplicate HTML ID ", regexp.MustCompile("^empty or duplicate HTML ID (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticEmptyOrDuplicateHtmlIdName", "empty or duplicate HTML ID {name}", args)
		}},
		{"invalid Go binding ", regexp.MustCompile("^invalid Go binding (?P<name>.+?), start with a letter and use only letters, numbers or underscores$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidGoBindingNameStartWith", "invalid Go binding {name}, start with a letter and use only letters, numbers or underscores", args)
		}},
		{"duplicate binding ", regexp.MustCompile("^duplicate binding (?P<field>.+?) on keys (?P<first>.+?) and (?P<second>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticDuplicateBindingFieldOnKeysFirst", "duplicate binding {field} on keys {first} and {second}", args)
		}},
		{"unsupported bound element <", regexp.MustCompile("^unsupported bound element <(?P<tag>.+?)>$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnsupportedBoundElementTag", "unsupported bound element <{tag}>", args)
		}},
		{"property ", regexp.MustCompile("^property (?P<name>.+?) requires (?P<type>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticPropertyNameRequiresType", "property {name} requires {type}", args)
		}},
		{"missing property ", regexp.MustCompile("^missing property (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticMissingPropertyName", "missing property {name}", args)
		}},
		{"missing field ", regexp.MustCompile("^missing field (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticMissingFieldName", "missing field {name}", args)
		}},
		{"binding expected scalar, got ", regexp.MustCompile("^binding expected scalar, got (?P<type>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticBindingExpectedScalarGotType", "binding expected scalar, got {type}", args)
		}},
		{"reserved component property ", regexp.MustCompile("^reserved component property (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticReservedComponentPropertyName", "reserved component property {name}", args)
		}},
		{"unknown component property ", regexp.MustCompile("^unknown component property (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnknownComponentPropertyName", "unknown component property {name}", args)
		}},
		{"unknown slot ", regexp.MustCompile("^unknown slot (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnknownSlotName", "unknown slot {name}", args)
		}},
		{"invalid ", regexp.MustCompile("^invalid (?P<kind>.+?) dependency (?P<id>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidKindDependencyId", "invalid {kind} dependency {id}", args)
		}},
		{"UI dependency ", regexp.MustCompile("^UI dependency (?P<id>.+?) is not in this revision$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUiDependencyIdIsNotIn", "UI dependency {id} is not in this revision", args)
		}},
		{"expected a ", regexp.MustCompile("^expected a (?P<ext>.+?) source under Content/$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticExpectedAExtSourceUnderContent", "expected a {ext} source under Content/", args)
		}},
		{"missing UI source ", regexp.MustCompile("^missing UI source (?P<id>.+?) \\((?P<ext>.+?)\\)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticMissingUiSourceIdExt", "missing UI source {id} ({ext})", args)
		}},
		{"UI asset ", regexp.MustCompile("^UI asset (?P<path>.+?) was moved or reindexed, reopen it$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUiAssetPathWasMovedOr", "UI asset {path} was moved or reindexed, reopen it", args)
		}},
		{"UI dependency ", regexp.MustCompile("^UI dependency (?P<path>.+?) changed, reopen the document$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUiDependencyPathChangedReopenThe", "UI dependency {path} changed, reopen the document", args)
		}},
		{"expected a project texture ID, got ", regexp.MustCompile("^expected a project texture ID, got (?P<id>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticExpectedAProjectTextureIdGot", "expected a project texture ID, got {id}", args)
		}},
		{"UI texture ", regexp.MustCompile("^UI texture (?P<path>.+?) changed, reopen the document$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUiTexturePathChangedReopenThe", "UI texture {path} changed, reopen the document", args)
		}},
		{"multiple declarations of ", regexp.MustCompile("^multiple declarations of (?P<name>.+?), edit in source$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticMultipleDeclarationsOfNameEditIn", "multiple declarations of {name}, edit in source", args)
		}},
		{"no local ", regexp.MustCompile("^no local (?P<name>.+?) to reset$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticNoLocalNameToReset", "no local {name} to reset", args)
		}},
		{"unknown UI key ", regexp.MustCompile("^unknown UI key (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnknownUiKeyName", "unknown UI key {name}", args)
		}},
		{"no conditional ", regexp.MustCompile("^no conditional (?P<name>.+?) to reset$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticNoConditionalNameToReset", "no conditional {name} to reset", args)
		}},
		{"inline ", regexp.MustCompile("^inline (?P<name>.+?) is protected by !important, edit in source$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInlineNameIsProtectedByImportant", "inline {name} is protected by !important, edit in source", args)
		}},
		{"no local ", regexp.MustCompile("^no local (?P<name>.+?) override$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticNoLocalNameOverride", "no local {name} override", args)
		}},
		{"ambiguous UI selector ", regexp.MustCompile("^ambiguous UI selector (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticAmbiguousUiSelectorName", "ambiguous UI selector {name}", args)
		}},
		{"no local rule matching ", regexp.MustCompile("^no local rule matching (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticNoLocalRuleMatchingName", "no local rule matching {name}", args)
		}},
		{"ambiguous timeline ", regexp.MustCompile("^ambiguous timeline (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticAmbiguousTimelineName", "ambiguous timeline {name}", args)
		}},
		{"invalid UI parent ", regexp.MustCompile("^invalid UI parent (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidUiParentName", "invalid UI parent {name}", args)
		}},
		{"unknown UI edit ", regexp.MustCompile("^unknown UI edit (?P<op>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnknownUiEditOp", "unknown UI edit {op}", args)
		}},
		{"<", regexp.MustCompile("^<(?P<tag>.+?)> cannot have content$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticTagCannotHaveContent", "<{tag}> cannot have content", args)
		}},
		{"attribute ", regexp.MustCompile("^attribute (?P<name>.+?) not found$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticAttributeNameNotFound", "attribute {name} not found", args)
		}},
		{"expected a single CSS declaration for ", regexp.MustCompile("^expected a single CSS declaration for (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticExpectedASingleCssDeclarationFor", "expected a single CSS declaration for {name}", args)
		}},
		{"unknown or repeated layer key ", regexp.MustCompile("^unknown or repeated layer key (?P<key>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnknownOrRepeatedLayerKeyKey", "unknown or repeated layer key {key}", args)
		}},
		{"unknown group layout ", regexp.MustCompile("^unknown group layout (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticUnknownGroupLayoutName", "unknown group layout {name}", args)
		}},
		{"invalid protected CSS property ", regexp.MustCompile("^invalid protected CSS property (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidProtectedCssPropertyName", "invalid protected CSS property {name}", args)
		}},
		{"invalid or duplicate UI protection ", regexp.MustCompile("^invalid or duplicate UI protection (?P<item>.+?); choose a key or a selector$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidOrDuplicateUiProtectionItem", "invalid or duplicate UI protection {item}; choose a key or a selector", args)
		}},
		{"missing protected UI key ", regexp.MustCompile("^missing protected UI key (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticMissingProtectedUiKeyName", "missing protected UI key {name}", args)
		}},
		{"missing protected UI rule ", regexp.MustCompile("^missing protected UI rule (?P<rule>.+?) property (?P<name>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticMissingProtectedUiRuleRuleProperty", "missing protected UI rule {rule} property {name}", args)
		}},
		{"protected UI target ", regexp.MustCompile("^protected UI target (?P<name>.+?) changed$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticProtectedUiTargetNameChanged", "protected UI target {name} changed", args)
		}},
		{"invalid or repeated UI change number ", regexp.MustCompile("^invalid or repeated UI change number (?P<index>[0-9]+)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticInvalidOrRepeatedUiChangeNumber", "invalid or repeated UI change number {index}", args)
		}},
		{"change ", regexp.MustCompile("^change (?P<index>[0-9]+) requires the complete structural edit$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticChangeIndexRequiresTheCompleteStructural", "change {index} requires the complete structural edit", args)
		}},
		{"change ", regexp.MustCompile("^change (?P<index>[0-9]+) needs full source acceptance$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticChangeIndexNeedsFullSourceAcceptance", "change {index} needs full source acceptance", args)
		}},
		{"change ", regexp.MustCompile("^change (?P<index>[0-9]+) \\((?P<kind>.+?)\\) needs full source acceptance$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticChangeIndexKindNeedsFullSource", "change {index} ({kind}) needs full source acceptance", args)
		}},
		{"", regexp.MustCompile("^(?P<property>.+?) (?P<value>.+?) below minimum (?P<min>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticPropertyValueBelowMinimumMin", "{property} {value} below minimum {min}", args)
		}},
		{"", regexp.MustCompile("^(?P<property>.+?) (?P<value>.+?) above maximum (?P<max>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticPropertyValueAboveMaximumMax", "{property} {value} above maximum {max}", args)
		}},
		{"", regexp.MustCompile("^(?P<name>.+?) requires a bool$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticNameRequiresABool", "{name} requires a bool", args)
		}},
		{"", regexp.MustCompile("^(?P<child>.+?) is not a child of (?P<parent>.+?)$"), func(m *localization.Messages, args localization.Args) string {
			return m.FormatLabel("editor.studio.diagnosticChildIsNotAChildOf", "{child} is not a child of {parent}", args)
		}},
	}
})
