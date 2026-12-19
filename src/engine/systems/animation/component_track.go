package animation

import (
	"fmt"

	"kaijuengine.com/engine/component_schema"
)

// ValidateComponentTrack checks the bound property before playback, using
// the same constraints as Stage and release packaging. A cubic can overshoot
// even when its authored keys all lie inside the inspector limits.
func ValidateComponentTrack(plan *Plan, index int, track Track, field component_schema.Field) error {
	if plan == nil || index < 0 || index >= len(plan.curves) {
		return fmt.Errorf("missing compiled animation track %d", index)
	}
	if field.Name != track.Property {
		return fmt.Errorf("expected property %q, got %q", track.Property, field.Name)
	}
	if _, err := field.AnimationAxis(track.Axis); err != nil {
		return err
	}
	if field.Stepped() {
		valid := field.AnimationValidator()
		for i, key := range track.Keys {
			if i+1 < len(track.Keys) && key.Interpolation != "step" {
				return fmt.Errorf("field %q requires step interpolation at key %d", field.Name, i+1)
			}
			if !valid(key.Value) {
				return field.ValidateAnimationValue(key.Value)
			}
		}
		return nil
	}
	lo, hi := plan.Range(index)
	if err := field.ValidateAnimationValue(lo); err != nil {
		return err
	}
	return field.ValidateAnimationValue(hi)
}
