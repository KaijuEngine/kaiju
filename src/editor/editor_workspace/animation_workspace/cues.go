package animation_workspace

import (
	"encoding/json"
	"fmt"
	"slices"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/localization"
)

func (w *Workspace) selectCue(index int) {
	w.inspector.cue = -1
	if index < 0 || index >= len(w.model.Clip().Cues) {
		return
	}
	q := w.model.Clip().Cues[index]
	if !w.chooseTarget(q.Target) {
		w.message(w.messages().Label("editor.anim.bindThisCueSTargetInThe", "Bind this cue's target in the Stage section"))
		return
	}
	t := w.currentTarget()
	i := slices.IndexFunc(t.Events, func(e Event) bool { return e.Component == q.Component && e.Name == q.Event })
	if i < 0 {
		w.message(w.messages().Label("editor.anim.thisComponentEventIsMissingOnThe", "This component event is missing on the preview target"))
		w.changed()
		return
	}
	w.inspector.event, w.inspector.cue, w.inspector.refreshArgs = i, index, true
	w.changed()
}

func cueDefault(kind string) string {
	switch kind {
	case "bool":
		return "false"
	case "string":
		return ""
	case "vec2":
		return "[0,0]"
	case "vec3":
		return "[0,0,0]"
	case "vec4":
		return "[0,0,0,0]"
	case "color":
		return "[1,1,1,1]"
	default:
		return "0"
	}
}

func (w *Workspace) refreshArguments(t *Target) {
	state := &w.inspector
	state.refreshArgs = false
	var event Event
	if state.event >= 0 && state.event < len(t.Events) {
		event = t.Events[state.event]
	}
	var cue animation.Cue
	if state.cue >= 0 {
		q := w.model.Clip().Cues[state.cue]
		if q.Target == t.Slot && q.Component == event.Component && q.Event == event.Name {
			cue = q
		}
	}
	w.el("reverseCue").UI.ToCheckbox().SetCheckedWithoutEvent(cue.Reverse)
	w.loadAnchor(cue)
	list := w.el("eventArgs")
	for len(list.Children) < len(event.Args)+1 {
		w.Doc.DuplicateElementWithoutApplyStyles(list.Children[0])
	}
	for len(list.Children) > len(event.Args)+1 {
		w.Doc.RemoveElementWithoutApplyStyles(list.Children[len(list.Children)-1])
	}
	for i, kind := range event.Args {
		row := list.Children[i+1]
		row.Children[0].InnerLabel().SetText(fmt.Sprintf("%d · %s", i+1, kind))
		value := cueDefault(kind)
		if i < len(cue.Args) {
			if kind == "string" {
				_ = json.Unmarshal(cue.Args[i], &value)
			} else {
				value = string(cue.Args[i])
			}
		}
		row.Children[1].UI.ToInput().SetTextWithoutEvent(value)
	}
}

func (w *Workspace) recordCue(index int) {
	t := w.currentTarget()
	if t == nil || w.inspector.event < 0 || w.inspector.event >= len(t.Events) {
		return
	}
	e := t.Events[w.inspector.event]
	q := animation.Cue{Time: w.time, Target: t.Slot, Component: e.Component, Event: e.Name, Reverse: w.el("reverseCue").UI.ToCheckbox().IsChecked()}
	if index >= 0 {
		if index >= len(w.model.Clip().Cues) {
			return
		}
		q.Time = w.model.Clip().Cues[index].Time
	}
	if err := w.anchorCue(&q); err != nil {
		w.fail(err)
		return
	}
	rows := w.el("eventArgs").Children[1:]
	if len(rows) != len(e.Args) {
		return
	}
	for i, kind := range e.Args {
		s := rows[i].Children[1].UI.ToInput().Text()
		value := json.RawMessage(s)
		if kind == "string" {
			value, _ = json.Marshal(s)
		}
		q.Args = append(q.Args, value)
	}
	schema, err := w.ed.Project().ComponentSchema(q.Component)
	if err == nil {
		err = schema.ValidateCue(q.Event, q.Args)
	}
	if err != nil {
		w.fail(err)
		return
	}
	if w.edit(animationdoc.Op{Op: "cue", Index: index, Cue: q}) {
		if index < 0 {
			index = len(w.model.Clip().Cues) - 1
		}
		q = w.model.Clip().Cues[index]
		w.inspector.cue = index
		w.timeline.sel = timelineSelection{kind: "cue", index: index, from: q.Time, to: q.Time}
		w.message(w.messages().FormatLabel("editor.animUI.cueOnlyPlay", "{event} at {time} s. Cues run only in Play.", localization.Args{"event": q.Event, "time": fmt.Sprintf("%.4g", q.Time)}))
	}
}
