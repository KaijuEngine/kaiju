package animation_workspace

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
)

// Keep the option lists alive between edits. A Stage can have thousands
// of entities and changing one key should not rebuild its entity picker.
type inspectorState struct {
	firstEntity, firstTarget, shown *Target
	field, event, cue               int
	refreshArgs                     bool
	rebind                          rebindState
}

func (w *Workspace) inspectorFuncs() map[string]func(*document.Element) {
	return map[string]func(*document.Element){
		"clipSettings":     w.clipSettings,
		"pickRebindSource": w.pickRebindSource,
		"pickRebindTarget": func(*document.Element) { w.refreshRebindFields() },
		"pickRebindField":  func(*document.Element) { w.refreshRebindMode() },
		"rebindTrack":      func(*document.Element) { w.rebindTrack() },
		"pickTarget":       func(e *document.Element) { w.chooseTarget(e.UI.ToSelect().Value()); w.changed() },
		"mapTarget":        func(*document.Element) { w.mapTarget(false) },
		"mapSlot":          func(*document.Element) { w.mapTarget(true) },
		"assignClip": func(*document.Element) {
			if w.Dirty() || w.asset.ID == "" {
				w.message(w.messages().Label("editor.anim.saveTheClipBeforeAssigningItTo", "Save the clip before assigning it to Stage"))
				return
			}
			if err := w.assign(); err != nil {
				w.fail(err)
				return
			}
			w.message(w.messages().Label("editor.anim.assignedSaveStageToKeepThisPlayer", "Assigned. Save Stage to keep this player and its bindings."))
		},
		"changeSpace": func(e *document.Element) { w.absolute = e.UI.ToSelect().Value() == "absolute" },
		"pickField": func(e *document.Element) {
			w.inspector.field, _ = strconv.Atoi(e.UI.ToSelect().Value())
			w.readoutPending = true
		},
		"axisKey": func(e *document.Element) { w.record(e.Attribute("data-property"), e.Attribute("data-axis")) },
		"axisSubmit": func(e *document.Element) {
			if w.autoKey {
				w.record(e.Attribute("data-property"), e.Attribute("data-axis"))
			}
		},
		"pickEvent": func(e *document.Element) {
			w.inspector.event, _ = strconv.Atoi(e.UI.ToSelect().Value())
			w.inspector.refreshArgs = true
			w.changed()
		},
		"addCue":    func(*document.Element) { w.recordCue(-1) },
		"updateCue": func(*document.Element) { w.recordCue(w.inspector.cue) },
	}
}

func (w *Workspace) clipSettings(e *document.Element) {
	c := w.model.Clip()
	name := strings.TrimSpace(w.el("clipName").UI.ToInput().Text())
	dur, e1 := animParse(w.el("duration").UI.ToInput().Text())
	fps, e2 := animParse(w.el("fps").UI.ToInput().Text())
	if name == "" || e1 != nil || e2 != nil || fps <= 0 || dur <= 0 {
		w.message(w.messages().Label("editor.anim.enterANamePositiveDurationInSeconds", "Enter a name, positive duration in seconds and positive frame rate"))
		w.changed()
		return
	}
	if c.Name != name || c.Duration != dur || c.FPS != fps {
		w.edit(animationdoc.Op{Op: "settings", Name: name, Duration: dur, FPS: fps})
	}
}

func (w *Workspace) currentTarget() *Target {
	if w.target < 0 || w.target >= len(w.targets) {
		return nil
	}
	return &w.targets[w.target]
}
func (w *Workspace) chooseTarget(slot string) bool {
	i := slices.IndexFunc(w.targets, func(t Target) bool { return t.Slot == slot })
	if i < 0 {
		return false
	}
	if i != w.target {
		w.target, w.inspector.field, w.inspector.event, w.inspector.cue = i, -1, 0, -1
		w.selected = -1
	}
	return true
}

func (w *Workspace) mapTarget(add bool) {
	id := w.el("entity").UI.ToSelect().Value()
	if id == "" {
		w.message(w.messages().Label("editor.anim.chooseAStageEntityToBind", "Choose a Stage entity to bind"))
		return
	}
	slot := ""
	if t := w.currentTarget(); t != nil {
		slot = t.Slot
	}
	if add {
		slot = strings.TrimSpace(w.el("newSlot").UI.ToInput().Text())
		if animation.NormalizeTarget(slot) == "" {
			w.message(w.messages().Label("editor.anim.enterATargetNameOtherThanSelf", "Enter a target name other than self"))
			return
		}
	}
	if err := w.link(slot, id); err != nil {
		w.fail(err)
		return
	}
	w.inspector.field, w.inspector.event, w.inspector.cue = -1, 0, -1
	w.selected = -1
	w.chooseTarget(slot)
	w.setInput("newSlot", "")
	w.message(w.messages().Label("editor.anim.previewBindingUpdatedAssignToStageTo", "Preview binding updated. Assign to Stage to apply."))
}

func (w *Workspace) selectTrack(index int) {
	w.selected = index
	if index < 0 || index >= len(w.model.Clip().Tracks) {
		return
	}
	ch := w.model.Clip().Tracks[index]
	if !w.chooseTarget(ch.Target) {
		w.changed()
		return
	}
	w.selected = index
	w.inspector.cue = -1
	if ch.Component == "" {
		w.gizmo = ch.Property
	} else {
		w.inspector.field = slices.IndexFunc(w.currentTarget().Fields, func(f Field) bool { return matchesChannel(f.Channel, ch) })
	}
	w.changed()
}

func (w *Workspace) refreshInspector() {
	c := w.model.Clip()
	w.setInput("clipName", c.Name)
	w.setInput("duration", animNumber(c.Duration))
	w.setInput("fps", animNumber(c.FPS))
	state := &w.inspector
	t := w.currentTarget()
	w.refreshRebind()
	var first *Target
	if len(w.entities) > 0 {
		first = &w.entities[0]
	}
	if first != state.firstEntity || state.shown == nil {
		state.firstEntity = first
		picker := w.el("entity").UI.ToSelect()
		picker.ClearOptions()
		picker.AddOption(w.messages().Label("editor.anim.chooseAStageEntity", "Choose a Stage entity"), "")
		for _, e := range w.entities {
			picker.AddOption(e.Name+"  ·  "+e.ID[:min(len(e.ID), 8)], e.ID)
		}
		picker.PickOptionWithoutEvent(0)
	}
	if t == nil {
		return
	}
	if &w.targets[0] != state.firstTarget {
		state.firstTarget = &w.targets[0]
		picker := w.el("target").UI.ToSelect()
		picker.ClearOptions()
		for _, item := range w.targets {
			label := item.Slot
			if label == "" {
				label = w.messages().Label("editor.animUI.self", "Self")
			}
			if item.ID != "" && item.Name != "" {
				label += "  ·  " + item.Name
			}
			picker.AddOption(label, item.Slot)
		}
	}
	w.el("target").UI.ToSelect().PickOptionWithoutEvent(w.target)
	if state.shown != t {
		state.shown = t
		state.refreshArgs = true
		w.el("entity").UI.ToSelect().PickOptionByLabelWithoutEvent(t.ID)
		fields := w.el("property").UI.ToSelect()
		fields.ClearOptions()
		firstField := -1
		for i, f := range t.Fields {
			ch := f.Channel
			if ch.Component == "" {
				continue
			}
			if firstField < 0 {
				firstField = i
			}
			label := ch.Component + " / " + ch.Property
			if ch.Axis != "" {
				label += "." + ch.Axis
			}
			fields.AddOption(label, strconv.Itoa(i))
		}
		if state.field < 0 || state.field >= len(t.Fields) || t.Fields[state.field].Channel.Component == "" {
			state.field = firstField
		}
		if firstField < 0 {
			fields.AddOption(w.messages().Label("editor.anim.noAnimatableGoFields", "No animatable Go fields"), "")
			fields.PickOptionWithoutEvent(0)
		}
		for _, id := range []string{"property", "fieldValue", "fieldKey"} {
			w.el(id).UI.SetDisabled(firstField < 0)
		}
		events := w.el("event").UI.ToSelect()
		events.ClearOptions()
		for i, ev := range t.Events {
			events.AddOption(ev.Component+" / "+ev.Name, strconv.Itoa(i))
		}
		if state.event < 0 || state.event >= len(t.Events) {
			state.event = 0
		}
		if len(t.Events) == 0 {
			events.AddOption(w.messages().Label("editor.anim.noGoEventsExposed", "No Go events exposed"), "")
		}
		for _, id := range []string{"event", "addCue", "reverseCue"} {
			w.el(id).UI.SetDisabled(len(t.Events) == 0)
		}
	}
	if state.field >= 0 {
		w.el("property").UI.ToSelect().PickOptionByLabelWithoutEvent(strconv.Itoa(state.field))
	}
	w.el("event").UI.ToSelect().PickOptionWithoutEvent(state.event)
	if state.cue >= len(c.Cues) || w.timeline.sel.kind != "cue" || w.timeline.sel.index != state.cue {
		state.cue = -1
	}
	w.el("updateCue").UI.SetDisabled(state.cue < 0 || len(t.Events) == 0)
	if state.refreshArgs {
		w.refreshArguments(t)
	}
}

func matchesChannel(a, b animation.Track) bool {
	return a.Target == b.Target && a.Component == b.Component && a.Property == b.Property && a.Axis == b.Axis
}

func (w *Workspace) trackFor(f Field) int {
	return slices.IndexFunc(w.model.Clip().Tracks, func(ch animation.Track) bool { return matchesChannel(ch, f.Channel) })
}

func (w *Workspace) sampledValue(f Field) float64 {
	i := w.trackFor(f)
	if i < 0 || !w.model.Enabled(i) {
		return f.Value
	}
	v := w.timelineView().Plan().Sample(i, w.time)
	ch := w.model.Clip().Tracks[i]
	if ch.Mode == "absolute" {
		return v
	}
	if ch.Property == "scale" {
		return v * f.Value
	}
	return v + f.Value
}

func (w *Workspace) pendingValue(f Field, absolute float64) {
	id := "fieldValue"
	if f.Channel.Component == "" {
		id = f.Channel.Property + f.Channel.Axis
	}
	w.setInput(id, animNumber(absolute))
}

func (w *Workspace) refreshValues() {
	t := w.currentTarget()
	if t == nil {
		return
	}
	for i, f := range t.Fields {
		if f.Channel.Component != "" && w.inspector.field != i {
			continue
		}
		w.pendingValue(f, w.sampledValue(f))
	}
}

// Inspector and gizmo both work in local pose coordinates. Relative curves
// store offsets and scale factors. Preserve the mode and tangent handles
// of an existing channel even when the defaults for new tracks change.
func (w *Workspace) keyOps(f Field, absolute float64) ([]animationdoc.Op, error) {
	i := w.trackFor(f)
	ch := f.Channel
	if i >= 0 {
		ch = w.model.Clip().Tracks[i]
	} else if ch.Component != "" || w.absolute {
		ch.Mode = "absolute"
	} else {
		ch.Mode = "relative"
	}
	v, base := absolute, f.Value
	if ch.Mode == "relative" {
		if ch.Property == "scale" {
			if base == 0 {
				return nil, errors.New("a zero reference scale needs an absolute channel")
			}
			v, base = v/base, 1
		} else {
			v, base = v-base, 0
		}
	}
	k := animation.Key{Time: w.time, Value: v, Interpolation: "linear"}
	if f.Step {
		k.Interpolation = "step"
	}
	for _, old := range ch.Keys {
		if math.Abs(old.Time-w.time) < 1e-9 {
			k = old
			k.Value = v
			break
		}
	}
	op := animationdoc.Op{Op: "key", Track: i, Key: k}
	if i < 0 {
		op.Channel = ch
		if w.time >= 1e-9 {
			initial := op
			initial.Key.Time, initial.Key.Value = 0, base
			return []animationdoc.Op{initial, op}, nil
		}
	}
	return []animationdoc.Op{op}, nil
}

func (w *Workspace) record(property, axis string) {
	t := w.currentTarget()
	if t == nil {
		return
	}
	var ops []animationdoc.Op
	for i, f := range t.Fields {
		ch := f.Channel
		id := "fieldValue"
		if property != "" {
			if ch.Component != "" || ch.Property != property || axis != "" && axis != ch.Axis {
				continue
			}
			id = ch.Property + ch.Axis
		} else if i != w.inspector.field || ch.Component == "" {
			continue
		}
		v, err := animParse(w.el(id).UI.ToInput().Text())
		if err != nil {
			w.fail(err)
			return
		}
		if ch.Component != "" {
			schema, err := w.ed.Project().ComponentSchema(ch.Component)
			if err != nil {
				w.fail(err)
				return
			}
			field, err := schema.AnimationField(ch.Property, ch.Axis)
			if err == nil {
				err = field.ValidateAnimationValue(v)
			}
			if err != nil {
				w.fail(err)
				return
			}
		}
		batch, err := w.keyOps(f, v)
		if err != nil {
			w.fail(err)
			return
		}
		ops = append(ops, batch...)
	}
	if len(ops) > 0 && w.edit(ops...) {
		last := ops[len(ops)-1]
		w.selected = last.Track
		if last.Track < 0 {
			w.selected = w.trackFor(Field{Channel: last.Channel})
		}
		if w.selected >= 0 && (axis != "" || property == "") {
			w.timeline.sel = timelineSelection{kind: "key", index: w.selected, tracks: []int{w.selected}, from: last.Key.Time, to: last.Key.Time}
		}
		w.message(w.messages().FormatLabel("editor.animUI.keyed", "Keyed at {time} s", localization.Args{"time": fmt.Sprintf("%.4g", w.time)}))
	}
}
