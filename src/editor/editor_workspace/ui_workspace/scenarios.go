package ui_workspace

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/localization"
)

type scenarioState struct {
	open, review, pending bool
	suite                 automation.StudioSuite
	name                  string
	run                   *scenarioRun
	result                *scenarioResult
	replay                *automation.StudioScenario
	lastAction            string
	firstPath             string
	proposals             []automation.StudioProposal
}

func (w *UIWorkspace) initScenarios() {
	for _, id := range []string{"scReport", "scChanges"} {
		view := w.element(id).UI.ToTextArea()
		view.SetReadOnly(true)
		view.SetWrap(false)
	}
	for id, fn := range map[string]func(){
		"scToggle": func() { w.showScenarios(!w.sc.open || w.sc.review || w.shell.collapsed[1], false) },
		"scReview": func() { w.showScenarios(!w.sc.open || !w.sc.review || w.shell.collapsed[1], true) },
		"scClose":  func() { w.showScenarios(false, false) },
		"scCases":  func() { w.showScenarios(true, false) },
		"scTeam":   func() { w.showScenarios(true, true) },
		"scReload": w.reloadSuite,
		"scJump":   w.locateFinding,
	} {
		w.element(id).UI.AddEvent(ui.EventTypeClick, fn)
	}
	for id, fn := range map[string]func() error{
		"scPin": w.pinScenario, "scDelete": w.deleteScenario,
		"scRun":     func() error { return w.runScenarios("replay") },
		"scAll":     func() error { return w.runScenarios("all") },
		"scSweep":   func() error { return w.runScenarios("widths") },
		"scApprove": w.approveScenario, "scDiff": w.showDiff,
		"scVisible":  func() error { return w.keep("visible") },
		"scSeparate": func() error { return w.keep("separate") },
		"scFocus":    func() error { return w.keep("focus") },
		"scSafe":     func() error { return w.keep("safe") },
		"scA11y":     func() error { return w.keep("accessible") },
		"scReach":    func() error { return w.keep("reachable") },
		"scHit":      func() error { return w.keep("hit") },
		"scAction":   func() error { return w.keep("action") },
		"scBudget":   func() error { return w.keep("performance") },
		"scRemove":   func() error { return w.keep("remove") },
		"scProtect":  func() error { return w.protect(true) },
		"scUnlock":   func() error { return w.protect(false) },
		"scPreview":  func() error { return w.reviewProposal("preview") },
		"scAccept":   func() error { return w.reviewProposal("accept") },
		"scDiscard":  func() error { return w.reviewProposal("discard") },
	} {
		w.element(id).UI.AddEvent(ui.EventTypeClick, func() {
			if w.playing {
				w.status(w.Host.Messages.Label("editor.studio.pausePlaybackFirstF5", "Pause playback first (F5)."))
				return
			}
			if w.sc.run != nil {
				w.status(w.Host.Messages.Label("editor.studio.runningScenariosClickRenderToCancel", "Running scenarios. Click Render to cancel."))
				return
			}
			if err := fn(); err != nil {
				w.status(studioDiagnostic(w.Host.Messages, err.Error()))
			}
		})
	}
	w.element("scList").UI.AddEvent(ui.EventTypeChange, func() {
		if s, ok := w.atScenarioIndex(); ok {
			if w.sc.run != nil {
				w.refreshSuite()
				return
			}
			if w.sc.name != s.Name {
				w.clearReport()
			}
			w.selectScenario(s.Name)
		}
	})
	w.element("scOffers").UI.AddEvent(ui.EventTypeChange, func() {
		w.setInput("scIndices", "")
		w.proposalDetails()
		if w.shell.audition {
			w.render()
		}
	})
	w.element("scIndices").UI.AddEvent(ui.EventTypeChange, func() {
		if w.shell.audition {
			w.render()
		}
	})
}

func (w *UIWorkspace) resetScenarios() {
	w.sc = scenarioState{open: w.sc.open, review: w.sc.review}
	w.setInput("scName", "Normal")
	w.setInput("scSelector", "")
	w.setInput("scProperty", "")
	w.setInput("scIndices", "")
	w.label("scReview", w.Host.Messages.Label("editor.studio.review", "Review"))
	if w.sc.open {
		w.reloadSuite()
	}
}
func (w *UIWorkspace) showScenarios(open, review bool) {
	if w.shell.code {
		w.codeView(false)
		if w.shell.code {
			return
		}
	}
	w.sc.open, w.sc.review = open, review
	w.shell.collapsed[1] = false
	w.docks()
	w.activeTab("scToggle", open && !review)
	w.activeTab("scReview", open && review)
	if !open {
		if w.sc.result != nil && w.sc.result.diff {
			if err := w.showDiff(); err != nil {
				w.status(studioDiagnostic(w.Host.Messages, err.Error()))
			}
		}
		w.display("scPanel", "none")
		w.display("dsPanel", "block")
		if w.shell.audition {
			w.render()
		}
		return
	}
	w.display("dsPanel", "none")
	w.display("scPanel", "block")
	w.activeTab("scCases", !review)
	w.activeTab("scTeam", review)
	w.display("scSuite", "none")
	w.display("scCollab", "none")
	if review {
		w.display("scCollab", "block")
	} else {
		w.display("scSuite", "block")
	}
	w.element("scPanel").UIPanel.ResetScroll()
	w.reloadSuite()
	w.scenarioTarget()
}
func (w *UIWorkspace) scenarioTarget() {
	if len(w.selected) == 1 {
		w.sc.firstPath = w.canvasPath()
	} else if len(w.selected) == 0 {
		w.sc.firstPath = ""
	}
	if !w.sc.open {
		return
	}
	key, path := w.primary(), w.canvasPath()
	if key == "" {
		key = w.Host.Messages.Label("editor.studio.selectALayer", "Select a layer")
	}
	if path == "" {
		path = w.Host.Messages.Label("editor.studio.selectAnElement", "Select an element")
	}
	w.label("scLayer", key)
	w.label("scTarget", path)
	hint := w.Host.Messages.Label("editor.studio.playThenPauseToIncludeInput", "Play then pause to include input")
	if n := len(w.play.recording); n > automation.StudioRecordingLimit {
		hint = w.Host.Messages.Label("editor.studio.recordingFullRenderToRestart", "Recording full. Render to restart.")
	} else if n > 0 {
		hint = w.Host.Messages.Format("editor.studio.infoIncludesTotalRecordedFrames", localization.Args{"total": n})
	} else if w.sc.replay != nil {
		hint = w.Host.Messages.Label("editor.studio.reportReplay", "Replay") + "    " + w.sc.replay.Name
	}
	w.label("scTape", hint)
}

func (w *UIWorkspace) scenarioOptions(id string, options []string, selected int, empty string) {
	list := w.element(id).UI.ToSelect()
	list.ClearOptions()
	if len(options) == 0 {
		list.AddOption(empty, "")
	} else {
		for i, s := range options {
			list.AddOption(s, strconv.Itoa(i))
		}
	}
	list.PickOptionWithoutEvent(max(0, selected))
}
func (w *UIWorkspace) scenarioIndex(id string) int {
	n, err := strconv.Atoi(w.element(id).UI.ToSelect().Value())
	if err != nil {
		return -1
	}
	return n
}

func (w *UIWorkspace) reloadSuite() {
	if w.sc.run != nil {
		return
	}
	if w.draft != nil && !w.sc.pending {
		suite, err := automation.LoadStudioSuite(w.project().Files, w.draft.ID())
		if err != nil {
			w.status(studioDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		if suite.Revision != w.sc.suite.Revision {
			w.clearReport()
		}
		w.sc.suite = suite
	}
	w.refreshSuite()
}

func (w *UIWorkspace) persistSuite(s automation.StudioSuite, name string) error {
	if w.draft == nil {
		return errors.New("Open a document first.")
	}
	var err error
	if id := w.draft.ID(); id != "" {
		if err = w.draft.Check(w.project()); err != nil {
			return err
		}
		s, err = automation.SaveStudioSuite(w.project().Files, id, s)
		if err != nil {
			return err
		}
	}
	w.sc.pending = w.draft.ID() == ""
	w.sc.suite, w.sc.name = s, name
	w.clearReport()
	w.refreshSuite()
	w.updateTitle()
	if w.sc.pending {
		w.status(w.Host.Messages.Label("editor.studio.pinnedInMemorySaveTheScreen", "Pinned in memory. Save the screen to retain scenarios."))
	} else {
		w.status(w.Host.Messages.Label("editor.studio.savedScenarioAndReviewSettings", "Saved scenario and review settings."))
	}
	return nil
}

func (w *UIWorkspace) refreshSuite() {
	var labels []string
	selected := 0
	for i, s := range w.sc.suite.Scenarios {
		labels = append(labels, s.Name)
		if s.Name == w.sc.name {
			selected = i
		}
	}
	w.scenarioOptions("scList", labels, selected, w.Host.Messages.Label("editor.studio.noScenarios", "No scenarios"))
	if len(labels) > 0 {
		w.selectScenario(labels[selected])
	} else {
		w.selectScenario("")
	}
	w.refreshReview()
	hint := w.Host.Messages.Label("editor.studio.saveTheScreenToRetainPinned", "Save the screen to retain pinned scenarios.")
	if w.draft != nil && w.draft.ID() != "" {
		hint = w.Host.Messages.Label("editor.studio.pinsChecksAndReviewSettingsSave", "Pins, checks and review settings save immediately. Sample data and recorded input are stored in the project.")
	}
	w.label("scStorage", hint)
}
func (w *UIWorkspace) atScenarioIndex() (automation.StudioScenario, bool) {
	i := w.scenarioIndex("scList")
	if i < 0 || i >= len(w.sc.suite.Scenarios) {
		return automation.StudioScenario{}, false
	}
	return w.sc.suite.Scenarios[i], true
}
func (w *UIWorkspace) selectScenario(name string) {
	w.sc.name = name
	s, ok := w.sc.suite.Find(name)
	details := w.Host.Messages.Label("editor.studio.pinAScenarioToBegin", "Pin a scenario to begin")
	if ok {
		details = w.Host.Messages.Format("editor.studio.infoWidthXHeightTotalChecks", localization.Args{"width": s.View.Width, "height": s.View.Height, "total": len(s.Requirements)})
		if w.sc.suite.Baselines[name] != "" {
			details += "  /  " + w.Host.Messages.Label("editor.studio.reportImage", "Image")
		}
	}
	w.label("scDetails", details)
	var rules []string
	for _, r := range s.Requirements {
		rules = append(rules, requirementLabel(w.Host.Messages, r))
	}
	w.scenarioOptions("scRules", rules, 0, w.Host.Messages.Label("editor.studio.noRequirements", "No requirements"))
}
func requirementLabel(m *localization.Messages, r automation.StudioRequirement) string {
	prop := r.Property
	if r.Kind == "performance" {
		prop = studioTerm(m, prop)
	}
	label := strings.TrimSpace(strings.Join([]string{studioTerm(m, r.Kind), r.Path, r.Other, prop, r.Value}, " "))
	if r.Min != nil {
		label += fmt.Sprintf(" >= %g", *r.Min)
	}
	if r.Max != nil {
		label += fmt.Sprintf(" <= %g", *r.Max)
	}
	return label
}

func (w *UIWorkspace) pinScenario() error {
	if w.busy() || w.draft == nil || w.shell.audition || w.texture == "" {
		return errors.New("Render your design before pinning a scenario.")
	}
	name := w.input("scName")
	suite := w.sc.suite
	if _, ok := suite.Find(name); ok {
		return errors.New("Choose a new name. This scenario already exists.")
	}
	snap, err := w.StudioSnapshot()
	if err != nil {
		return err
	}
	dpr, _ := strconv.ParseFloat(w.input("dpr"), 64)
	seconds, _ := strconv.ParseFloat(w.input("seconds"), 64)
	item := automation.StudioScenario{Name: name, Data: snap.Data, View: automation.StudioView{Width: w.viewport[0], Height: w.viewport[1], Seconds: seconds, DPR: dpr, Backdrop: w.shell.backdrop}}
	if w.play.cancel != nil {
		item.View = w.play.view
		item.Inputs = slices.Clone(w.play.recording)
	} else if replay := w.sc.replay; replay != nil {
		item.View = replay.View
		item.Inputs = replay.Inputs
		item.Steps = replay.Steps
		item.Safe = replay.Safe
	}
	if err = suite.Put(item); err != nil {
		return err
	}
	if err = w.persistSuite(suite, name); err != nil {
		return err
	}
	w.setInput("scName", "")
	return nil
}

func (w *UIWorkspace) confirmReview(title, description, action string, fn func() error) error {
	w.ed.BlurInterface()
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{Title: title, Description: description, ConfirmText: action, CancelText: w.Host.Messages.Label("editor.studio.cancel", "Cancel"), OnCancel: w.ed.FocusInterface, OnConfirm: func() {
		w.ed.FocusInterface()
		if err := fn(); err != nil {
			w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		}
	}})
	if err != nil {
		w.ed.FocusInterface()
	}
	return err
}
func (w *UIWorkspace) deleteScenario() error {
	suite, name := w.sc.suite, w.sc.name
	if err := suite.Remove(name); err != nil {
		return err
	}
	return w.confirmReview(w.Host.Messages.Label("editor.studio.deleteScenario", "Delete scenario?"), w.Host.Messages.Format("editor.studio.scenarioAndAllOfItsRequirements", localization.Args{"scenario": name}), w.Host.Messages.Label("editor.studio.delete", "Delete"), func() error { return w.persistSuite(suite, "") })
}

// Multi-selection stores authored keys. Prefer the exact occurrence the
// artist picked first, and never guess a repeated instance after a refresh.
func (w *UIWorkspace) separationPath() (string, error) {
	if len(w.selected) != 2 {
		return "", errors.New("Select two layers to keep separate.")
	}
	key := w.selected[0]
	if b := w.canvas.box(w.sc.firstPath); b.key == key {
		return b.path, nil
	}
	path := ""
	for _, b := range w.canvas.boxes {
		if b.key != key || b.owner != "" {
			continue
		}
		if path != "" {
			return "", errors.New("Select the exact first occurrence, then Shift-click the second layer.")
		}
		path = b.path
	}
	if path == "" {
		return "", errors.New("Both layers must be visible on the canvas.")
	}
	return path, nil
}
func (w *UIWorkspace) keep(kind string) error {
	suite := w.sc.suite
	s, ok := suite.Find(w.sc.name)
	if !ok {
		return errors.New("Pin a scenario first.")
	}
	s.Requirements = slices.Clone(s.Requirements)
	if kind == "remove" {
		i := w.scenarioIndex("scRules")
		if i < 0 || i >= len(s.Requirements) {
			return errors.New("Select a requirement to remove.")
		}
		s.Requirements = slices.Delete(s.Requirements, i, i+1)
	} else {
		if w.busy() || w.shell.audition {
			return errors.New("Render the design before adding checks.")
		}
		r := automation.StudioRequirement{Kind: kind, Path: w.canvasPath()}
		switch kind {
		case "accessible":
			r.Path = ""
		case "action":
			action := w.sc.lastAction
			if w.play.cancel != nil {
				action = w.play.action
			}
			value, path, ok := strings.Cut(action, "  /  ")
			if !ok || path == "" {
				return errors.New("Play an action and pause, or replay the scenario first.")
			}
			r.Value, r.Path = value, path
		case "performance":
			n, err := strconv.ParseFloat(w.input("scMs"), 64)
			if err != nil {
				return errors.New("Enter a frame budget in milliseconds.")
			}
			r.Path, r.Property, r.Max = "", "frameMs", &n
		case "safe":
			n, err := strconv.ParseFloat(w.input("scInset"), 64)
			if err != nil {
				return errors.New("Enter a safe inset in pixels.")
			}
			r.Min = &n
		case "separate":
			other, err := w.separationPath()
			if err != nil {
				return err
			}
			r.Other = other
		}
		for _, existing := range s.Requirements {
			if reflect.DeepEqual(existing, r) {
				return errors.New("This requirement already exists.")
			}
		}
		s.Requirements = append(s.Requirements, r)
	}
	if err := suite.Put(s); err != nil {
		return err
	}
	if kind == "remove" {
		return w.confirmReview(w.Host.Messages.Label("editor.studio.removeRequirement", "Remove requirement?"), w.element("scRules").UI.ToSelect().Name(), w.Host.Messages.Label("editor.studio.remove", "Remove"), func() error { return w.persistSuite(suite, s.Name) })
	}
	return w.persistSuite(suite, s.Name)
}
