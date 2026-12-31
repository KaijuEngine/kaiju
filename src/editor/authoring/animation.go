package authoring

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/tweening"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/framework"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// Animation edits only a document's private stage. The session is responsible
// for commit, live application, undo, preview and persistence permissions.
func (d *Document) Animation(name string, a map[string]any) (any, error) {
	id, _ := a["id"].(string)
	if ref, ok := a["id"].(args); ok {
		id, _ = ref["id"].(string)
	}
	switch name {
	case "animation.list":
		return d.animations(a)
	case "animation.clips", "animation.morphs":
		return d.meshAnimationData(id, name == "animation.morphs")
	}
	l, err := d.find(id)
	if err != nil {
		return nil, err
	}
	e := l.get()
	index, err := timelineIndex(e)
	if err != nil {
		return nil, err
	}
	if name == "animation.create" {
		if index >= 0 {
			return nil, errors.New("timeline already exists, use animation.set")
		}
	} else if index < 0 {
		return nil, fmt.Errorf("no timeline on %q", e.Name)
	}
	if e.Locked && name != "animation.get" && name != "animation.sample" {
		return nil, fmt.Errorf("entity %q is locked", e.Name)
	}
	if name == "animation.delete" {
		// Allow removal even if the serialized timeline has been damaged.
		e.DataBinding = slices.Delete(e.DataBinding, index, index+1)
		e.RawDataBinding = nil
		return true, nil
	}
	clip := tweening.TransformClip{Name: "Timeline", Mode: "once", Speed: 1, Autoplay: true}
	if index >= 0 {
		clip, err = readTimeline(e.DataBinding[index])
		if err != nil {
			return nil, err
		}
	}
	switch name {
	case "animation.get":
		return animationInfo(e, clip, true), nil
	case "animation.sample", "animation.seek":
		t, err := timelineSeconds(a["time"])
		if err != nil {
			return nil, err
		}
		sampler, err := clip.Compile()
		if err != nil {
			return nil, err
		}
		pose := sampler.Sample(t)
		if name == "animation.seek" {
			e.Position, e.Rotation, e.Scale = pose.Position, pose.Rotation, pose.Scale
		}
		return pose, nil
	case "animation.create", "animation.set":
		err = configureTimeline(&clip, e, a)
	case "animation.keyframe", "animation.remove_keyframe":
		err = editFrame(&clip, e, a, name == "animation.remove_keyframe")
	default:
		return nil, fmt.Errorf("unavailable animation operation %q", name)
	}
	if err != nil {
		return nil, err
	}
	if err = clip.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(clip)
	if err != nil {
		return nil, err
	}
	b := stages.EntityDataBinding{RegistraionKey: tween.TimelineBindingKey(), Fields: args{"Clip": string(raw)}}
	if index < 0 {
		e.DataBinding = append(e.DataBinding, b)
	} else {
		e.DataBinding[index] = b
	}
	e.RawDataBinding = nil
	return animationInfo(e, clip, false), nil
}

func timelineIndex(e *entity) (int, error) {
	key := tween.TimelineBindingKey()
	index := -1
	for i, b := range e.DataBinding {
		if b.RegistraionKey == key {
			if index >= 0 {
				return -1, fmt.Errorf("multiple timelines on %q", e.Name)
			}
			index = i
		}
	}
	return index, nil
}

func readTimeline(b stages.EntityDataBinding) (tweening.TransformClip, error) {
	var clip tweening.TransformClip
	encoded, _ := b.Fields["Clip"].(string)
	if err := json.Unmarshal([]byte(encoded), &clip); err != nil {
		return clip, fmt.Errorf("invalid timeline: %w", err)
	}
	return clip, clip.Validate()
}

func animationInfo(e *entity, c tweening.TransformClip, full bool) args {
	out := args{"id": e.Id, "entity": e.Name, "name": c.Name, "mode": c.Mode, "speed": c.Speed, "autoplay": c.Autoplay, "count": len(c.Keyframes), "duration": c.Duration()}
	if full {
		out["keyframes"] = c.Keyframes
	}
	return out
}
func (d *Document) animations(a args) ([]args, error) {
	q, _ := a["query"].(string)
	limit := 0
	if v, ok := a["limit"]; ok {
		n, err := number(v)
		if err != nil || n <= 0 || n != matrix.Float(int(n)) {
			return nil, errors.New("limit must be a positive integer")
		}
		limit = int(n)
	}
	var err error
	out := []args{}
	visit(&d.Stage.Entities, nil, func(l *location) bool {
		e := l.get()
		var idx int
		idx, err = timelineIndex(e)
		if err != nil {
			return false
		}
		if idx < 0 {
			return true
		}
		var clip tweening.TransformClip
		clip, err = readTimeline(e.DataBinding[idx])
		if err != nil {
			return false
		}
		if matches(q, e.Name) || matches(q, clip.Name) {
			out = append(out, animationInfo(e, clip, false))
		}
		return limit == 0 || len(out) < limit
	})
	return out, err
}

// Each mesh in a set can carry the same embedded clips. Keep the submesh key
// in every result so clients can resolve a unique binding.
func (d *Document) meshAnimationData(id string, morphs bool) ([]args, error) {
	ref := kaiju_mesh.ParseMeshRef(id)
	cc, err := d.asset(ref.Asset, "Mesh")
	if err != nil {
		return nil, err
	}
	if d.Files == nil {
		return nil, errors.New("mesh requires a project filesystem")
	}
	set, err := d.meshSet(cc)
	if err != nil {
		return nil, err
	}
	found := false
	result := []args{}
	for _, m := range set.Meshes {
		if ref.Key != "" && ref.Key != m.Key {
			continue
		}
		found = true
		mesh := kaiju_mesh.MeshRefString(cc.Id(), m.Key)
		if morphs {
			for i, v := range framework.MorphDefaults(m.MorphTargets) {
				result = append(result, args{"mesh": mesh, "index": i + 1, "name": v.Name, "weight": v.Weight})
			}
			continue
		}
		names := kaiju_mesh.ClipNames(m.Animations)
		for i, a := range m.Animations {
			duration := 0.0
			for _, f := range a.Frames {
				duration += float64(f.Time)
			}
			result = append(result, args{"id": cc.Id(), "mesh": mesh, "name": names[i], "frames": len(a.Frames), "duration": duration, "joints": len(m.Joints)})
		}
	}
	if !found {
		return nil, errors.New("mesh not found in asset")
	}
	return result, nil
}

func timelineNumber(v any) (float64, error) {
	switch n := v.(type) {
	case int:
		return float64(n), nil
	case int64:
		return float64(n), nil
	case float32:
		return float64(n), nil
	case float64:
		return n, nil
	}
	return 0, errors.New("expected number")
}
func timelineSeconds(v any) (float64, error) {
	n, err := timelineNumber(v)
	if err != nil || !(n >= 0 && n <= 86400) {
		return 0, errors.New("time must be from 0 to 86400 seconds")
	}
	return n, nil
}

func configureTimeline(c *tweening.TransformClip, e *entity, a args) error {
	for k, v := range a {
		switch k {
		case "id", "keyframes", "duration":
		case "name":
			c.Name, _ = v.(string)
		case "mode":
			c.Mode, _ = v.(string)
		case "speed":
			c.Speed, _ = timelineNumber(v)
		case "autoplay":
			b, ok := v.(bool)
			if !ok {
				return errors.New("autoplay must be a boolean")
			}
			c.Autoplay = b
		default:
			return fmt.Errorf("unknown timeline option %q", k)
		}
	}
	if raw, exists := a["keyframes"]; exists || len(c.Keyframes) == 0 {
		initial := poseKey(e, 0)
		keys := []tweening.TransformKey{}
		if exists {
			list, ok := raw.([]any)
			if !ok || len(list) == 0 || len(list) > tweening.MaxTransformKeys {
				return fmt.Errorf("keyframes must be an array of 1 to %d entries", tweening.MaxTransformKeys)
			}
			for i, item := range list {
				frame, ok := item.(args)
				if !ok {
					return fmt.Errorf("keyframe %d must be a table", i+1)
				}
				t, err := timelineSeconds(frame["time"])
				if err != nil {
					return fmt.Errorf("keyframe %d: %w", i+1, err)
				}
				key := tweening.TransformKey{Time: t, Interpolation: "linear"}
				if t == 0 {
					key = initial
				}
				if err = updateKey(&key, frame); err != nil {
					return fmt.Errorf("keyframe %d: %w", i+1, err)
				}
				keys = append(keys, key)
			}
			slices.SortFunc(keys, func(a, b tweening.TransformKey) int { return cmp.Compare(a.Time, b.Time) })
		}
		if len(keys) == 0 || keys[0].Time > 0 {
			keys = slices.Insert(keys, 0, initial)
		}
		c.Keyframes = keys
	}
	if v, exists := a["duration"]; exists {
		t, err := timelineSeconds(v)
		if err != nil || t == 0 || c.Duration() <= 0 {
			return errors.New("retiming requires positive original and new durations")
		}
		duration := c.Duration()
		for i := range c.Keyframes {
			c.Keyframes[i].Time = c.Keyframes[i].Time / duration * t
		}
	}
	return nil
}

func poseKey(e *entity, t float64) tweening.TransformKey {
	p, r, s := e.Position, e.Rotation, e.Scale
	return tweening.TransformKey{Time: t, Interpolation: "linear", Position: &p, Rotation: &r, Scale: &s}
}

func updateKey(f *tweening.TransformKey, a args) error {
	for k, v := range a {
		switch k {
		case "id", "time":
		case "interpolation":
			f.Interpolation, _ = v.(string)
		case "position", "rotation", "scale":
			p, err := vector(v)
			if err != nil {
				return fmt.Errorf("%s: %w", k, err)
			}
			switch k {
			case "position":
				f.Position = &p
			case "rotation":
				f.Rotation = &p
			case "scale":
				f.Scale = &p
			}
		default:
			return fmt.Errorf("unknown keyframe field %q", k)
		}
	}
	return nil
}

func editFrame(c *tweening.TransformClip, e *entity, a args, remove bool) error {
	t, err := timelineSeconds(a["time"])
	if err != nil {
		return err
	}
	keys := c.Keyframes
	i, found := slices.BinarySearchFunc(keys, t, func(k tweening.TransformKey, t float64) int { return cmp.Compare(k.Time, t) })
	// Decimal times such as 0.1+0.2 should address an existing 0.3 key.
	if !found {
		if i > 0 && math.Abs(keys[i-1].Time-t) < 1e-9 {
			i--
			found = true
		} else if i < len(keys) && math.Abs(keys[i].Time-t) < 1e-9 {
			found = true
		}
	}
	if remove {
		if !found {
			return errors.New("no keyframe at this time")
		}
		if i == 0 {
			return errors.New("cannot remove the initial pose")
		}
		c.Keyframes = slices.Delete(keys, i, i+1)
		return nil
	}
	k := tweening.TransformKey{Time: t, Interpolation: "linear"}
	if found {
		k = keys[i]
	}
	if a["position"] == nil && a["rotation"] == nil && a["scale"] == nil && (!found || a["interpolation"] == nil) {
		captured := poseKey(e, k.Time)
		captured.Interpolation = k.Interpolation
		k = captured
	}
	if err := updateKey(&k, a); err != nil {
		return err
	}
	if found {
		keys[i] = k
	} else {
		c.Keyframes = slices.Insert(keys, i, k)
	}
	return nil
}
