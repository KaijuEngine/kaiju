package motion_workspace

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

var errBoundTransform = errors.New("this transform uses a binding • edit the parameter or move a parent group")

// Canvas edits always operate on the authored values. In particular, absolute
// tracks would hide a change to x/y alone, and a line stores both endpoints.
func canvasShiftNumber(raw any, d matrix.Float) (any, error) {
	if raw == nil {
		return float64(d), nil
	}
	n, ok := raw.(float64)
	if !ok {
		return nil, errBoundTransform
	}
	return n + float64(d), nil
}

func canvasShiftValue(prop string, v any, delta matrix.Vec2) (any, error) {
	if prop == "x" {
		return canvasShiftNumber(v, delta.X())
	}
	if prop == "y" {
		return canvasShiftNumber(v, delta.Y())
	}
	pair, ok := v.([]any)
	if !ok || len(pair) != 2 {
		return nil, errBoundTransform
	}
	out := slices.Clone(pair)
	for i := range 2 {
		if delta[i] == 0 {
			continue
		}
		n, err := canvasShiftNumber(out[i], delta[i])
		if err != nil {
			return nil, err
		}
		out[i] = n
	}
	return out, nil
}

// key = -1 translates the whole animation. Otherwise touch just one endpoint.
func canvasMoveTrack(t fields, delta matrix.Vec2, key int) (edit, error) {
	values := fields{}
	e := edit{Op: "track.update", ID: t["id"].(string), Values: values}
	prop, _ := t["property"].(string)
	if prop == "follow" {
		if key >= 0 {
			return edit{}, errors.New("use Design to translate a follow path")
		}
		path, _ := t["path"].([]any)
		next := slices.Clone(path)
		for i, cmd := range path {
			items, ok := cmd.([]any)
			if !ok {
				return edit{}, errBoundTransform
			}
			out := slices.Clone(items)
			for j := 1; j < len(out); j++ {
				val, err := canvasShiftNumber(out[j], delta[(j-1)%2])
				if err != nil {
					return edit{}, err
				}
				out[j] = val
			}
			next[i] = out
		}
		values["path"] = next
	} else if keys, ok := t["keyframes"].([]any); ok {
		next := slices.Clone(keys)
		for i, raw := range keys {
			if key >= 0 && key != i {
				continue
			}
			k := maps.Clone(raw.(fields))
			val, err := canvasShiftValue(prop, k["value"], delta)
			if err != nil {
				return edit{}, err
			}
			k["value"] = val
			next[i] = k
		}
		values["keyframes"] = next
	} else {
		for i, field := range []string{"from", "to"} {
			if key >= 0 && key != i {
				continue
			}
			val, err := canvasShiftValue(prop, t[field], delta)
			if err != nil {
				return edit{}, err
			}
			values[field] = val
		}
	}
	return e, nil
}

func canvasTranslate(s fields, tracks []any, delta matrix.Vec2) ([]edit, error) {
	id := s["id"].(string)
	values := fields{}
	for i, k := range []string{"x", "y"} {
		if delta[i] == 0 {
			continue
		}
		v, err := canvasShiftNumber(s[k], delta[i])
		if err != nil {
			return nil, err
		}
		values[k] = v
		if s["type"] == "line" {
			v, err = canvasShiftNumber(s[k+"2"], delta[i])
			if err != nil {
				return nil, err
			}
			values[k+"2"] = v
		}
	}
	edits := []edit{{Op: "shape.update", ID: id, Values: values}}
	for _, raw := range tracks {
		t := raw.(fields)
		if t["target"] != id || t["unit"] != nil {
			continue
		}
		switch t["property"] {
		case "x", "y", "position", "follow":
			e, err := canvasMoveTrack(t, delta, -1)
			if err != nil {
				return nil, err
			}
			edits = append(edits, e)
		}
	}
	return edits, nil
}

func canvasTransform(s fields, tracks []any, mode string, from, to matrix.Vec2, snap bool) (edit, error) {
	id := s["id"].(string)
	values := fields{}
	for _, raw := range tracks {
		t := raw.(fields)
		if t["target"] != id || t["unit"] != nil {
			continue
		}
		p := t["property"]
		if mode == "scale" && (p == "scale" || p == "scaleX" || p == "scaleY") || mode == "rotation" && (p == "rotation" || p == "follow" && t["orient"] == true) {
			return edit{}, &displayError{fmt.Errorf("%s is animated • edit the track or transform a parent group", mode), func(w *Workspace) string {
				return w.messages().FormatLabel("editor.animUI.motionError.FieldIsAnimatedEditTheTrackOrTransformA", "{field} is animated • edit the track or transform a parent group", localization.Args{"field": w.motionLabel(mode)})
			}}
		}
	}
	if mode == "rotation" {
		angle := matrix.Rad2Deg(matrix.Atan2(to.Y(), to.X()) - matrix.Atan2(from.Y(), from.X()))
		angle = matrix.Mod(angle+540, 360) - 180
		n, err := canvasShiftNumber(s[mode], angle)
		if err != nil {
			return edit{}, err
		}
		if snap {
			n = matrix.Round(n.(float64)/15) * 15
		}
		values[mode] = n
	} else {
		factor := matrix.Clamp(to.Length()/max(from.Length(), .001), .01, 100)
		v := []any{1., 1.}
		if s["scale"] != nil {
			pair, ok := s["scale"].([]any)
			if !ok || len(pair) != 2 {
				return edit{}, errBoundTransform
			}
			v = slices.Clone(pair)
		}
		for i, m := range v {
			n, ok := m.(float64)
			if !ok {
				return edit{}, errBoundTransform
			}
			v[i] = n * float64(factor)
		}
		values[mode] = v
	}
	return edit{Op: "shape.update", ID: id, Values: values}, nil
}

func canvasPull(s fields, tracks []any, id, mode string, delta matrix.Vec2, start, duration float64) (edit, error) {
	from := []any{0., 0.}
	for i, k := range []string{"x", "y"} {
		n, err := canvasShiftNumber(s[k], 0)
		if err != nil {
			return edit{}, err
		}
		from[i] = n
	}
	var previous bool
	for _, raw := range tracks {
		t := raw.(fields)
		if t["target"] != s["id"] || t["unit"] != nil {
			continue
		}
		switch t["property"] {
		case "position":
			previous = true
		case "x", "y", "follow":
			return edit{}, errors.New("position has animated axes or a path • move a parent group instead")
		}
	}
	if previous && mode == "enter" {
		return edit{}, errors.New("position already animated • edit its first key in Motion")
	}
	pulled, err := canvasShiftValue("position", from, delta)
	if err != nil {
		return edit{}, err
	}
	values := fields{"target": s["id"], "property": "position", "from": pulled, "to": from, "start": start, "duration": duration, "ease": "outExpo"}
	if mode == "exit" {
		values["from"], values["to"], values["ease"] = from, pulled, "inCubic"
	}
	return edit{Op: "track.add", ID: id, Values: values}, nil
}
