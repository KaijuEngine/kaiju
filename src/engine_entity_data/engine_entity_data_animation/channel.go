package engine_entity_data_animation

import (
	"errors"
	"fmt"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/animation"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/matrix"
)

// Use the resolved entity, not a slot name, to identify writes. Two slots can
// refer to the same entity. Claims live on the target, never in a global map.
type propertyKey struct{ component, property, axis string }
type claims map[propertyKey]*Player

// ForceCleanup zeroes an Entity after OnDestroy, so IsDestroyed alone
// cannot distinguish a stale pointer from a new occupant of the same address.
type lifetime struct {
	dead   bool
	owners claims
}

func lifetimeOf(e *engine.Entity) *lifetime {
	if data := e.NamedData(claimsKey); len(data) > 0 {
		return data[0].(*lifetime)
	}
	life := &lifetime{owners: make(claims)}
	e.OnDestroy.Add(func() { life.dead = true })
	e.AddNamedData(claimsKey, life)
	return life
}

const claimsKey = "kaiju.animation.owners"

type channel struct {
	entity         *engine.Entity
	key            propertyKey
	owners         claims
	binding        engine.AnimationProperty
	factor, offset float64
	restore        float64
}

func transformBinding(e *engine.Entity, t animation.Track) engine.AnimationProperty {
	axis := strings.IndexByte("xyz", t.Axis[0])
	life := lifetimeOf(e)
	tr := &e.Transform
	get, set := tr.LocalPosition, tr.SetLocalPosition
	switch t.Property {
	case "scale":
		get, set = tr.Scale, tr.SetScale
	case "rotation":
		get, set = tr.Rotation, tr.SetRotation
	}
	return engine.AnimationProperty{
		Read: func() (float64, bool) { return float64(get()[axis]), !life.dead && !e.IsDestroyed() },
		Write: func(v float64) bool {
			if life.dead || e.IsDestroyed() || !(v >= -float64(matrix.FloatMax) && v <= float64(matrix.FloatMax)) {
				return false
			}
			// Preserve unowned axes, including concurrent gameplay changes
			// since the preceding animation update.
			vec := get()
			vec[axis] = matrix.Float(v)
			set(vec)
			return true
		},
	}
}

func bindChannel(e *engine.Entity, plan *animation.Plan, i int, t animation.Track) (channel, error) {
	ch := channel{entity: e, key: propertyKey{t.Component, t.Property, t.Axis}, factor: 1}
	if e == nil {
		return ch, fmt.Errorf("unknown animation target %q", t.Target)
	}
	ch.owners = lifetimeOf(e).owners
	if t.Component == "" {
		if tween.TimelineFor(e) != nil {
			return ch, errors.New("legacy timeline owns the entire transform")
		}
		ch.binding = transformBinding(e, t)
		if t.Mode == "relative" {
			// Resolve the reference just once. Replays, loops and seeking must
			// never apply deltas to the results of an earlier sample.
			base, _ := ch.binding.Read()
			// Another player's autoplay may already have sampled time zero
			// while this Stage is still initializing. Use its pre-play pose.
			if previous := ch.owners[ch.key]; previous != nil {
				for _, held := range previous.active.channels {
					if held.entity == e && held.key == ch.key {
						base = held.restore
						break
					}
				}
			}
			if t.Property == "scale" {
				ch.factor = base
			} else {
				ch.offset = base
			}
		}
		lo, hi := plan.Range(i)
		for _, v := range []float64{lo, hi} {
			x := v*ch.factor + ch.offset
			if !(x >= -float64(matrix.FloatMax) && x <= float64(matrix.FloatMax)) {
				return ch, errors.New("transform curve exceeds matrix precision")
			}
		}
	} else {
		b, err := engine.BindAnimationProperty(e, t.Component, t.Property, t.Axis)
		if err != nil {
			return ch, err
		}
		if err = animation.ValidateComponentTrack(plan, i, t, b.Field); err != nil {
			return ch, err
		}
		ch.binding = b
	}
	return ch, nil
}

type boundCue struct {
	time   float64
	target *engine.Entity
	invoke func() bool
}

type boundClip struct {
	name     string
	plan     *animation.Plan
	duration float64
	channels []channel
	cues     []boundCue
}

func bindClip(h *engine.Host, targets map[string]*engine.Entity, name string, plan *animation.Plan) (*boundClip, error) {
	clip := plan.Clip()
	if clip.Duration <= 0 {
		return nil, errors.New("uncompiled animation plan")
	}
	b := &boundClip{name: name, plan: plan, duration: clip.Duration}
	type address struct {
		*engine.Entity
		propertyKey
	}
	seen := make(map[address]bool)
	for i, t := range clip.Tracks {
		ch, err := bindChannel(targets[t.Target], plan, i, t)
		if err != nil {
			return nil, fmt.Errorf("track %d (%s.%s): %w", i, t.Property, t.Axis, err)
		}
		id := address{ch.entity, ch.key}
		if seen[id] {
			return nil, fmt.Errorf("track %d aliases a channel on %q", i, ch.entity.Name())
		}
		seen[id] = true
		b.channels = append(b.channels, ch)
	}
	for i, c := range clip.Cues {
		target := targets[c.Target]
		if target == nil {
			return nil, fmt.Errorf("cue %d: unknown animation target %q", i, c.Target)
		}
		invoke, err := engine.BindAnimationCue(engine.Context{Host: h, Entity: target}, c.Component, c.Event, c.Args)
		if err != nil {
			return nil, fmt.Errorf("cue %d (%s): %w", i, c.Event, err)
		}
		b.cues = append(b.cues, boundCue{c.Time, target, invoke})
	}
	return b, nil
}

func (b *boundClip) apply(time float64) error {
	for i, ch := range b.channels {
		value := ch.offset + ch.factor*b.plan.Sample(i, time)
		if !ch.binding.Write(value) {
			return fmt.Errorf("animation %q lost channel %s on %q", b.name, strings.TrimSuffix(ch.key.property+"."+ch.key.axis, "."), ch.entity.Name())
		}
	}
	return nil
}
