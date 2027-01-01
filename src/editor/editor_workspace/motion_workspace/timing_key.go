package motion_workspace

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// Auto Key changes what a design gesture writes. Pulls remain explicit.
func (w *Workspace) setAutoKey(on bool) {
	w.canvas.autoKey = on
	w.setMode("design")
	if on {
		w.pause()
		w.message(w.messages().Label("editor.motion.autoKeyOnMoveRotateOrScale", "Auto Key on   •   Move, rotate or scale to record the current frame"))
	}
}

func (w *Workspace) sampledValue(id, property string) (any, error) {
	c := &w.canvas
	comp := w.comp
	if w.original != nil && w.proposal == nil {
		comp = w.original
	}
	if c.poseCanvas != comp.Canvas || c.poseTime != w.time {
		pose, err := comp.Canvas.AtTime(w.time)
		if err != nil {
			return nil, err
		}
		c.pose = pose.Snapshot()
		pose.Close()
		c.poseCanvas, c.poseTime = comp.Canvas, w.time
	}
	obj, _ := c.pose[id].(fields)
	if obj == nil {
		return nil, &displayError{fmt.Errorf("no sampled pose for %s", id), func(w *Workspace) string {
			return w.messages().FormatLabel("editor.animUI.motionError.NoSampledPoseForObject", "no sampled pose for {object}", localization.Args{"object": id})
		}}
	}
	// Snapshots use engine floats. The editing layer uses JSON numbers.
	val := obj[property]
	switch property {
	case "position":
		val = matrix.Vec2{obj["x"].(matrix.Float), obj["y"].(matrix.Float)}
	case "scaleX", "scaleY":
		axis := 0
		if property == "scaleY" {
			axis = 1
		}
		val = obj["scale"].(matrix.Vec2)[axis]
	case "number":
		n, err := strconv.ParseFloat(str(obj["text"]), 64)
		if err != nil {
			return nil, errors.New("a counter needs numeric text")
		}
		val = n
	}
	switch v := val.(type) {
	case matrix.Float:
		return float64(v), nil
	case matrix.Vec2:
		return []any{float64(v.X()), float64(v.Y())}, nil
	case fields:
		return nil, errors.New("key a solid color or animate a parent instead")
	case nil:
		return nil, &displayError{fmt.Errorf("%s has no %s", id, property), func(w *Workspace) string {
			return w.messages().FormatLabel("editor.animUI.motionError.ObjectHasNoField", "{object} has no {field}", localization.Args{"object": id, "field": w.motionLabel(property)})
		}}
	}
	return val, nil
}

func keyBound(v any) bool {
	if s, ok := v.(string); ok {
		return strings.HasPrefix(s, "$")
	}
	return mtBind(v) || slices.ContainsFunc(list(v), keyBound)
}

func keyUnbound(v any, params fields) any {
	if s, ok := v.(string); ok && strings.HasPrefix(s, "$") {
		return params[s[1:]]
	}
	if f, ok := v.(fields); ok {
		return params[str(f["param"])]
	}
	if pair, ok := v.([]any); ok {
		out := slices.Clone(pair)
		for i, n := range out {
			out[i] = keyUnbound(n, params)
		}
		return out
	}
	return v
}

func (w *Workspace) unlinkKey(trackID string, index int) error {
	tr := mtFind(w.source, "track", trackID)
	if tr == nil {
		return errors.New("select a track")
	}
	keys := mtKeys(tr)
	if index < 0 || index >= len(keys) {
		return errors.New("unknown key")
	}
	k := maps.Clone(keys[index].(fields))
	if !keyBound(k["time"]) && !keyBound(k["value"]) {
		return errors.New("key is already unbound")
	}
	for _, field := range []string{"time", "value"} {
		k[field] = keyUnbound(k[field], w.comp.Parameters)
	}
	keys[index] = k
	return w.commitKeys([]edit{mtReplaceKeys(tr, keys)}, index)
}

func keyTimeIndex(times []float64, at float64) (int, bool) {
	i, found := slices.BinarySearch(times, at)
	// Relative seconds may differ by rounding after subtracting a non-zero start.
	if !found && i > 0 && math.Abs(times[i-1]-at) < 1e-9 {
		return i - 1, true
	}
	return i, found || i < len(times) && math.Abs(times[i]-at) < 1e-9
}

func (w *Workspace) keyedHere(tr fields) bool {
	t := w.timing.times[str(tr["id"])]
	_, found := keyTimeIndex(t.Keys, w.time-t.Start)
	return found
}

// Match the runtime's latest-started-wins rule, including ties.
func (w *Workspace) trackAt(id, prop string) fields {
	var best fields
	var start float64
	for _, raw := range list(w.source["tracks"]) {
		t := raw.(fields)
		if t["target"] != id || t["unit"] != nil {
			continue
		}
		p := str(t["property"])
		if p != prop && !(p == "position" && (prop == "x" || prop == "y")) && !(p == "scale" && (prop == "scaleX" || prop == "scaleY")) {
			continue
		}
		at := w.timing.times[str(t["id"])].Start
		if best == nil || at <= w.time && (start > w.time || at >= start) || at > w.time && at < start {
			best, start = t, at
		}
	}
	return best
}

func (w *Workspace) keyAt(id, property string, value any) error {
	if err := w.syncTiming(); err != nil {
		return err
	}
	edits, index, err := w.recordKeys(id, property, value, 0)
	if err != nil {
		return err
	}
	return w.commitKeys(edits, index)
}

// Keep an object's existing channel layout. Inspector edits to one axis
// preserve the other sampled axis on a paired track, and canvas drags also
// work on documents authored with independent axes.
func (w *Workspace) recordKeys(id, property string, value any, ordinal int) ([]edit, int, error) {
	s := w.shape(id)
	if s == nil {
		return nil, 0, &displayError{fmt.Errorf("unknown object %q", id), func(w *Workspace) string {
			return w.messages().FormatLabel("editor.animUI.motionError.UnknownObjectObject", "unknown object {object}", localization.Args{"object": fmt.Sprintf("%q", id)})
		}}
	}
	if f := w.trackAt(id, "follow"); f != nil && (property == "position" || property == "x" || property == "y" || property == "rotation" && f["orient"] == true) {
		return nil, 0, errors.New("edit the follow path or animate a parent instead")
	}
	for _, group := range [][3]string{{"position", "x", "y"}, {"scale", "scaleX", "scaleY"}} {
		pair, x, y := group[0], group[1], group[2]
		if property != pair && property != x && property != y {
			continue
		}
		paired := w.trackAt(id, pair) != nil
		split := !paired && (w.trackAt(id, x) != nil || w.trackAt(id, y) != nil)
		if property == pair && split {
			v := list(value)
			if value == nil {
				v = []any{nil, nil}
			}
			if len(v) != 2 {
				return nil, 0, &displayError{fmt.Errorf("%s requires a pair", pair), func(w *Workspace) string {
					return w.messages().FormatLabel("editor.animUI.motionError.FieldRequiresAPair", "{field} requires a pair", localization.Args{"field": w.motionLabel(pair)})
				}}
			}
			left, idx, err := w.recordChannel(id, x, v[0], ordinal)
			if err != nil {
				return nil, 0, err
			}
			right, _, err := w.recordChannel(id, y, v[1], ordinal)
			if err != nil {
				return nil, 0, err
			}
			return []edit{left, right}, idx, nil
		}
		if property != pair && !split {
			if value != nil {
				raw, err := w.sampledValue(id, pair)
				if err != nil {
					return nil, 0, err
				}
				v := list(raw)
				if property == x {
					v[0] = value
				} else {
					v[1] = value
				}
				value = v
			}
			property = pair
		}
		break
	}
	op, index, err := w.recordChannel(id, property, value, ordinal)
	if err != nil {
		return nil, 0, err
	}
	return []edit{op}, index, nil
}

func (w *Workspace) recordChannel(id, property string, value any, ordinal int) (edit, int, error) {
	if tr := w.trackAt(id, property); tr != nil {
		return w.upsertKey(tr, value)
	}
	if err := channelSourceError(w.shape(id), property); err != nil {
		return edit{}, 0, err
	}
	base, err := w.sampledValue(id, property)
	if err != nil {
		return edit{}, 0, err
	}
	if value == nil {
		value = base
	}
	// A first drag away from frame zero must leave a visible starting pose.
	var keys []any
	if w.time > 0 {
		keys = append(keys, fields{"time": 0., "value": base})
	}
	keys = append(keys, fields{"time": w.time, "value": value})
	return edit{Op: "track.add", ID: w.unique(fmt.Sprintf("key%d_%s_", ordinal+1, property)), Values: fields{
		"target": id, "property": property, "keyframes": keys,
	}}, len(keys) - 1, nil
}

// New absolute channels must not silently mask an input or a gradient.
func channelSourceError(s fields, property string) error {
	v := s[property]
	switch property {
	case "position", "follow":
		v = []any{s["x"], s["y"]}
	case "scaleX", "scaleY":
		v = s["scale"]
	case "number":
		v = s["text"]
	case "blur":
		e, _ := s["shadow"].(fields)
		if e == nil {
			e, _ = s["glow"].(fields)
		}
		if e == nil {
			return errors.New("add a shadow or glow before animating blur")
		}
		v = e["blur"]
	case "trimStart", "trimEnd":
		if trim := list(s["trim"]); len(trim) == 2 {
			v = trim[0]
			if property == "trimEnd" {
				v = trim[1]
			}
		}
	case "fill", "stroke":
		if paintKind(v) != "solid" {
			return errors.New("key a solid color or animate a parent instead")
		}
	}
	if keyBound(v) {
		return &displayError{fmt.Errorf("%s uses an input • unlink it or animate a parent group", property), func(w *Workspace) string {
			return w.messages().FormatLabel("editor.animUI.motionError.FieldUsesAnInputUnlinkItOrAnimateA", "{field} uses an input • unlink it or animate a parent group", localization.Args{"field": w.motionLabel(property)})
		}}
	}
	return nil
}

func (w *Workspace) commitKeys(edits []edit, index int) error {
	if len(edits) == 0 {
		return nil
	}
	if w.inspector.editSource || w.canvasBusy() || w.timingBusy() {
		return errors.New("finish the active edit first")
	}
	d, c, err := w.prepare(edits)
	if err != nil {
		return err
	}
	w.install(d, c)
	target := str(mtFind(w.source, "track", edits[0].ID)["target"])
	if !slices.Contains(w.selection, target) {
		w.selectShapes(target)
	}
	w.track = edits[0].ID
	w.timing.previous, w.timing.key = w.track, index
	w.revealTrack()
	return nil
}

func (w *Workspace) keyTrackAt(trackID string, value any) error {
	if err := w.syncTiming(); err != nil {
		return err
	}
	tr := mtFind(w.source, "track", trackID)
	if tr == nil {
		return errors.New("select a track")
	}
	op, index, err := w.upsertKey(tr, value)
	if err != nil {
		return err
	}
	return w.commitKeys([]edit{op}, index)
}

func (w *Workspace) upsertKey(tr fields, value any) (edit, int, error) {
	span := w.timing.times[str(tr["id"])]
	if len(span.Keys) == 0 {
		return edit{}, 0, errors.New("refresh the timeline first")
	}
	at := w.time - span.Start
	index, found := keyTimeIndex(span.Keys, at)
	keys := mtKeys(tr)
	if found {
		old := keys[index].(fields)["value"]
		if value == nil {
			value = old
		} else if keyBound(old) {
			return edit{}, 0, errors.New("key value is parameter driven • edit Inputs or Unlink first")
		}
		return mtKeyEdit(tr, index, "value", value), index, nil
	}
	if value == nil {
		shape := w.comp.Canvas.Find(str(tr["target"]))
		if shape == nil {
			return edit{}, 0, errors.New("missing animated shape")
		}
		var ok bool
		value, ok = shape.SampleChannel(str(tr["property"]), str(tr["unit"]), w.time)
		if !ok {
			return edit{}, 0, errors.New("cannot sample track")
		}
	}
	if at < 0 {
		if mtBoundStart(tr) {
			return edit{}, 0, errors.New("start is parameter driven")
		}
		for i, raw := range keys {
			k := maps.Clone(raw.(fields))
			if keyBound(k["time"]) {
				return edit{}, 0, errors.New("key time is parameter driven")
			}
			k["time"] = span.Keys[i] - at
			keys[i] = k
		}
	}
	k := fields{"time": max(at, 0), "value": value}
	keys = slices.Insert(keys, index, any(k))
	op := mtReplaceKeys(tr, keys)
	if at < 0 && tr["endAt"] == nil {
		if name := str(tr["startAt"]); name != "" {
			op.Values["offset"] = w.time - w.comp.Moments[name]
		} else {
			op.Values["start"] = w.time
		}
	}
	// Extending a linked end shifts its offset, never the earlier keys.
	if at > span.Duration && tr["endAt"] != nil {
		if keyBound(tr["offset"]) {
			return edit{}, 0, errors.New("offset is parameter driven")
		}
		op.Values["offset"] = w.time + span.Spread - w.comp.Moments[str(tr["endAt"])]
	}
	return op, index, nil
}
