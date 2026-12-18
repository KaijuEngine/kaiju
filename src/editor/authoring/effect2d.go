package authoring

import (
	"kaijuengine.com/engine/stages"
	effect "kaijuengine.com/engine_entity_data/engine_entity_data_effect"
)

func (d *Document) EffectSettings(b stages.EntityDataBinding) (effect.EffectEntityData, error) {
	return componentSettings[effect.EffectEntityData](d, b, "effect")
}

func (d *Document) validateEffect2D(b stages.EntityDataBinding) error {
	settings, err := d.EffectSettings(b)
	if err != nil {
		return err
	}
	return settings.Validate2D(func(id string) ([]byte, error) {
		if id == string(settings.Id) {
			draft, err := openVFX(d, "", id)
			return draft.Data, err
		}
		return d.spriteBytes(id)
	})
}
