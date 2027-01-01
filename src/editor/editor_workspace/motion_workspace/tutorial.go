package motion_workspace

import (
	"fmt"
	"slices"

	"kaijuengine.com/editor/authoring/motiondoc"
	"kaijuengine.com/localization"
)

// Lessons inspect the live selection and committed tracks. They never write
// examples into an artist's draft or consume a document undo step.
type lessonState struct {
	name, cue string
	step      int
	previous  *motiondoc.Draft
	manual    bool
}

type lessonStep struct{ focus, key, text string }

var lessonNames = []string{"move", "type", "sync", "reuse", "review"}
var lessons = map[string][]lessonStep{
	"move": {
		{"moKind", "editor.motion.chooseRectThenAddAddAlreadyHave", "Choose Rect, then + Add. Already have one? Select it."},
		{"moAuto", "editor.motion.turnOnAutoKeyBesideLoopTo", "Turn on Auto Key beside Loop to record your next pose."},
		{"motionSeconds", "editor.motion.enter1InTheSecondsFieldAnd", "Enter 1 in the seconds field and press Enter, or scrub right."},
		{"canvasPane", "editor.motion.dragTheRectangleRightAndReleaseAuto", "Drag the rectangle right and release. Auto Key keeps the start pose."},
		{"goStart", "editor.motion.clickBacktoToRewindClickPlayTo", "Click |< to rewind. Click Play to see the move."},
		{"mtEase", "editor.motion.pauseSelectTheFirstKeyAndChange", "Pause. Select the first key and change its easing. Turn Auto Key off when done."},
	},
	"type": {
		{"moKind", "editor.motion.turnAutoKeyOffSelectTextClick", "Turn Auto Key off. Select Text, click + Add and edit the text in Details."},
		{"modeenter", "editor.motion.chooseEnterPullTheTextDownFrom", "Choose Enter. Pull the text down from its final position and release."},
		{"mtUnit", "editor.motion.selectThePositionTrackAndSwitchWhole", "Select the position track and switch Whole to Letters or Words."},
		{"mtSpreadHandle", "editor.motion.dragSpreadToStaggerTheStartsRewind", "Drag Spread to stagger the starts. Rewind and play to check the rhythm."},
	},
	"sync": {
		{"mtMoment", "editor.motion.scrubToABeatNameItIn", "Scrub to a beat. Name it in the timing bar and click + Moment."},
		{"mtLink", "editor.motion.selectATrackLinkItsStartOr", "Select a track. Link its start or end to the moment in the timing row."},
		{"mtChart", "editor.motion.dragTheMomentLinkedTracksFollowWith", "Drag the moment. Linked tracks follow with their offsets intact."},
		{"mtEvent", "editor.motion.selectTheMomentThenAddEventTo", "Select the moment, then + Event to signal gameplay on playback."},
	},
	"reuse": {
		{"properties", "editor.motion.inDetailsClickBesideTextColorOr", "In Details, click $ beside text, color or a number to expose an input."},
		{"parameters", "editor.motion.changeItsDefaultInInputsLinkedProperties", "Change its default in Inputs. Linked properties update together."},
		{"moKind", "editor.motion.closeThisGuideAndSaveAddAn", "Close this guide and save. Add an Instance in another composition to reuse it."},
	},
	"review": {
		{"objects", "editor.motion.lockElementsToProtectInObjectsAsk", "Lock elements to protect in Objects. Ask the AI to attach to this draft."},
		{"mtChart", "editor.motion.askForAProposalScrubBeforeAnd", "Ask for a proposal. Scrub Before and After to compare the same frame."},
		{"properties", "editor.motion.acceptOrDiscardTheProposalInspectThe", "Accept or discard the proposal. Inspect the result and save when ready."},
	},
}

func (w *Workspace) tutorialControl(action, lesson string) error {
	l := &w.lesson
	switch action {
	case "start":
		if lesson == "" {
			lesson = "move"
		}
		if len(lessons[lesson]) == 0 {
			return &displayError{fmt.Errorf("unknown lesson %q", lesson), func(w *Workspace) string {
				return w.messages().FormatLabel("editor.animUI.motionError.UnknownLessonName", "unknown lesson {name}", localization.Args{"name": fmt.Sprintf("%q", lesson)})
			}}
		}
		*l = lessonState{name: lesson, cue: l.cue}
	case "next", "back":
		if l.name == "" {
			return fmt.Errorf("start a lesson first")
		}
		l.manual = action == "back"
		if l.manual {
			l.step = max(0, l.step-1)
		} else {
			l.step++
		}
		if l.step == len(lessons[l.name]) {
			l.name = ""
		}
	case "close":
		l.name = ""
	default:
		return &displayError{fmt.Errorf("unknown tutorial action %q", action), func(w *Workspace) string {
			return w.messages().FormatLabel("editor.animUI.motionError.UnknownTutorialActionAction", "unknown tutorial action {action}", localization.Args{"action": fmt.Sprintf("%q", action)})
		}}
	}
	w.refresh()
	return nil
}
func (w *Workspace) tutorialState() fields {
	l := w.lesson
	s := fields{"active": l.name != "", "lessons": slices.Clone(lessonNames)}
	if l.name != "" {
		steps := lessons[l.name]
		s["lesson"], s["step"], s["total"] = l.name, l.step+1, len(steps)
		s["focus"], s["instruction"] = steps[l.step].focus, steps[l.step].text
	}
	return s
}
func (w *Workspace) lessonAction(e *element) {
	lesson := ""
	if e.Attribute("id") == "moLesson" {
		lesson = e.UI.ToSelect().Value()
	}
	if err := w.tutorialControl(e.Attribute("data-action"), lesson); err != nil {
		w.message(w.errorText(err))
	}
}
func (w *Workspace) refreshLesson() {
	l := &w.lesson
	on := l.name != "" && w.proposal == nil && !w.inspector.editSource && !w.production.open
	w.display("moTools", !on)
	w.display("moCoach", on)
	if l.cue != "" {
		e := w.el(l.cue)
		w.Doc.SetElementClassesWithoutApply(e, slices.DeleteFunc(slices.Clone(e.ClassList()), func(c string) bool { return c == "moCue" })...)
		l.cue = ""
	}
	if !on {
		return
	}
	steps := lessons[l.name]
	s := steps[l.step]
	// Picking an option also closes the popup, even for the current value.
	menu := w.el("moLesson").UI.ToSelect()
	if menu.Value() != l.name {
		menu.PickOptionWithoutEvent(slices.Index(lessonNames, l.name))
	}
	w.label("moCount", fmt.Sprintf("%d/%d", l.step+1, len(steps)))
	tip := w.messages().Label(s.key, s.text)
	w.label("moGuide", tip)
	w.el("moGuide").SetAttribute("title", tip)
	next := w.messages().Label("editor.anim.next", "Next")
	if l.step+1 == len(steps) {
		next = w.messages().Label("editor.motion.done", "Done")
	}
	w.label("moNextLesson", next)
	l.cue = s.focus
	e := w.el(l.cue)
	w.Doc.SetElementClassesWithoutApply(e, append(slices.Clone(e.ClassList()), "moCue")...)
}
func (w *Workspace) advanceLesson() {
	l := &w.lesson
	if l.name != "move" || l.manual || w.proposal != nil || w.inspector.editSource || w.production.open || w.original != nil || w.draft == nil {
		return
	}
	var id string
	if len(w.selection) == 1 && w.shape(w.selection[0])["type"] == "rect" {
		id = w.selection[0]
	}
	switch l.step {
	case 0:
		if id == "" {
			return
		}
	case 1:
		if !w.canvas.autoKey {
			return
		}
	case 2:
		if w.time <= 0 || w.playing {
			return
		}
		l.previous = w.draft
	case 3:
		if id == "" || w.draft == l.previous {
			return
		}
		l.previous = w.draft
		if !slices.ContainsFunc(list(w.source["tracks"]), func(raw any) bool {
			t := raw.(fields)
			return t["target"] == id && (t["property"] == "position" || t["property"] == "x" || t["property"] == "y") && (len(list(t["keyframes"])) >= 2 || t["to"] != nil)
		}) {
			return
		}
	case 4:
		if !w.playing {
			return
		}
	default:
		return
	}
	_ = w.tutorialControl("next", "")
}
