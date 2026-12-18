package engine_entity_data_effect

import (
	"encoding/json/v2"
	"fmt"
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

type EffectEntityData struct {
	Id content_id.Effect `visible:"false"`
	// Parameters stores sparse overrides as a JSON object so the component's
	// serialized shape stays fixed even when the asset gains new controls.
	Parameters   string            `visible:"false"`
	Ordered2D    bool              `tip:"Blend particles and trails in sprite order. This uses source-over blending and the world depth test."`
	SortingLayer int32             `tip:"Sprite sorting layer when Ordered 2D is enabled."`
	Order        int32             `tip:"Order within the sprite layer."`
	Sprite       content_id.Sprite `tip:"Optional sprite sheet for ordered 2D sprite particles. Set Region as well."`
	Region       string            `tip:"Stable sprite region ID. A flipbook divides this region into frames."`
}

// Overrides keeps compatible values when an edited effect has removed a
// parameter or tightened its range. The original stage data is untouched.
func Overrides(plan *vfx.Plan, raw string) (vfx.ParameterValues, error) {
	values := make(vfx.ParameterValues)
	if raw == "" {
		return values, nil
	}
	if err := json.Unmarshal([]byte(raw), &values); err != nil || values == nil {
		return vfx.ParameterValues{}, fmt.Errorf("invalid effect parameter object %q", raw)
	}
	if err := values.Validate(plan); err != nil {
		return values.Compatible(plan), err
	}
	return values, nil
}

func ApplyOverrides(plan *vfx.Plan, b *effects.Playback, raw string) {
	if raw == "" {
		b.ResetParameters()
		return
	}
	values, err := Overrides(plan, raw)
	if err != nil {
		slog.Warn("ignoring incompatible effect overrides", "effect", plan.Name(), "error", err)
	}
	if err := values.Apply(plan, b); err != nil {
		slog.Error("applying effect overrides", "effect", plan.Name(), "error", err)
	}
}

func init()              { engine.RegisterEntityData(EffectEntityData{}) }
func BindingKey() string { return pod.QualifiedNameForLayout(EffectEntityData{}) }

func (d EffectEntityData) options(id string) effects.SpriteOptions {
	return effects.SpriteOptions{Order: rendering.DrawOrder{Layer: d.SortingLayer, Order: d.Order, Entity: id}, Sprite: string(d.Sprite), Region: d.Region}
}

func (d EffectEntityData) Validate2D(read func(string) ([]byte, error)) error {
	if !d.Ordered2D {
		return nil
	}
	raw, err := read(string(d.Id))
	if err != nil {
		return err
	}
	p, err := vfx.Parse(raw)
	if err != nil {
		return err
	}
	_, _, err = d.options("").Resolve(p, read)
	return err
}

func (d EffectEntityData) NewPlayback(host *engine.Host, p *vfx.Plan, id string) (*effects.Playback, error) {
	if !d.Ordered2D {
		return effects.New(host, p)
	}
	return effects.New2D(host, p, d.options(id))
}

func (d EffectEntityData) Init(e *engine.Entity, host *engine.Host) {
	if err := d.Attach(e, host, string(e.Id())); err != nil {
		slog.Error("attaching effect", "id", d.Id, "error", err)
	}
}

// Attach uses the authored entity ID to break sorting ties, including in
// production previews where the temporary entity has no Stage ID.
func (d EffectEntityData) Attach(e *engine.Entity, host *engine.Host, id string) error {
	p, err := effects.Load(host, string(d.Id))
	if err != nil {
		return fmt.Errorf("loading effect: %w", err)
	}
	b, err := d.NewPlayback(host, p, id)
	if err != nil {
		return fmt.Errorf("creating effect: %w", err)
	}
	ApplyOverrides(p, b, d.Parameters)
	b.Attach(e)
	e.OnDestroy.Add(b.Close)
	e.AddNamedData("Effect", b)
	return nil
}
