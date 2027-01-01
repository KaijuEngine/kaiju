package animation_workspace

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
)

func (w *Workspace) inputText(id string) string {
	return strings.TrimSpace(w.el(id).UI.ToInput().Text())
}
func (w *Workspace) loadAnchor(q animation.Cue) {
	mode, value := "fixed", ""
	if q.Marker != "" {
		mode, value = "marker", q.Marker
	}
	if x := q.Crossing; x != nil {
		mode, value = x.Direction, animNumber(x.Value)
		if mode == "" {
			mode = "either"
		}
		for i, t := range w.model.Clip().Tracks {
			if t.Target == x.Target && t.Component == x.Component && t.Property == x.Property && t.Axis == x.Axis {
				w.el("cueTrack").UI.ToSelect().PickOptionWithoutEvent(i)
			}
		}
	}
	w.el("cueAnchor").UI.ToSelect().PickOptionByLabelWithoutEvent(mode)
	w.setInput("cueThreshold", value)
	w.setInput("cueOffset", animNumber(q.Offset))
}

func (w *Workspace) anchorCue(q *animation.Cue) error {
	mode := w.el("cueAnchor").UI.ToSelect().Value()
	if mode == "" || mode == "fixed" {
		return nil
	}
	if s := w.inputText("cueOffset"); s != "" {
		n, err := animParse(s)
		if err != nil {
			return err
		}
		q.Offset = n
	}
	s := w.inputText("cueThreshold")
	if mode == "marker" {
		if s == "" {
			return fmt.Errorf("enter the marker name")
		}
		q.Marker = s
		return nil
	}
	value, err := animParse(s)
	if err != nil {
		return err
	}
	i, err := strconv.Atoi(w.el("cueTrack").UI.ToSelect().Value())
	if err != nil || i < 0 || i >= len(w.model.Clip().Tracks) {
		return fmt.Errorf("choose a crossing channel")
	}
	t := w.model.Clip().Tracks[i]
	q.Crossing = &animation.Crossing{Target: t.Target, Component: t.Component, Property: t.Property, Axis: t.Axis, Direction: mode, Value: value}
	return nil
}

func trackNumbers(s string) ([]int, error) {
	var result []int
	if s == "" {
		return nil, nil
	}
	for _, p := range strings.Split(s, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 || slices.Contains(result, n) {
			return nil, fmt.Errorf("enter unique track numbers separated by commas")
		}
		result = append(result, n)
	}
	return result, nil
}

func (w *Workspace) applyRecipe(_ *document.Element) {
	op := animationdoc.Op{Op: "recipe", Recipe: w.el("recipe").UI.ToSelect().Value()}
	if op.Recipe == "" {
		op.Recipe = "overshoot"
	}
	if s := w.inputText("recipeAmount"); s != "" {
		n, err := animParse(s)
		if err != nil {
			w.fail(err)
			return
		}
		op.Amount = n
	}
	sel := w.timeline.sel
	switch w.el("recipeScope").UI.ToSelect().Value() {
	case "all":
	case "custom":
		var err error
		op.Tracks, err = trackNumbers(w.inputText("recipeTracks"))
		if err != nil || len(op.Tracks) == 0 {
			w.message(w.messages().Label("editor.anim.enterTheTrackNumbersInOrderStarting", "Enter the track numbers in order, starting at zero"))
			return
		}
		if sel.to > sel.from {
			op.From, op.To = sel.from, sel.to
		}
	case "range":
		if sel.to <= sel.from {
			w.message(w.messages().Label("editor.anim.dragAcrossTimelineLanesToSelectAn", "Drag across timeline lanes to select an interval"))
			return
		}
		op.From, op.To, op.Tracks = sel.from, sel.to, sel.tracks
	default:
		if w.selected < 0 {
			w.message(w.messages().Label("editor.anim.selectATrackFirstOrChooseWhole", "Select a track first, or choose Whole clip"))
			return
		}
		op.Tracks = []int{w.selected}
	}
	if w.edit(op) {
		w.timeline.sel = timelineSelection{}
		w.message(w.messages().FormatLabel("editor.animUI.recipe", "Applied {recipe} as editable keys. Undo restores the previous motion.", localization.Args{"recipe": w.recipeName(op.Recipe)}))
	}
}

func (w *Workspace) protection(kind string) (animationdoc.Op, bool) {
	sel := w.timeline.sel
	op := animationdoc.Op{Op: "protect", Kind: kind, Index: sel.index, Track: w.selected}
	c := w.model.Clip()
	switch kind {
	case "track":
		if op.Track < 0 || op.Track >= len(c.Tracks) {
			return op, false
		}
		op.Protected = !c.Tracks[op.Track].Protected
	case "key":
		k, ok := w.timelineKey()
		if !ok {
			return op, false
		}
		op.Track = sel.index
		op.Index = slices.Index(c.Tracks[sel.index].Keys, k)
		op.Protected = !k.Protected
	case "marker":
		if sel.kind != "marker" || sel.index < 0 || sel.index >= len(c.Markers) {
			return op, false
		}
		op.Protected = !c.Markers[sel.index].Protected
	}
	return op, true
}
func (w *Workspace) warpMarker(_ *document.Element) {
	sel := w.timeline.sel
	if sel.kind != "marker" {
		w.message(w.messages().Label("editor.anim.selectATimelineMarkerFirst", "Select a timeline marker first"))
		return
	}
	t, err := animParse(w.inputText("warpTime"))
	if err != nil {
		w.fail(err)
		return
	}
	if w.edit(animationdoc.Op{Op: "retime", Index: sel.index, To: t}) {
		w.timeline.sel.from, w.timeline.sel.to = t, t
		w.seek(t)
	}
}
