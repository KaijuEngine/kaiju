package motion_workspace

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/localization"
)

func mtFind(doc fields, kind, id string) fields {
	for _, raw := range list(doc[kind+"s"]) {
		if f := raw.(fields); f["id"] == id {
			return f
		}
	}
	return nil
}

func mtBind(v any) bool { _, ok := v.(fields); return ok }

func mtValue(v any) string {
	if p, ok := v.(fields); ok {
		return "$" + str(p["param"])
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}
func mtParse(s string) (any, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "$") {
		return fields{"param": s[1:]}, nil
	}
	if strings.HasPrefix(s, "#") {
		return s, nil
	}
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return nil, fmt.Errorf("use a number, [x,y], #hex or $parameter")
	}
	return v, nil
}

func mtNumber(s string) (float64, error) {
	n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return 0, fmt.Errorf("enter non-negative seconds")
	}
	return n, nil
}

func mtKeys(tr fields) []any {
	if keys := list(tr["keyframes"]); len(keys) > 0 {
		return slices.Clone(keys)
	}
	return []any{fields{"time": 0.0, "value": tr["from"]}, fields{"time": tr["duration"], "value": tr["to"]}}
}

func mtUpdate(kind string, item, values fields, unset ...string) edit {
	return edit{Op: kind + ".update", ID: str(item["id"]), Values: values, Unset: unset}
}

func mtReplaceKeys(tr fields, keys []any) edit {
	return mtUpdate("track", tr, fields{"keyframes": keys}, "from", "to", "duration")
}

func mtKeyEdit(tr fields, idx int, field string, value any) edit {
	if tr["keyframes"] == nil {
		switch field {
		case "value":
			return mtUpdate("track", tr, fields{[]string{"from", "to"}[idx]: value})
		case "time":
			return mtUpdate("track", tr, fields{"duration": value})
		case "ease":
			return mtUpdate("track", tr, fields{"ease": value})
		}
	}
	keys := mtKeys(tr)
	key := maps.Clone(keys[idx].(fields))
	key[field] = value
	keys[idx] = key
	return mtReplaceKeys(tr, keys)
}

func mtStretch(tr fields, timing motiondoc.TrackTiming, duration float64) (edit, error) {
	if timing.Duration <= 0 {
		return edit{}, fmt.Errorf("add a second key to set the duration")
	}
	if keyBound(tr["duration"]) {
		return edit{}, fmt.Errorf("duration is parameter driven")
	}
	if tr["keyframes"] == nil {
		return mtUpdate("track", tr, fields{"duration": duration}), nil
	}
	keys := mtKeys(tr)
	for i, k := range keys {
		val := maps.Clone(k.(fields))
		if keyBound(val["time"]) {
			return edit{}, fmt.Errorf("key time is parameter driven")
		}
		val["time"] = timing.Keys[i] / timing.Duration * duration
		keys[i] = val
	}
	return mtReplaceKeys(tr, keys), nil
}

// Ordinary movement changes an anchored item's offset. Only an explicit
// relink (including dropping an endpoint on a moment) replaces that link.
func mtMove(kind string, item fields, start, span float64, moments map[string]float64) (edit, error) {
	field := "time"
	if kind == "track" {
		field = "start"
	}
	for _, key := range []string{"at", "startAt", "endAt"} {
		if id := str(item[key]); id != "" {
			if key == "endAt" {
				start += span
			}
			start -= moments[id]
			field = "offset"
			break
		}
	}
	if keyBound(item[field]) {
		return edit{}, &displayError{fmt.Errorf("%s is parameter driven", field), func(w *Workspace) string {
			return w.messages().FormatLabel("editor.animUI.motionError.FieldIsParameterDriven", "{field} is parameter driven", localization.Args{"field": w.motionLabel(field)})
		}}
	}
	return mtUpdate(kind, item, fields{field: start}), nil
}

func mtBoundStart(item fields) bool {
	return keyBound(item["time"]) || keyBound(item["start"]) || keyBound(item["offset"])
}

func mtLink(kind string, item fields, link string, at float64) edit {
	absolute := "time"
	slots := []string{"time", "at", "offset"}
	if kind == "track" {
		absolute = "start"
		slots = []string{"start", "startAt", "endAt", "offset"}
	}
	values := fields{absolute: at}
	if key, id, ok := strings.Cut(link, "/"); ok {
		values = fields{key: id}
	}
	return mtUpdate(kind, item, values, slices.DeleteFunc(slots, func(k string) bool { return values[k] != nil })...)
}

// Spread a selection in pick order while retaining the relative timing of
// all channels on each object, including any intervals before a moment.
func mtDistribute(tracks []any, selection []string, times map[string]motiondoc.TrackTiming, moments map[string]float64, spread float64) ([]edit, error) {
	first := map[string]float64{}
	for _, v := range tracks {
		tr := v.(fields)
		target := str(tr["target"])
		start := times[str(tr["id"])].Start
		if n, ok := first[target]; !ok || start < n {
			first[target] = start
		}
	}
	origin := math.Inf(1)
	for _, id := range selection {
		a, ok := first[id]
		if !ok {
			return nil, &displayError{fmt.Errorf("animate %s before spreading objects", id), func(w *Workspace) string {
				return w.messages().FormatLabel("editor.animUI.motionError.AnimateObjectBeforeSpreadingObjects", "animate {object} before spreading objects", localization.Args{"object": id})
			}}
		}
		origin = min(origin, a)
	}
	delta := map[string]float64{}
	for i, id := range selection {
		delta[id] = origin + spread*float64(i)/float64(len(selection)-1) - first[id]
	}
	var edits []edit
	for _, v := range tracks {
		tr := v.(fields)
		if n, ok := delta[str(tr["target"])]; ok {
			t := times[str(tr["id"])]
			e, err := mtMove("track", tr, t.Start+n, t.Duration+t.Spread, moments)
			if err != nil {
				return nil, err
			}
			edits = append(edits, e)
		}
	}
	return edits, nil
}

func mtUnit(tr, shape fields, unit string, spread float64) (edit, error) {
	unit, reverse := strings.CutSuffix(unit, "-reverse")
	if unit == "whole" {
		unit = ""
	}
	if unit != "" && shape["type"] != "text" {
		return edit{}, fmt.Errorf("select text to spread letters or words")
	}
	values := fields{"unit": unit, "spread": spread}
	unset := []string{"stagger"}
	if reverse {
		values["reverse"] = true
	} else {
		unset = append(unset, "reverse")
	}
	if unit == "" {
		values = fields{}
		unset = []string{"stagger", "unit", "spread", "reverse"}
	}
	if keyBound(tr["spread"]) || keyBound(tr["stagger"]) {
		return edit{}, fmt.Errorf("spread is parameter driven")
	}
	// Individual letter translations are offsets in Motion. Whole-object
	// translations are absolute. Convert coordinates without moving the art.
	if (unit == "") != (tr["unit"] == nil) && (tr["property"] == "position" || tr["property"] == "x" || tr["property"] == "y") {
		keys := mtKeys(tr)
		for i, raw := range keys {
			k := maps.Clone(raw.(fields))
			val := []any{k["value"]}
			axes := []string{str(tr["property"])}
			if tr["property"] == "position" {
				val = slices.Clone(list(k["value"]))
				axes = []string{"x", "y"}
			}
			for j, axis := range axes {
				if j >= len(val) {
					return edit{}, fmt.Errorf("cannot convert bound position")
				}
				v, ok := val[j].(float64)
				base, _ := shape[axis].(float64)
				if !ok || keyBound(shape[axis]) {
					return edit{}, fmt.Errorf("cannot convert bound position")
				}
				if unit != "" {
					base = -base
				}
				val[j] = v + base
			}
			k["value"] = val[0]
			if len(val) == 2 {
				k["value"] = val
			}
			keys[i] = k
		}
		if tr["keyframes"] == nil {
			values["from"], values["to"] = keys[0].(fields)["value"], keys[1].(fields)["value"]
		} else {
			values["keyframes"] = keys
		}
	}
	return mtUpdate("track", tr, values, unset...), nil
}

func mtNewTrack(shape fields, prop string, start float64) fields {
	defaults := func(key string, v any) any {
		if shape[key] != nil {
			return shape[key]
		}
		return v
	}
	var from, to any = 0.0, 1.0
	switch prop {
	case "x", "y", "tracking", "width", "height", "radius", "size", "strokeWidth":
		to = defaults(prop, 100.0)
	case "position":
		x, y := defaults("x", 0.), defaults("y", 0.)
		from = []any{x, y}
		to = []any{x, y}
		if n, ok := x.(float64); ok {
			to = []any{n + 100, y}
		}
	case "pivot":
		from = []any{0.0, 0.0}
		to = defaults("pivot", []any{.5, .5})
	case "scale":
		from = []any{.8, .8}
		to = defaults("scale", []any{1.0, 1.0})
	case "rotation":
		to = 360.0
	case "stroke", "fill":
		from, to = "#63E5CE", "#FFFFFF"
	case "number":
		to = 100.0
	case "blur":
		to = 12.0
	}
	tr := fields{"target": shape["id"], "property": prop, "from": from, "to": to, "start": start, "duration": .5, "ease": "outCubic"}
	if prop == "follow" {
		tr["path"] = []any{[]any{"M", 0, 0}, []any{"L", defaults("x", 100), defaults("y", 100)}}
	}
	return tr
}
