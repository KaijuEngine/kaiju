package animation

import (
	"fmt"
	"math"

	"kaijuengine.com/matrix"
)

// Check is authored quality metadata, evaluated by the editor. It references
// channels by name so reordering tracks never silently changes a check.
type Check struct {
	Name      string      `json:"name"`
	Kind      string      `json:"kind"`
	Target    string      `json:"target,omitempty"`
	Component string      `json:"component,omitempty"`
	Property  string      `json:"property,omitempty"`
	Axis      string      `json:"axis,omitempty"`
	Marker    string      `json:"marker,omitempty"`
	Event     string      `json:"event,omitempty"`
	After     string      `json:"after,omitempty"`
	Obstacle  string      `json:"obstacle,omitempty"`
	Point     matrix.Vec3 `json:"point,omitempty,omitzero"`
	Time      float64     `json:"time,omitempty,omitzero"`
	Value     float64     `json:"value,omitempty,omitzero"`
	Tolerance float64     `json:"tolerance,omitempty,omitzero"`
}

func validateChecks(c *Clip) error {
	if len(c.Checks) > 4096 {
		return fmt.Errorf("animation supports at most 4096 checks")
	}
	names := map[string]bool{}
	for i := range c.Checks {
		check := &c.Checks[i]
		if !validName(check.Name) || names[check.Name] {
			return fmt.Errorf("checks[%d] requires a unique name", i)
		}
		names[check.Name] = true
		switch check.Kind {
		case "loop", "velocity", "clearance", "cue", "value", "speed", "point", "order", "min", "max":
		default:
			return fmt.Errorf("checks[%d] unknown kind %q", i, check.Kind)
		}
		check.Target = NormalizeTarget(check.Target)
		if !(check.Tolerance >= 0 && check.Tolerance <= math.MaxFloat64 && math.Abs(check.Value) <= math.MaxFloat64 && check.Time >= 0 && check.Time <= c.Duration) {
			return fmt.Errorf("checks[%d] requires a time within the clip, finite value and nonnegative tolerance", i)
		}
		for _, v := range check.Point {
			if !(math.Abs(float64(v)) <= math.MaxFloat64) {
				return fmt.Errorf("checks[%d] requires a finite point", i)
			}
		}
	}
	return nil
}
