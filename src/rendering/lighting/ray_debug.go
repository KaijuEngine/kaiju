package lighting

import "fmt"

// RayDebug fits in the existing lighting snapshot's alignment padding.
// Projects and automation use names so numeric values stay private.
type RayDebug uint8

const (
	RayDebugOff RayDebug = iota
	RayDebugShadows
	RayDebugAO
	RayDebugReflections
	RayDebugGI
	RayDebugRaw
	RayDebugFiltered
	RayDebugCoverage
)

var rayDebugNames = [...]string{"off", "shadows", "ao", "reflections", "gi", "raw", "filtered", "coverage"}

func (d RayDebug) String() string {
	if int(d) >= len(rayDebugNames) {
		return "unknown"
	}
	return rayDebugNames[d]
}

func (d RayDebug) MarshalText() ([]byte, error) {
	if int(d) >= len(rayDebugNames) {
		return nil, fmt.Errorf("invalid ray debug view %d", d)
	}
	return []byte(d.String()), nil
}

func (d *RayDebug) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*d = RayDebugOff
		return nil
	}
	for i, name := range rayDebugNames {
		if string(text) == name {
			*d = RayDebug(i)
			return nil
		}
	}
	return fmt.Errorf("unknown ray debug view %q", text)
}

func (r RayTracing) validateDebug() error {
	if int(r.Debug) >= len(rayDebugNames) {
		return fmt.Errorf("invalid ray debug view %d", r.Debug)
	}
	if r.Enabled {
		switch {
		case r.Debug == RayDebugReflections && !r.Reflections:
			return fmt.Errorf("ray debug view reflections requires reflections")
		case (r.Debug == RayDebugGI || r.Debug == RayDebugCoverage) && !r.GlobalIllumination:
			return fmt.Errorf("ray debug view %s requires globalIllumination", r.Debug)
		case r.Debug == RayDebugAO && !r.AmbientOcclusion:
			return fmt.Errorf("ray debug view ao requires ambientOcclusion")
		case r.Debug == RayDebugShadows && !r.DirectionalShadows && !r.LocalShadows && !r.ContactShadows:
			return fmt.Errorf("ray debug view shadows requires directional, local or contact shadows")
		}
	}
	return nil
}
