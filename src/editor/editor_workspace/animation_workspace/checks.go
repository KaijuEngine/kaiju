package animation_workspace

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

type checkUI struct {
	model  *animationdoc.Document
	checks []animation.Check
	name   string
	load   bool
}

func (w *Workspace) analysisSamples() int {
	s := w.inputText("checkSamples")
	if s == "" {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 2 {
		return -1
	}
	return n
}

func (w *Workspace) checkFuncs() map[string]func(*document.Element) {
	return map[string]func(*document.Element){
		"traceCues":    func(*document.Element) { w.traceCues(false) },
		"reverseTrace": func(*document.Element) { w.traceCues(true) },
		"tracePage": func(e *document.Element) {
			offset := 1
			if e == w.el("tracePrev") {
				offset = -1
			}
			w.showTracePage(w.review.tracePage + offset)
		},
		"pickCheck": func(e *document.Element) { w.pickCheck(e.UI.ToSelect().Value()) },
		"newCheck":  func(*document.Element) { w.pickCheck("") },
		"checkKind": func(*document.Element) { w.changed() },
		"useCheck":  func(*document.Element) { w.seedCheck() },
		"saveCheck": func(*document.Element) { w.saveCheck() },
		"removeCheck": func(*document.Element) {
			i := w.checkIndex()
			if i < 0 {
				w.message(w.messages().Label("editor.anim.selectASavedCheckToDelete", "Select a saved check to delete"))
				return
			}
			if w.edit(animationdoc.Op{Op: "removeCheck", Index: i}) {
				w.pickCheck("")
			}
		},
		"checkAnalyze": func(e *document.Element) {
			report, err := w.stageDocument().AnalyzeAnimation(context.Background(), w.model, w.links, w.analysisOptions())
			if err != nil {
				w.fail(err)
				return
			}
			if e.Attribute("id") == "checkPathData" {
				if len(report.Path) == 0 {
					w.message(w.messages().Label("editor.anim.bindAStageTargetToMeasureA", "Bind a Stage target to measure a path"))
					return
				}
				var rows strings.Builder
				rows.WriteString(w.messages().Label("editor.animUI.pointHead", "Time (s)    World X, Y, Z    Speed (units/s)"))
				for _, p := range report.Path {
					fmt.Fprintf(&rows, "\n%.6g    %.6g, %.6g, %.6g    %.6g", p.Time, p.Position[0], p.Position[1], p.Position[2], p.Speed)
				}
				w.reviewDetails(w.messages().Label("editor.animUI.point", "Tracked point")+" · "+w.model.Clip().Name, rows.String())
				return
			}
			w.reviewDetails(w.messages().Label("editor.animUI.analysis", "Motion analysis")+" · "+w.model.Clip().Name, w.reportDetails(report))
		},
	}
}

func (w *Workspace) checkIndex() int {
	return slices.IndexFunc(w.model.Clip().Checks, func(q animation.Check) bool { return q.Name == w.checkUI.name })
}
func (w *Workspace) pickCheck(name string) {
	w.checkUI.name, w.checkUI.load = name, true
	w.changed()
}

func (w *Workspace) refreshChecks() {
	u := &w.checkUI
	if u.model != w.model {
		*u = checkUI{model: w.model, load: true}
	}
	checks := w.model.Clip().Checks
	list := w.el("checkList").UI.ToSelect()
	if u.checks == nil || !slices.Equal(u.checks, checks) {
		list.ClearOptions()
		list.AddOption(w.messages().Label("editor.anim.newCheck", "New check"), "")
		for _, q := range checks {
			list.AddOption(q.Name, q.Name)
		}
		u.checks = append([]animation.Check{}, checks...)
		u.load = true
	}
	if u.load {
		u.load = false
		i := w.checkIndex()
		list.PickOptionWithoutEvent(i + 1)
		q := animation.Check{Kind: "loop", Tolerance: .001}
		caption := w.messages().Label("editor.anim.addCheck", "Add check")
		if i >= 0 {
			q = checks[i]
			caption = w.messages().Label("editor.anim.update", "Update")
		} else {
			u.name = ""
		}
		w.el("checkSave").InnerLabel().SetText(caption)
		w.el("checkKind").UI.ToSelect().PickOptionByLabelWithoutEvent(q.Kind)
		w.setInput("checkName", q.Name)
		w.setInput("checkValue", animNumber(q.Value))
		w.setInput("checkTolerance", animNumber(q.Tolerance))
		w.setInput("checkAfter", q.After)
		w.setInput("checkObstacle", q.Obstacle)
		w.setCheckBinding(q)
		if i < 0 {
			w.seedCheck()
		}
	}
	k := w.el("checkKind").UI.ToSelect().Value()
	channel := k == "loop" || k == "velocity" || k == "value" || k == "min" || k == "max"
	world := k == "point" || k == "clearance" || k == "speed"
	event := k == "cue" || k == "order"
	for row, visible := range map[string]bool{
		"Channel": channel, "Component": channel || event, "Axis": channel || k == "point" || k == "clearance",
		"Point": world, "Obstacle": k == "clearance", "Event": event, "After": k == "order",
		"Time": k == "value" || k == "point" || k == "cue", "Value": world || k == "value" || k == "min" || k == "max",
	} {
		e := w.el("check" + row + "Row")
		if e.HasClass("animHidden") == visible {
			if visible {
				w.Doc.SetElementClassesWithoutApply(e, "row")
			} else {
				w.Doc.SetElementClassesWithoutApply(e, "row", "animHidden")
			}
		}
	}
	caption := w.messages().Label("editor.anim.expected", "Expected")
	switch k {
	case "clearance", "min":
		caption = w.messages().Label("editor.anim.atLeast", "At least")
	case "speed", "max":
		caption = w.messages().Label("editor.anim.atMost", "At most")
	}
	w.el("checkCaption").InnerLabel().SetText(caption)
}

func (w *Workspace) setCheckBinding(q animation.Check) {
	for id, s := range map[string]string{"Target": q.Target, "Component": q.Component, "Property": q.Property, "Axis": q.Axis, "Event": q.Event, "Marker": q.Marker, "Time": animNumber(q.Time)} {
		w.setInput("check"+id, s)
	}
	for i, v := range q.Point {
		w.setInput("check"+string("XYZ"[i]), strconv.FormatFloat(float64(v), 'g', -1, 32))
	}
}

func (w *Workspace) seedCheck() {
	opts := w.analysisOptions()
	q := animation.Check{Target: opts.Target, Point: opts.Point, Time: w.time}
	c := w.model.Clip()
	if i := w.selected; i >= 0 && i < len(c.Tracks) {
		t := c.Tracks[i]
		q.Target, q.Component, q.Property, q.Axis = t.Target, t.Component, t.Property, t.Axis
		w.setInput("checkValue", animNumber(w.model.Plan().Sample(i, w.time)))
	}
	s := w.timeline.sel
	if s.kind == "cue" && s.index >= 0 && s.index < len(c.Cues) {
		v := c.Cues[s.index]
		q.Target, q.Component, q.Event, q.Time, q.Marker = v.Target, v.Component, v.Event, v.Time, v.Marker
	} else if s.kind == "marker" && s.index >= 0 && s.index < len(c.Markers) {
		q.Marker = c.Markers[s.index].Name
	}
	w.setCheckBinding(q)
}

func (w *Workspace) saveCheck() {
	text := func(id string) string { return strings.TrimSpace(w.el("check" + id).UI.ToInput().Text()) }
	var err error
	number := func(id string) float64 {
		s := text(id)
		if s == "" || err != nil {
			return 0
		}
		v, e := animParse(s)
		if e != nil {
			err = &displayError{fmt.Errorf("%s needs a number", id), func(w *Workspace) string {
				return w.messages().FormatLabel("editor.animUI.error.FieldNeedsANumber", "{field} needs a number", localization.Args{"field": w.inputCaption(id)})
			}}
		}
		return v
	}
	q := animation.Check{Name: text("Name"), Kind: w.el("checkKind").UI.ToSelect().Value(), Target: text("Target"), Tolerance: number("Tolerance")}
	if q.Name == "" {
		w.message(w.messages().Label("editor.anim.enterACheckName", "Enter a check name"))
		return
	}
	if q.Kind == "point" || q.Kind == "value" || q.Kind == "cue" {
		q.Marker = text("Marker")
		if q.Marker == "" {
			q.Time = number("Time")
		}
	}
	switch q.Kind {
	case "cue", "order":
		q.Component, q.Event = text("Component"), text("Event")
		if q.Kind == "order" {
			q.After = text("After")
		}
		if q.Component == "" || q.Event == "" || q.Kind == "order" && q.After == "" {
			w.message(w.messages().Label("editor.anim.enterAGoTypeAndTheEvent", "Enter a Go type and the event names"))
			return
		}
	case "point", "clearance", "speed":
		q.Point = matrix.Vec3{matrix.Float(number("X")), matrix.Float(number("Y")), matrix.Float(number("Z"))}
		if q.Kind == "clearance" {
			q.Obstacle = text("Obstacle")
		}
		if q.Kind != "speed" && q.Obstacle == "" {
			q.Axis = text("Axis")
		}
		q.Value = number("Value")
	default:
		q.Component, q.Property, q.Axis = text("Component"), text("Property"), text("Axis")
		if q.Kind != "loop" && q.Kind != "velocity" {
			if q.Property == "" {
				w.message(w.messages().Label("editor.anim.chooseATrackAndClickUseSelection", "Choose a track and click Use selection or enter a property"))
				return
			}
			q.Value = number("Value")
		}
	}
	if err != nil {
		w.fail(err)
		return
	}
	if w.edit(animationdoc.Op{Op: "check", Index: w.checkIndex(), Check: q}) {
		w.pickCheck(q.Name)
		w.message(w.messages().Label("editor.anim.checkUpdatedAnalyzeToSeeTheResult", "Check updated. Analyze to see the result."))
	}
}
