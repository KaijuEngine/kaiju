package project

import (
	"bytes"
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
				c.issue(e.Id, g.RegisterKey, fmt.Errorf("use only one %s per entity", g.Name))
			}
		}
		if clip != nil {
			if scope == nil {
				c.issue(e.Id, anim.ClipBindingKey(), fmt.Errorf("clip %q has no parent animation player", clip.Name))
			} else {
				scope.clips = append(scope.clips, *clip)
			}
		}
		if target != nil {
			if scope == nil {
				c.issue(e.Id, anim.TargetBindingKey(), fmt.Errorf("target %q has no parent animation player", target.Slot))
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
	return validateClip(plan, plan.Clip(), schema)
}

func validateClip(plan *animation.Plan, clip animation.Clip, schema func(string) (component_schema.Component, error)) error {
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
			return fmt.Errorf("track %d (%s.%s): %w", i+1, track.Component, track.Property, err)
		}
	}
	for i, cue := range clip.Cues {
		component, err := schema(cue.Component)
		if err == nil {
			err = component.ValidateCue(cue.Event, cue.Args)
		}
		if err != nil {
			return fmt.Errorf("cue %d (%s.%s): %w", i+1, cue.Component, cue.Event, err)
		}
	}
	return nil
}

func (c *animationCheck) player(scope *animationScope, load func(string) (animation.Clip, error)) error {
	p := scope.player
	if scope.owner.Id == "" || c.entities[scope.owner.Id] == nil {
		return fmt.Errorf("player requires a unique entity ID")
	}
	if err := p.Validate(); err != nil {
		return err
	}
	if len(scope.clips) == 0 {
		return fmt.Errorf("player requires at least one animation clip")
	}
	if p.Default == "" {
		p.Default = scope.clips[0].Name
	}
	slots := map[string]*stages.EntityDescriptionJson{"": scope.owner}
	for _, link := range scope.targets {
		slot := animation.NormalizeTarget(link.Slot)
		if slot == "" || strings.TrimSpace(slot) != slot || slots[slot] != nil {
			return fmt.Errorf("invalid, reserved or duplicate target slot %q", link.Slot)
		}
		e := c.entities[string(link.Target)]
		if link.Target == "" || e == nil {
			return fmt.Errorf("slot %q has missing or ambiguous target %q", slot, link.Target)
		}
		if err := checkTarget(e, gameplay.StageReference{Component: link.Component}); err != nil {
			return fmt.Errorf("slot %q: %w", slot, err)
		}
		slots[slot] = e
	}
	names := map[string]bool{}
	for _, entry := range scope.clips {
		if entry.Name == "" || strings.TrimSpace(entry.Name) != entry.Name || names[entry.Name] {
			return fmt.Errorf("invalid or duplicate clip name %q", entry.Name)
		}
		names[entry.Name] = true
		if entry.Clip == "" {
			return fmt.Errorf("missing animation asset for clip %q", entry.Name)
		}
		clip, err := load(string(entry.Clip))
		if err != nil {
			return fmt.Errorf("clip %q (%s): %w", entry.Name, entry.Clip, err)
		}
		if entry.Name == p.Default && p.StartTime > clip.Duration {
			return fmt.Errorf("start time %g exceeds duration %g of clip %q", p.StartTime, clip.Duration, entry.Name)
		}
		if err := c.channels(scope.owner.Id, slots, clip, p.Autoplay && entry.Name == p.Default); err != nil {
			return fmt.Errorf("clip %q: %w", entry.Name, err)
		}
	}
	if !names[p.Default] {
		return fmt.Errorf("unknown default clip %q", p.Default)
	}
	return nil
}

func (c *animationCheck) channels(owner string, slots map[string]*stages.EntityDescriptionJson, clip animation.Clip, autoplay bool) error {
	resolve := func(slot, component string) (*stages.EntityDescriptionJson, error) {
		e := slots[animation.NormalizeTarget(slot)]
		if e == nil {
			return nil, fmt.Errorf("unbound target slot %q", slot)
		}
		// Use the exact schema ID. Only the optional slot constraint accepts
		// Stage Reference aliases such as "camera" or "sound".
		if component == "" {
			return e, nil
		}
		return e, checkTargetKey(e, gameplay.StageReference{Component: component}, component)
	}
	claims := map[animationChannel]bool{}
	for i, track := range clip.Tracks {
		e, err := resolve(track.Target, track.Component)
		if err != nil {
			return fmt.Errorf("track %d: %w", i+1, err)
		}
		if track.Component == "" {
			for _, b := range e.DataBinding {
				if b.RegistraionKey == tween.TimelineBindingKey() {
					return fmt.Errorf("entity %q has a legacy transform timeline", e.Id)
				}
			}
		}
		key := animationChannel{e.Id, track.Component, track.Property, track.Axis}
		if claims[key] {
			return fmt.Errorf("multiple tracks control %q %s.%s", e.Id, track.Property, track.Axis)
		}
		claims[key] = true
		if other, ok := c.autoplay[key]; autoplay && ok {
			return fmt.Errorf("autoplay conflicts with player %q on %q %s.%s", other, e.Id, track.Property, track.Axis)
		}
	}
	for i, cue := range clip.Cues {
		if _, err := resolve(cue.Target, cue.Component); err != nil {
			return fmt.Errorf("cue %d: %w", i+1, err)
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
	c := animationCheck{entities: map[string]*stages.EntityDescriptionJson{}, autoplay: map[animationChannel]string{}}
	c.collect(s.Entities, nil)
	// Copy the curves and validate component contracts once per asset. Only
	// target resolution and ownership depend on the player instance.
	clips := map[string]animation.Clip{}
	read := func(id string) (animation.Clip, error) {
		if clip, ok := clips[id]; ok {
			return clip, nil
		}
		if load == nil {
			return animation.Clip{}, fmt.Errorf("missing animation loader")
		}
		plan, err := load(id)
		if err != nil {
			return animation.Clip{}, err
		}
		if plan == nil {
			return animation.Clip{}, fmt.Errorf("missing animation plan")
		}
		clip := plan.Clip()
		if err := validateClip(plan, clip, bindings.ComponentSchema); err != nil {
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
