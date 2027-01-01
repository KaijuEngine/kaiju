package animation_workspace

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
)

// The destination controls are independent of the current pose target.
// Picking a destination must not deselect the track being moved.
type rebindState struct {
	channels []animation.Track
	first    *Target
	source   int
}

func (w *Workspace) pickRebindSource(e *document.Element) {
	i, err := strconv.Atoi(e.UI.ToSelect().Value())
	if err != nil || i == w.selected {
		return
	}
	w.timeline.sel = timelineSelection{}
	w.selectTrack(i)
	w.refreshRebind()
}

func (w *Workspace) refreshRebind() {
	state := &w.inspector.rebind
	tracks := w.model.Clip().Tracks
	var first *Target
	if len(w.targets) > 0 {
		first = &w.targets[0]
	}
	// Keep unfinished destination choices across scrubs and value edits.
	changed := state.channels == nil || !slices.EqualFunc(state.channels, tracks, func(a, b animation.Track) bool {
		return matchesChannel(a, b) && a.Mode == b.Mode
	})
	if !changed && first == state.first && state.source == w.selected {
		return
	}
	source := w.el("rebindSource").UI.ToSelect()
	if changed {
		source.ClearOptions()
		state.channels = make([]animation.Track, len(tracks))
		for i, t := range tracks {
			t.Keys = nil
			state.channels[i] = t
			source.AddOption(fmt.Sprintf("%d  %s", i, w.timelineTrackLabel(t)), strconv.Itoa(i))
		}
	}
	state.source = w.selected
	source.PickOptionWithoutEvent(w.selected)
	source.SetDisabled(len(tracks) == 0)
	if len(tracks) == 0 {
		source.Caption().SetText(w.messages().Label("editor.anim.noTracksYet", "No tracks yet"))
	} else if w.selected < 0 {
		source.Caption().SetText(w.messages().Label("editor.anim.chooseATrack", "Choose a track"))
	}
	target := w.el("rebindTarget").UI.ToSelect()
	if first != state.first || changed {
		state.first = first
		target.ClearOptions()
		for _, t := range w.targets {
			name := t.Slot
			if name == "" {
				name = w.messages().Label("editor.animUI.self", "Self")
			}
			target.AddOption(name, t.Slot)
		}
	}
	index := -1
	if w.selected >= 0 && w.selected < len(tracks) {
		ch := tracks[w.selected]
		index = slices.IndexFunc(w.targets, func(t Target) bool { return t.Slot == ch.Target })
		w.el("rebindMode").UI.ToSelect().PickOptionByLabelWithoutEvent(ch.Mode)
	}
	target.PickOptionWithoutEvent(index)
	target.SetDisabled(w.selected < 0)
	if w.selected >= 0 && index < 0 {
		target.Caption().SetText(w.messages().Label("editor.anim.chooseATarget", "Choose a target"))
	}
	w.refreshRebindFields()
}

func rebindFieldName(t animation.Track) string {
	name := t.Property
	if t.Component != "" {
		name = t.Component + "." + name
	}
	if t.Axis != "" {
		name += "." + t.Axis
	}
	return name
}

func (w *Workspace) rebindDestination() *Target {
	picker := w.el("rebindTarget").UI.ToSelect()
	if picker.Name() == "" {
		return nil
	}
	for i := range w.targets {
		if w.targets[i].Slot == picker.Value() {
			return &w.targets[i]
		}
	}
	return nil
}

func (w *Workspace) refreshRebindFields() {
	picker := w.el("rebindField").UI.ToSelect()
	old := picker.Value()
	picker.ClearOptions()
	t := w.rebindDestination()
	if t != nil && w.selected >= 0 && w.selected < len(w.model.Clip().Tracks) {
		for _, f := range t.Fields {
			ch := f.Channel
			ch.Target = ""
			picker.AddOption(w.timelineTrackLabel(ch), rebindFieldName(ch))
		}
		picker.PickOptionByLabelWithoutEvent(rebindFieldName(w.model.Clip().Tracks[w.selected]))
		if old != "" && t.Slot != w.model.Clip().Tracks[w.selected].Target {
			picker.PickOptionByLabelWithoutEvent(old)
		}
	}
	picker.SetDisabled(t == nil)
	if t != nil && picker.Value() == "" {
		picker.Caption().SetText(w.messages().Label("editor.anim.chooseAChannel", "Choose a channel"))
	}
	w.refreshRebindMode()
}

func (w *Workspace) rebindChannel() (animation.Track, bool) {
	if t := w.rebindDestination(); t != nil {
		field := w.el("rebindField").UI.ToSelect().Value()
		for _, f := range t.Fields {
			if rebindFieldName(f.Channel) == field {
				return f.Channel, true
			}
		}
	}
	return animation.Track{}, false
}

func (w *Workspace) refreshRebindMode() {
	dst, ok := w.rebindChannel()
	mode := w.el("rebindMode").UI.ToSelect()
	if dst.Component != "" {
		mode.PickOptionByLabelWithoutEvent("absolute")
	}
	mode.SetDisabled(!ok || dst.Component != "")
	w.el("rebindTrack").UI.SetDisabled(!ok)
}

func (w *Workspace) rebindTrack() {
	dst, ok := w.rebindChannel()
	if !ok {
		w.message(w.messages().Label("editor.anim.chooseATrackTargetAndChannel", "Choose a track, target and channel"))
		return
	}
	dst.Mode = w.el("rebindMode").UI.ToSelect().Value()
	ops, err := w.rebindOps(w.selected, dst, w.ed.Project().ComponentSchema)
	if err != nil {
		w.fail(err)
		return
	}
	if w.edit(ops...) {
		w.selectTrack(w.selected)
		w.message(w.messages().FormatLabel("editor.animUI.rebound", "Rebound to {channel} with the original key values", localization.Args{"channel": w.timelineTrackLabel(dst)}))
	}
}

// Move the curve as-is. Crossing cues follow that curve, but the receiving
// entity and its event stay unchanged. The document checks locks, protected
// keys and destination collisions before applying the entire transaction.
func (w *Workspace) rebindOps(i int, dst animation.Track, schema func(string) (component_schema.Component, error)) ([]animationdoc.Op, error) {
	c := w.model.Clip()
	if i < 0 || i >= len(c.Tracks) {
		return nil, errors.New("select a track first")
	}
	src := c.Tracks[i]
	if matchesChannel(src, dst) && src.Mode == dst.Mode {
		return nil, errors.New("choose a different destination or mode")
	}
	// Distinct slot names can still resolve to the same Stage entity.
	// Ordinary duplicate channels are rejected by the clip compiler.
	if id := w.links[dst.Target]; id != "" {
		for j, other := range c.Tracks {
			if j != i && other.Target != dst.Target && w.links[other.Target] == id &&
				other.Component == dst.Component && other.Property == dst.Property && other.Axis == dst.Axis {
				return nil, &displayError{fmt.Errorf("track %d already controls this channel through another target", j), func(w *Workspace) string {
					return w.messages().FormatLabel("editor.animUI.error.TrackTrackAlreadyControlsThisChannelThroughAnotherTarget", "track {track} already controls this channel through another target", localization.Args{"track": j})
				}}
			}
		}
	}
	dst.Keys = src.Keys
	if dst.Component != "" {
		s, err := schema(dst.Component)
		if err != nil {
			return nil, err
		}
		f, err := s.AnimationField(dst.Property, dst.Axis)
		if err != nil {
			return nil, err
		}
		// No values or slopes change, so the existing plan has the same extrema.
		if err := animation.ValidateComponentTrack(w.model.Plan(), i, dst, f); err != nil {
			return nil, err
		}
	}
	ops := []animationdoc.Op{{Op: "track", Track: i, Channel: dst}}
	for j, q := range c.Cues {
		x := q.Crossing
		if x == nil || x.Target != src.Target || x.Component != src.Component || x.Property != src.Property || x.Axis != src.Axis {
			continue
		}
		next := *x
		next.Target, next.Component, next.Property, next.Axis = dst.Target, dst.Component, dst.Property, dst.Axis
		q.Crossing = &next
		ops = append(ops, animationdoc.Op{Op: "cue", Index: j, Cue: q})
	}
	return ops, nil
}
