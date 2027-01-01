package project

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/animation"
	anim "kaijuengine.com/engine_entity_data/engine_entity_data_animation"
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/localization"
)

var animationTypes = []codegen.GeneratedType{
	codegen.GeneratedTypeFromValue(anim.PlayerBindingKey(), anim.AnimationPlayer{}),
	codegen.GeneratedTypeFromValue(anim.ClipBindingKey(), anim.AnimationClip{}),
	codegen.GeneratedTypeFromValue(anim.TargetBindingKey(), anim.AnimationTarget{}),
}

var animationBindings = bindingsByID(animationTypes)

func hasAnimationBindings(raw []byte) bool {
	for key := range animationBindings {
		if bytes.Contains(raw, []byte(key)) {
			return true
		}
	}
	return false
}

// AnimationLoader resolves only real clip IDs, never paths or other content
// types. Keep its cache local to one validation so saving an edit cannot
// leave a stale plan in a subsequent Play or project.validate request.
type AnimationLoader func(id string) (*animation.Plan, error)

func LoadAnimations(files *pfs.FileSystem, cache *db.Cache) AnimationLoader {
	plans := map[string]*animation.Plan{}
	return func(id string) (*animation.Plan, error) {
		if plan := plans[id]; plan != nil {
			return plan, nil
		}
		cc, err := cache.Read(id)
		if err != nil || cc.Missing || cc.Config.Type != "Animation" {
			return nil, fmt.Errorf("missing or incompatible animation asset %q", id)
		}
		raw, err := files.ReadFile(cc.ContentPath())
		if err != nil {
			return nil, err
		}
		plan, err := animation.Decode(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", cc.Path, err)
		}
		plans[id] = plan
		return plan, nil
	}
}

type StageAnimationIssue struct {
	ID, Component, Message string
}

type animationScope struct {
	owner   *stages.EntityDescriptionJson
	player  anim.AnimationPlayer
	clips   []anim.AnimationClip
	targets []anim.AnimationTarget
}

type animationChannel struct {
	id, component, property, axis string
}

type animationCheck struct {
	messages *localization.Messages
	entities map[string]*stages.EntityDescriptionJson
	players  []*animationScope
	autoplay map[animationChannel]string
	issues   []StageAnimationIssue
}

func (c *animationCheck) issue(id, component string, err error) {
	c.issues = append(c.issues, StageAnimationIssue{id, component, err.Error()})
}

// Collect before resolving. A player's slots can target later siblings or
// other roots, and a clip can precede its owning player in the field list.
func (c *animationCheck) collect(list []stages.EntityDescriptionJson, parent *animationScope) {
	m := c.messages
	for i := range list {
		e := &list[i]
		if _, exists := c.entities[e.Id]; exists {
			c.entities[e.Id] = nil
		} else {
			c.entities[e.Id] = e
		}
		scope := parent
		var clip *anim.AnimationClip
		var target *anim.AnimationTarget
		for _, b := range e.DataBinding {
			g := animationBindings[b.RegistraionKey]
			if g == nil {
				continue
			}
			var entry entity_data_binding.EntityDataEntry
			if err := entry.LoadSaved(*g, b.Version, b.Fields, false); err != nil {
				c.issue(e.Id, g.RegisterKey, err)
				continue
			}
			duplicate := false
			switch v := entry.BoundData.(type) {
			case *anim.AnimationPlayer:
				duplicate = scope != parent
				if !duplicate {
					scope = &animationScope{owner: e, player: *v}
					c.players = append(c.players, scope)
				}
			case *anim.AnimationClip:
				duplicate, clip = clip != nil, v
			case *anim.AnimationTarget:
				duplicate, target = target != nil, v
			}
			if duplicate {
				c.issue(e.Id, g.RegisterKey, errors.New(m.FormatLabel("editor.stagecheck.one", "use only one {type} per entity", localization.Args{"type": g.Name})))
			}
		}
		if clip != nil {
			if scope == nil {
				c.issue(e.Id, anim.ClipBindingKey(), errors.New(m.FormatLabel("editor.stagecheck.orphanClip", "clip {clip} has no parent animation player", localization.Args{"clip": fmt.Sprintf("%q", clip.Name)})))
			} else {
				scope.clips = append(scope.clips, *clip)
			}
		}
		if target != nil {
			if scope == nil {
				c.issue(e.Id, anim.TargetBindingKey(), errors.New(m.FormatLabel("editor.stagecheck.orphanTarget", "target {slot} has no parent animation player", localization.Args{"slot": fmt.Sprintf("%q", target.Slot)})))
			} else {
				scope.targets = append(scope.targets, *target)
			}
		}
		c.collect(e.Children, scope)
	}
}

// ValidateAnimationProperties can also check a standalone asset with no
// Stage instance. Bind only explicitly exposed properties and cues.
func ValidateAnimationProperties(plan *animation.Plan, schema func(string) (component_schema.Component, error)) error {
	if plan == nil {
		return fmt.Errorf("missing animation plan")
	}
	return validateClip(plan, plan.Clip(), schema, nil)
}

func validateClip(plan *animation.Plan, clip animation.Clip, schema func(string) (component_schema.Component, error), m *localization.Messages) error {
	for i, track := range clip.Tracks {
		if track.Component == "" {
			continue
		}
		component, err := schema(track.Component)
		if err == nil {
			var field component_schema.Field
			field, err = component.AnimationField(track.Property, track.Axis)
			if err == nil {
				err = animation.ValidateComponentTrack(plan, i, track, field)
			}
		}
		if err != nil {
			if m == nil {
				return fmt.Errorf("track %d (%s.%s): %w", i+1, track.Component, track.Property, err)
			}
			return errors.New(m.FormatLabel("editor.stagecheck.trackError", "track {index} ({channel}): {reason}", localization.Args{"index": i + 1, "channel": track.Component + "." + track.Property, "reason": err.Error()}))
		}
	}
	for i, cue := range clip.Cues {
		component, err := schema(cue.Component)
		if err == nil {
			err = component.ValidateCue(cue.Event, cue.Args)
		}
		if err != nil {
			if m == nil {
				return fmt.Errorf("cue %d (%s.%s): %w", i+1, cue.Component, cue.Event, err)
			}
			return errors.New(m.FormatLabel("editor.stagecheck.cueError", "cue {index} ({channel}): {reason}", localization.Args{"index": i + 1, "channel": cue.Component + "." + cue.Event, "reason": err.Error()}))
		}
	}
	return nil
}

func (c *animationCheck) player(scope *animationScope, load func(string) (animation.Clip, error)) error {
	m := c.messages
	p := scope.player
	if scope.owner.Id == "" || c.entities[scope.owner.Id] == nil {
		return errors.New(m.Label("editor.stagecheck.id", "player requires a unique entity ID"))
	}
	if err := p.Validate(); err != nil {
		switch err.Error() {
		case "animation speed must be positive and at most 1000":
			return errors.New(m.Label("editor.stagecheck.speed", "animation speed must be positive and at most 1000"))
		case "animation start time must be between 0 and 86400 seconds":
			return errors.New(m.Label("editor.stagecheck.startBounds", "animation start time must be between 0 and 86400 seconds"))
		case fmt.Sprintf("invalid playback mode %q", p.Mode):
			return errors.New(m.FormatLabel("editor.stagecheck.playback", "invalid playback mode {mode}", localization.Args{"mode": fmt.Sprintf("%q", p.Mode)}))
		}
		return err
	}
	if len(scope.clips) == 0 {
		return errors.New(m.Label("editor.stagecheck.oneClip", "player requires at least one animation clip"))
	}
	if p.Default == "" {
		p.Default = scope.clips[0].Name
	}
	slots := map[string]*stages.EntityDescriptionJson{"": scope.owner}
	for _, link := range scope.targets {
		slot := animation.NormalizeTarget(link.Slot)
		if slot == "" || strings.TrimSpace(slot) != slot || slots[slot] != nil {
			return errors.New(m.FormatLabel("editor.stagecheck.invalidSlot", "invalid, reserved or duplicate target slot {slot}", localization.Args{"slot": fmt.Sprintf("%q", link.Slot)}))
		}
		e := c.entities[string(link.Target)]
		if link.Target == "" || e == nil {
			return errors.New(m.FormatLabel("editor.stagecheck.missingTarget", "slot {slot} has missing or ambiguous target {target}", localization.Args{"slot": fmt.Sprintf("%q", slot), "target": fmt.Sprintf("%q", link.Target)}))
		}
		if err := checkTarget(e, gameplay.StageReference{Component: link.Component}, m); err != nil {
			return errors.New(m.FormatLabel("editor.stagecheck.slot", "slot {slot}: {reason}", localization.Args{"slot": fmt.Sprintf("%q", slot), "reason": err.Error()}))
		}
		slots[slot] = e
	}
	names := map[string]bool{}
	for _, entry := range scope.clips {
		if entry.Name == "" || strings.TrimSpace(entry.Name) != entry.Name || names[entry.Name] {
			return errors.New(m.FormatLabel("editor.stagecheck.invalidClip", "invalid or duplicate clip name {clip}", localization.Args{"clip": fmt.Sprintf("%q", entry.Name)}))
		}
		names[entry.Name] = true
		if entry.Clip == "" {
			return errors.New(m.FormatLabel("editor.stagecheck.clipAsset", "missing animation asset for clip {clip}", localization.Args{"clip": fmt.Sprintf("%q", entry.Name)}))
		}
		clip, err := load(string(entry.Clip))
		if err != nil {
			return errors.New(m.FormatLabel("editor.stagecheck.clipLoad", "clip {clip} ({asset}): {reason}", localization.Args{"clip": fmt.Sprintf("%q", entry.Name), "asset": entry.Clip, "reason": err.Error()}))
		}
		if entry.Name == p.Default && p.StartTime > clip.Duration {
			return errors.New(m.FormatLabel("editor.stagecheck.start", "start time {start} exceeds duration {duration} of clip {clip}", localization.Args{"start": fmt.Sprintf("%g", p.StartTime), "duration": fmt.Sprintf("%g", clip.Duration), "clip": fmt.Sprintf("%q", entry.Name)}))
		}
		if err := c.channels(scope.owner.Id, slots, clip, p.Autoplay && entry.Name == p.Default); err != nil {
			return errors.New(m.FormatLabel("editor.stagecheck.clip", "clip {clip}: {reason}", localization.Args{"clip": fmt.Sprintf("%q", entry.Name), "reason": err.Error()}))
		}
	}
	if !names[p.Default] {
		return errors.New(m.FormatLabel("editor.stagecheck.default", "unknown default clip {clip}", localization.Args{"clip": fmt.Sprintf("%q", p.Default)}))
	}
	return nil
}

func (c *animationCheck) channels(owner string, slots map[string]*stages.EntityDescriptionJson, clip animation.Clip, autoplay bool) error {
	m := c.messages
	resolve := func(slot, component string) (*stages.EntityDescriptionJson, error) {
		e := slots[animation.NormalizeTarget(slot)]
		if e == nil {
			return nil, errors.New(m.FormatLabel("editor.stagecheck.unbound", "unbound target slot {slot}", localization.Args{"slot": fmt.Sprintf("%q", slot)}))
		}
		// Use the exact schema ID. Only the optional slot constraint accepts
		// Stage Reference aliases such as "camera" or "sound".
		if component == "" {
			return e, nil
		}
		return e, checkTargetKey(e, gameplay.StageReference{Component: component}, component, m)
	}
	claims := map[animationChannel]bool{}
	for i, track := range clip.Tracks {
		e, err := resolve(track.Target, track.Component)
		if err != nil {
			return errors.New(m.FormatLabel("editor.stagecheck.track", "track {index}: {reason}", localization.Args{"index": i + 1, "reason": err.Error()}))
		}
		if track.Component == "" {
			for _, b := range e.DataBinding {
				if b.RegistraionKey == tween.TimelineBindingKey() {
					return errors.New(m.FormatLabel("editor.stagecheck.legacy", "entity {entity} has a legacy transform timeline", localization.Args{"entity": fmt.Sprintf("%q", e.Id)}))
				}
			}
		}
		key := animationChannel{e.Id, track.Component, track.Property, track.Axis}
		if claims[key] {
			return errors.New(m.FormatLabel("editor.stagecheck.tracks", "multiple tracks control {entity} {property}.{axis}", localization.Args{"entity": fmt.Sprintf("%q", e.Id), "property": track.Property, "axis": track.Axis}))
		}
		claims[key] = true
		if other, ok := c.autoplay[key]; autoplay && ok {
			return errors.New(m.FormatLabel("editor.stagecheck.conflict", "autoplay conflicts with player {player} on {entity} {property}.{axis}", localization.Args{"player": fmt.Sprintf("%q", other), "entity": fmt.Sprintf("%q", e.Id), "property": track.Property, "axis": track.Axis}))
		}
	}
	for i, cue := range clip.Cues {
		if _, err := resolve(cue.Target, cue.Component); err != nil {
			return errors.New(m.FormatLabel("editor.stagecheck.cue", "cue {index}: {reason}", localization.Args{"index": i + 1, "reason": err.Error()}))
		}
	}
	if autoplay {
		for key := range claims {
			c.autoplay[key] = owner
		}
	}
	return nil
}

func StageAnimationIssues(s stages.StageJson, bindings ComponentBindings, load AnimationLoader) []StageAnimationIssue {
	return StageAnimationIssuesForDisplay(s, bindings, load, nil)
}

// StageAnimationIssuesForDisplay localizes diagnostics only. Keep entity IDs,
// component keys, clip names and asset references stable for navigation.
func StageAnimationIssuesForDisplay(s stages.StageJson, bindings ComponentBindings, load AnimationLoader, m *localization.Messages) []StageAnimationIssue {
	c := animationCheck{messages: m, entities: map[string]*stages.EntityDescriptionJson{}, autoplay: map[animationChannel]string{}}
	c.collect(s.Entities, nil)
	// Copy the curves and validate component contracts once per asset. Only
	// target resolution and ownership depend on the player instance.
	clips := map[string]animation.Clip{}
	read := func(id string) (animation.Clip, error) {
		if clip, ok := clips[id]; ok {
			return clip, nil
		}
		if load == nil {
			return animation.Clip{}, errors.New(m.Label("editor.stagecheck.loader", "missing animation loader"))
		}
		plan, err := load(id)
		if err != nil {
			if err.Error() == fmt.Sprintf("missing or incompatible animation asset %q", id) {
				return animation.Clip{}, errors.New(m.FormatLabel("editor.stagecheck.missingAsset", "missing or incompatible animation asset {asset}", localization.Args{"asset": fmt.Sprintf("%q", id)}))
			}
			return animation.Clip{}, err
		}
		if plan == nil {
			return animation.Clip{}, errors.New(m.Label("editor.stagecheck.plan", "missing animation plan"))
		}
		clip := plan.Clip()
		if err := validateClip(plan, clip, bindings.ComponentSchema, m); err != nil {
			return animation.Clip{}, err
		}
		clips[id] = clip
		return clip, nil
	}
	for _, scope := range c.players {
		if err := c.player(scope, read); err != nil {
			c.issue(scope.owner.Id, anim.PlayerBindingKey(), err)
		}
	}
	return c.issues
}

func CheckStageAnimations(s stages.StageJson, bindings ComponentBindings, load AnimationLoader) error {
	if issues := StageAnimationIssues(s, bindings, load); len(issues) != 0 {
		first := issues[0]
		return fmt.Errorf("entity %q (%s): %s", first.ID, first.Component, first.Message)
	}
	return nil
}
