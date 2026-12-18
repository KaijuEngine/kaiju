package animation_workspace

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/engine/systems/sequence"
	"kaijuengine.com/matrix"
)

func keyValue(property, text string) any {
	switch property {
	case "sprite.region", "sprite.layer", "sprite.variation", "sprite.material", "sprite.rigClip", "sprite.rigPose", "event", "audio.play":
		return text
	}
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		return text
	}
	return v
}
func controlPoint(text string) (*matrix.Vec3, error) {
	var values []matrix.Float
	if err := json.Unmarshal([]byte(text), &values); err != nil || len(values) != 3 {
		return nil, errors.New("enter a control point as [x,y,z]")
	}
	v := matrix.Vec3(values)
	return &v, nil
}

func putKey(t *sequence.Track, k sequence.Key, remove bool, outgoing, incoming string) error {
	i, found := slices.BinarySearchFunc(t.Keys, k.Time, func(a sequence.Key, time float64) int { return cmp.Compare(a.Time, time) })
	if remove && !found {
		return errors.New("select a key to remove")
	}
	if found {
		k.In = t.Keys[i].In
		if i+1 < len(t.Keys) {
			t.Keys[i+1].In = nil
		}
	}
	if remove {
		if k.In != nil {
			t.Keys[i-1].Interpolation = "linear"
			t.Keys[i-1].Out = nil
		}
		t.Keys = slices.Delete(t.Keys, i, i+1)
		return nil
	}
	if found {
		t.Keys[i] = k
	} else {
		t.Keys = slices.Insert(t.Keys, i, k)
	}
	if k.Interpolation == "bezier" {
		if i+1 >= len(t.Keys) {
			return errors.New("add the next key before setting the Bézier curve")
		}
		out, err := controlPoint(outgoing)
		if err != nil {
			return err
		}
		in, err := controlPoint(incoming)
		if err != nil {
			return err
		}
		t.Keys[i].Out = out
		t.Keys[i+1].In = in
	}
	return nil
}

func (w *Workspace) edit(op string) error {
	w.stop()
	if w.owner == "" {
		return errors.New("select a Stage controller first")
	}
	m := w.manager()
	if err := m.CheckStageReady(); err != nil {
		return err
	}
	e, ok := m.EntityById(w.owner)
	if !ok || rawSequence(e) != w.raw {
		return errors.New("controller changed, refresh before editing")
	}
	history := w.ed.History()
	if history.IsInTransaction() {
		return errors.New("finish the current Stage edit first")
	}
	d := w.snapshot()
	// Work on an independent copy so a rejected edit never leaks into preview.
	raw, err := json.Marshal(w.doc)
	if err != nil {
		return err
	}
	var next sequence.Document
	if err = json.Unmarshal(raw, &next); err != nil {
		return err
	}
	c := &next.Clips[w.clip]
	track := w.track
	remove := false
	var time float64
	switch op {
	case "extract", "nest", "moveChild", "dropChild":
		if err := w.compose(&next, op); err != nil {
			return err
		}
	case "settings", "root":
		if op == "root" {
			next.Root = c.ID
		}
		next.Autoplay = w.el("autoplay").UI.ToCheckbox().IsChecked()
		c.Name = w.input("name")
		c.Mode = w.pick("mode")
		if c.Speed, err = strconv.ParseFloat(w.input("speed"), 64); err != nil {
			return errors.New("enter a positive speed")
		}
		if c.Duration, err = strconv.ParseFloat(w.input("duration"), 64); err != nil {
			return errors.New("enter a duration in seconds")
		}
	default:
		if track < 0 {
			if op != "key" {
				return errors.New("select an existing track")
			}
			track = len(c.Tracks)
			c.Tracks = append(c.Tracks, sequence.Track{Target: w.pick("target"), Property: w.property()})
		}
		t := &c.Tracks[track]
		switch op {
		case "rebind":
			t.Target = w.pick("target")
			t.Property = w.property()
		case "key", "removeKey":
			if op == "key" && (t.Target != w.pick("target") || t.Property != w.property()) {
				return errors.New("choose Rebind track or New track first")
			}
			time, err = strconv.ParseFloat(w.input("time"), 64)
			if err != nil {
				return errors.New("enter key time in seconds")
			}
			k := sequence.Key{Time: time, Value: keyValue(t.Property, w.input("value")), Interpolation: w.pick("curve")}
			if err = putKey(t, k, op == "removeKey", w.input("out"), w.input("in")); err != nil {
				return err
			}
			if time > c.Duration {
				c.Duration = time
			}
		}
		if op == "removeTrack" || len(t.Keys) == 0 {
			c.Tracks = slices.Delete(c.Tracks, track, track+1)
			track = min(track, len(c.Tracks)-1)
			remove = len(c.Tracks) == 0 && len(c.Children) == 0 && len(next.Clips) == 1
		}
	}
	operation := "animation.save_sequence"
	if remove {
		operation = "animation.remove_sequence"
	}
	if _, err = d.Animation(operation, map[string]any{"id": w.owner, "document": next}); err != nil {
		return err
	}
	history.BeginTransaction()
	if err = m.ApplyStage(w.ed.Project(), d.Stage); err != nil {
		history.RollbackTransaction()
		return err
	}
	history.CommitTransaction()
	w.track = track
	index := w.clip
	w.Refresh()
	if index != w.clip && index < len(w.doc.Clips) {
		w.clip = index
		w.showClip()
	}
	if op == "key" && w.track >= 0 {
		i := slices.IndexFunc(w.current().Tracks[w.track].Keys, func(k sequence.Key) bool { return k.Time == time })
		w.selectKey(i, false)
	}
	w.status(fmt.Sprintf("Updated %s. Save Stage to keep changes.", strings.TrimSpace(e.Name())))
	return nil
}
