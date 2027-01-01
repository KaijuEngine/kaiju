package motion_workspace

import (
	"fmt"
	"strconv"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// Presets create ordinary tracks at the playhead. Never mask an existing
// channel or silently replace a parameter with its sampled default.
func (w *Workspace) animationPreset(name string) error {
	s, id := w.subject()
	if len(w.selection) != 1 {
		return fmt.Errorf("select one object to animate")
	}
	t := fields{"target": id, "start": w.time, "duration": 0.6, "ease": "outCubic"}
	var property string
	var from, to any
	var err error
	sample := func(k string) any {
		if err != nil {
			return nil
		}
		if keyBound(s[k]) {
			err = &displayError{fmt.Errorf("%s uses an input • unlink it or animate a parent group", k), func(w *Workspace) string {
				return w.messages().FormatLabel("editor.animUI.motionError.FieldUsesAnInputUnlinkItOrAnimateA", "{field} uses an input • unlink it or animate a parent group", localization.Args{"field": w.motionLabel(k)})
			}}
			return nil
		}
		var value any
		value, err = w.sampledValue(id, k)
		return value
	}
	switch name {
	case "move", "slideIn", "slideOut":
		property = "position"
		x, y := sample("x"), sample("y")
		if err != nil {
			return err
		}
		width, _ := w.comp.Canvas.Size()
		d := float64(width) * .18
		if x.(float64) > float64(width)/2 {
			d = -d
		}
		from, to = []any{x, y}, []any{x.(float64) + d, y}
		if name == "slideIn" {
			from, to = to, from
		}
		if name == "slideOut" {
			t["ease"] = "inCubic"
			to = []any{x.(float64) - d, y}
		}
	case "fade":
		property = "opacity"
		from, to = 0, sample("opacity")
	case "scale", "pop":
		property = "scale"
		to = sample(property)
		if err != nil {
			return err
		}
		scale := func(n float64) []any {
			v := to.([]any)
			return []any{v[0].(float64) * n, v[1].(float64) * n}
		}
		from = scale(.5)
		if name == "pop" {
			from = scale(.05)
			t["ease"] = "outBack"
			t["duration"] = .45
		}
	case "rotate":
		property = "rotation"
		from = sample(property)
		if err == nil {
			to = from.(float64) + 360
		}
	default:
		return &displayError{fmt.Errorf("unknown animation preset %q", name), func(w *Workspace) string {
			return w.messages().FormatLabel("editor.animUI.motionError.UnknownAnimationPresetName", "unknown animation preset {name}", localization.Args{"name": fmt.Sprintf("%q", name)})
		}}
	}
	if err != nil {
		return err
	}
	channels := []string{property}
	switch property {
	case "position":
		channels = []string{"x", "y", "follow"}
	case "scale":
		channels = []string{"scaleX", "scaleY"}
	}
	for _, k := range channels {
		if owner := w.trackAt(id, k); owner != nil {
			return &displayError{fmt.Errorf("%s already animated by %s • edit its keys or animate a parent", k, str(owner["id"])), func(w *Workspace) string {
				return w.messages().FormatLabel("editor.animUI.motionError.FieldAlreadyAnimatedByTrackEditItsKeysOr", "{field} already animated by {track} • edit its keys or animate a parent", localization.Args{"field": w.motionLabel(k), "track": str(owner["id"])})
			}}
		}
	}
	t["property"], t["from"], t["to"] = property, from, to
	track := w.unique(name)
	if err := w.commitObjectEdit([]edit{{Op: "track.add", ID: track, Values: t}}); err != nil {
		return err
	}
	w.track = track
	w.message(w.messages().FormatLabel("editor.animUI.added", "Added {track}   •   Play to preview or drag its endpoints below", localization.Args{"track": track}))
	return nil
}

func animatedField(s fields, k string) bool {
	switch k {
	case "x", "y", "rotation", "scale", "pivot", "opacity", "size", "tracking", "strokeWidth", "trimStart", "trimEnd", "blur":
		return true
	case "text":
		_, err := strconv.ParseFloat(str(s["text"]), 64)
		return err == nil
	case "width", "height":
		return s["type"] != nil
	case "radius":
		return s["type"] != "arc"
	case "fill", "stroke":
		return paintKind(s[k]) == "solid"
	}
	return false
}

func (w *Workspace) fieldTrack(id, key string) fields {
	if key == "text" {
		return w.trackAt(id, "number")
	}
	if key == "scale" {
		if tr := w.trackAt(id, "scaleX"); tr != nil {
			return tr
		}
		return w.trackAt(id, "scaleY")
	}
	if key == "x" || key == "y" {
		if tr := w.trackAt(id, "follow"); tr != nil {
			return tr
		}
	}
	return w.trackAt(id, key)
}

func (w *Workspace) keyField(e *element) {
	n := indexOfRow(e)
	if n >= len(w.inspector.keys) {
		return
	}
	key := w.inspector.keys[n]
	if key == "text" {
		key = "number"
	}
	_, id := w.subject()
	if err := w.keyAt(id, key, nil); err != nil {
		w.message(w.errorText(err))
	}
}

func (w *Workspace) writeProperty(key string, val any) {
	s, id := w.subject()
	if id != "" && animatedField(s, key) {
		owner := w.fieldTrack(id, key)
		if owner != nil || w.canvas.autoKey && val != nil && key != "text" {
			if key == "text" {
				n, err := strconv.ParseFloat(str(val), 64)
				if err != nil {
					w.message(w.messages().Label("editor.motion.thisTextIsDrivenByANumber", "This text is driven by a number track • enter a number or remove the track"))
					w.refresh()
					return
				}
				key, val = "number", n
			}
			if owner != nil && (!w.canvas.autoKey && !w.keyedHere(owner) || val == nil) {
				w.track = str(owner["id"])
				w.refresh()
				w.message(w.messages().FormatLabel("editor.animUI.drivenTip", "Driven by {track}   •   Click +K to insert a key here or enable Auto Key", localization.Args{"track": w.track}))
				return
			}
			if err := w.keyAt(id, key, val); err != nil {
				w.message(w.errorText(err))
				w.refresh()
			}
			return
		}
	}
	if w.apply(w.propertyEdit(key, val)) {
		w.message(w.messages().FormatLabel("editor.animUI.updated", "Updated {field}", localization.Args{"field": w.motionLabel(key)}))
	}
}

func pairDefault(key string) []any {
	switch key {
	case "pivot":
		return []any{0, 0}
	case "scale":
		return []any{1, 1}
	}
	return nil
}

func (w *Workspace) updateInspectorPose() {
	i := &w.inspector
	if w.Doc == nil || i.page != "properties" || i.detail != "" || i.editSource || i.poseTime == w.time || w.IsFocusedOnInput() || w.canvasBusy() || len(w.selection) == 0 {
		return
	}
	if w.playing && matrix.Abs(matrix.Float(w.time-i.poseTime)) < .08 {
		return
	}
	s, id := w.subject()
	if id != i.poseID {
		return
	}
	for n, key := range i.keys {
		if animatedField(s, key) {
			w.showPose(n, key, s, id)
		}
	}
	i.poseTime = w.time
}

func (w *Workspace) showPose(index int, key string, s fields, id string) {
	k := strconv.Itoa(index)
	v := inspectorValue(s, key)
	if id != "" && animatedField(s, key) {
		owner := w.fieldTrack(id, key)
		icon := "+K"
		title := w.messages().FormatLabel("editor.animUI.keyField", "Key {field} at the playhead", localization.Args{"field": w.motionLabel(key)})
		if owner != nil {
			if sample, err := w.sampledValue(id, key); err == nil {
				v = sample
			}
			title = w.messages().FormatLabel("editor.animUI.driver", "Driven by {track} • {action}", localization.Args{"track": str(owner["id"]), "action": title})
			if w.keyedHere(owner) {
				icon = "K"
			}
		}
		w.label("moDiamond"+k, icon)
		w.el("moDiamond"+k).SetAttribute("title", title)
	}
	if pair := pairDefault(key); pair != nil {
		if a := list(v); len(a) == 2 {
			pair = a
		}
		w.setInput("propValue"+k, fieldText(pair[0]))
		w.setInput("propPair"+k, fieldText(pair[1]))
	} else {
		w.setInput("propValue"+k, fieldText(v))
	}
	if fieldType(key) == "color" {
		w.swatch("color"+k, v)
	}
}

func (w *Workspace) swatch(id string, v any) {
	if b, ok := v.(fields); ok {
		v = w.comp.Parameters[str(b["param"])]
	}
	c, err := matrix.ColorFromHexString(str(v))
	if err != nil || c.A() == 0 {
		c = matrix.ColorWhite()
	}
	w.el(id).UI.ToPanel().SetColor(c)
}
