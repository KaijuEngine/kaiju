// Package engine_entity_data_animation binds reusable .kanim assets to Stage
// hierarchies. A player owns a local namespace of named clips and targets.
package engine_entity_data_animation

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/engine_entity_data/content_id"
)

// AnimationPlayer is the editable Stage configuration. Runtime state is kept
// separately so the release Stage layout contains only authored values.
type AnimationPlayer struct {
	Default         string  `tip:"Named clip to select initially. Leave blank for the first clip in hierarchy order."`
	Autoplay        bool    `default:"true" tip:"Play the selected animation when the Stage starts."`
	Speed           float64 `default:"1" tip:"Positive playback rate. 1 is normal speed."`
	Mode            string  `default:"once" options:"once,loop,pingpong" tip:"Choose how to continue at the end of the clip."`
	StartTime       float64 `tip:"Initial offset in seconds in the default clip."`
	RestoreOnStop   bool    `tip:"Restore the owned channels when interrupted or stopped."`
	RestoreOnFinish bool    `tip:"Restore the owned channels on normal completion instead of holding the last sample."`
}

type AnimationClip struct {
	Name string               `tip:"Unique playback name within this player."`
	Clip content_id.Animation `tip:"Choose an imported .kanim animation."`
}

type AnimationTarget struct {
	Slot      string          `tip:"Target slot in this player's clips. Self is reserved for the player entity."`
	Target    engine.EntityId `tip:"Pick the entity controlled by this slot."`
	Component string          `tip:"Optional component ID required on this entity during Stage validation."`
}

func PlayerBindingKey() string { return pod.QualifiedNameForLayout(AnimationPlayer{}) }
func ClipBindingKey() string   { return pod.QualifiedNameForLayout(AnimationClip{}) }
func TargetBindingKey() string { return pod.QualifiedNameForLayout(AnimationTarget{}) }

func init() {
	// Register typed attachments so even bindings on later children are
	// visible during player initialization, in debug and in packed stages.
	engine.RegisterEntityData(AnimationPlayer{})
	engine.RegisterEntityData(AnimationClip{})
	engine.RegisterEntityData(AnimationTarget{})
	engine.RegisterComponent(engine.ComponentHooks[AnimationClip]{AlreadyRegistered: true})
	engine.RegisterComponent(engine.ComponentHooks[AnimationTarget]{AlreadyRegistered: true})
	engine.RegisterComponent(engine.ComponentHooks[AnimationPlayer]{AlreadyRegistered: true,
		Destroy: func(_ *AnimationPlayer, ctx engine.Context) {
			if p := PlayerFor(ctx.Entity); p != nil && p.attachment != nil && !p.live() {
				p.Close()
			}
		},
	})
}

func (AnimationClip) Init(*engine.Entity, *engine.Host)   {}
func (AnimationTarget) Init(*engine.Entity, *engine.Host) {}

// Resolve after normal component Init has established initial property values.
func (AnimationPlayer) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint + 1
}

func (c AnimationPlayer) Validate() error {
	if c.Mode != "once" && c.Mode != "loop" && c.Mode != "pingpong" {
		return fmt.Errorf("invalid playback mode %q", c.Mode)
	}
	if !(c.Speed > 0 && c.Speed <= 1000) {
		return errors.New("animation speed must be positive and at most 1000")
	}
	if !(c.StartTime >= 0 && c.StartTime <= animation.MaxDuration) {
		return errors.New("animation start time must be between 0 and 86400 seconds")
	}
	return nil
}

func (c AnimationPlayer) Init(e *engine.Entity, h *engine.Host) {
	p, err := c.Attach(e, h)
	if err != nil {
		slog.Error("Cannot bind animation player", "entity", e.Name(), "error", err)
		return
	}
	if engine.HasComponent[AnimationPlayer](e) {
		ref := engine.RefComponent[AnimationPlayer](e)
		p.attachment = &ref
	}
}

// Attach resolves the nearest player's assignments after a hierarchy loads.
// Dynamic callers can use NewPlayer directly with precompiled plans.
func (c AnimationPlayer) Attach(e *engine.Entity, h *engine.Host) (*Player, error) {
	if e == nil || h == nil || h.AssetDatabase() == nil {
		return nil, errors.New("animation requires an entity and asset database")
	}
	clips := make(map[string]*animation.Plan)
	targets := make(map[string]*engine.Entity)
	var collect func(*engine.Entity) error
	collect = func(node *engine.Entity) error {
		if node != e && engine.HasComponent[AnimationPlayer](node) {
			return nil
		}
		if len(engine.GetComponents[AnimationPlayer](node)) > 1 ||
			len(engine.GetComponents[AnimationClip](node)) > 1 ||
			len(engine.GetComponents[AnimationTarget](node)) > 1 {
			return fmt.Errorf("duplicate animation binding on %q", node.Name())
		}
		if a, ok := engine.GetComponent[AnimationClip](node); ok {
			if clips[a.Name] != nil {
				return fmt.Errorf("duplicate clip %q", a.Name)
			}
			data, err := h.AssetDatabase().Read(string(a.Clip))
			if err != nil {
				return fmt.Errorf("read clip %q (%s): %w", a.Name, a.Clip, err)
			}
			plan, err := animation.Decode(data)
			if err != nil {
				return fmt.Errorf("clip %q: %w", a.Name, err)
			}
			if c.Default == "" {
				c.Default = a.Name
			}
			clips[a.Name] = plan
		}
		if link, ok := engine.GetComponent[AnimationTarget](node); ok {
			if targets[link.Slot] != nil {
				return fmt.Errorf("duplicate target %q", link.Slot)
			}
			target := h.EntityById(link.Target)
			if target == nil {
				return fmt.Errorf("missing entity %q for slot %q", link.Target, link.Slot)
			}
			targets[link.Slot] = target
		}
		for _, child := range node.Children {
			if err := collect(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := collect(e); err != nil {
		return nil, err
	}
	return NewPlayer(h, e, c, clips, targets)
}

func validName(s string) bool { return s != "" && strings.TrimSpace(s) == s }
