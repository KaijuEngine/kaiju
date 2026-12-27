package lighting

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

// RayTracing is a complete quality snapshot. The zero value leaves the device
// request to the game. An explicitly disabled snapshot overrides game defaults.
// Distances and local light radii are in meters, sun radius is in radians.
type RayTracing struct {
	Quality            string       `json:"quality"`
	GIQuality          string       `json:"giQuality,omitempty"`
	Enabled            bool         `json:"enabled"`
	DirectionalShadows bool         `json:"directionalShadows"`
	LocalShadows       bool         `json:"localShadows"`
	Denoise            bool         `json:"denoise"`
	Animated           bool         `json:"animated"`
	Foliage            bool         `json:"foliage"`
	ContactShadows     bool         `json:"contactShadows"`
	AmbientOcclusion   bool         `json:"ambientOcclusion"`
	ShadowDistance     matrix.Float `json:"shadowDistance"`
	SunRadius          matrix.Float `json:"sunRadius"`
	LocalRadius        matrix.Float `json:"localRadius"`
	HistoryWeight      matrix.Float `json:"historyWeight"`
	ContactDistance    matrix.Float `json:"contactDistance"`
	AORadius           matrix.Float `json:"aoRadius"`
	AOStrength         matrix.Float `json:"aoStrength"`
	MaxDistance        matrix.Float `json:"maxDistance"`
	Samples            int          `json:"samples"`
	MaxLights          int          `json:"maxLights"`
	Reflections        bool         `json:"reflections"`
	GlobalIllumination bool         `json:"globalIllumination"`
	Backend            RayBackend   `json:"backend"`
	Debug              RayDebug     `json:"debug"`
	ReflectionDistance matrix.Float `json:"reflectionDistance"`
	ReflectionStrength matrix.Float `json:"reflectionStrength"`
	MaxRoughness       matrix.Float `json:"maxRoughness"`
	GIDistance         matrix.Float `json:"giDistance"`
	GIStrength         matrix.Float `json:"giStrength"`
	IndirectSamples    int          `json:"indirectSamples"`
}

// GIQualities lists the independent diffuse lighting presets. Custom uses
// IndirectSamples, which also sets the reflection sample count.
func GIQualities() []string {
	return []string{"low", "medium", "high", "ultra", "custom"}
}

// WithIndirectDefaults fills the controls absent from older profiles without
// enabling either effect. Partially specified controls still need validation.
func (r RayTracing) WithIndirectDefaults() RayTracing {
	if r.GIQuality == "" {
		r.GIQuality = "medium"
	}
	if r.IndirectSamples == 0 && r.ReflectionDistance == 0 && r.ReflectionStrength == 0 &&
		r.MaxRoughness == 0 && r.GIDistance == 0 && r.GIStrength == 0 {
		r.ReflectionDistance, r.ReflectionStrength, r.MaxRoughness = 12, 1, .65
		r.GIDistance, r.GIStrength, r.IndirectSamples = 6, 1, 1
	}
	return r
}

// RayTracingPreset supplies an editable starting point. Changing an individual
// field does not reset the other settings or change the base quality name.
func RayTracingPreset(quality string) (RayTracing, error) {
	r := RayTracing{
		Enabled: true, Quality: quality,
		DirectionalShadows: true, LocalShadows: true, Denoise: true,
		Animated: true, Foliage: true, ContactShadows: true, AmbientOcclusion: true,
		ShadowDistance: 10, SunRadius: .008, LocalRadius: .06, HistoryWeight: .85,
		ContactDistance: .35, AORadius: 1, AOStrength: .75, MaxDistance: 24,
		Samples: 2, MaxLights: 4,
	}
	switch quality {
	case "off":
		r.Enabled = false
	case "low":
		r.LocalShadows, r.Animated, r.Foliage = false, false, false
		r.Samples, r.MaxLights, r.ShadowDistance, r.MaxDistance = 1, 1, 6, 16
	case "medium":
	case "advanced":
		r.Reflections, r.GlobalIllumination = true, true
	case "high":
		r.Samples, r.MaxLights, r.ShadowDistance, r.MaxDistance = 4, 8, 20, 48
	default:
		return RayTracing{}, fmt.Errorf("unknown ray tracing quality %q", quality)
	}
	return r.WithIndirectDefaults(), nil
}

// WithBaseQuality applies a ray preset without replacing an authored GI
// setup. A first preset still supplies all its defaults. The master switch
// remains independent once a profile has been configured.
func (r RayTracing) WithBaseQuality(quality string) (RayTracing, error) {
	next, err := RayTracingPreset(quality)
	if err != nil || r == (RayTracing{}) {
		return next, err
	}
	r = r.WithIndirectDefaults()
	next.Enabled = quality != "off" && r.Enabled
	next.GlobalIllumination = r.GlobalIllumination
	next.GIQuality, next.GIDistance, next.GIStrength = r.GIQuality, r.GIDistance, r.GIStrength
	next.IndirectSamples, next.Backend = r.IndirectSamples, r.Backend
	next.Denoise, next.HistoryWeight = r.Denoise, r.HistoryWeight
	next.MaxDistance = r.MaxDistance
	return next, nil
}

func (r RayTracing) Validate() error {
	if r.Backend > RayBackendPipeline {
		return fmt.Errorf("invalid ray tracing backend %d", r.Backend)
	}
	if r == (RayTracing{}) {
		return nil
	}
	if err := r.validateDebug(); err != nil {
		return err
	}
	switch r.Quality {
	case "off":
		if r.Enabled {
			return fmt.Errorf("select a quality preset to enable ray tracing")
		}
	case "low", "medium", "high", "advanced":
	default:
		return fmt.Errorf("unknown ray tracing quality %q", r.Quality)
	}
	r = r.WithIndirectDefaults()
	switch {
	case !slices.Contains(GIQualities(), r.GIQuality):
		return fmt.Errorf("unknown GI quality %q", r.GIQuality)
	case r.IndirectSamples < 1 || r.IndirectSamples > 4:
		return fmt.Errorf("indirect samples must be 1 to 4")
	case !(r.ReflectionDistance >= .01 && r.ReflectionDistance <= 100000 && r.GIDistance >= .01 && r.GIDistance <= 100000):
		return fmt.Errorf("reflection and GI distances must be 0.01 to 100000 m")
	case !(r.MaxRoughness > 0 && r.MaxRoughness <= 1):
		return fmt.Errorf("maximum reflection roughness must be above 0 and at most 1")
	case !(r.ReflectionStrength > 0 && r.ReflectionStrength <= 4 && r.GIStrength > 0 && r.GIStrength <= 4):
		return fmt.Errorf("reflection and GI strengths must be above 0 and at most 4")
	case r.Samples < 1 || r.Samples > 8 || r.MaxLights < 1 || r.MaxLights > 8:
		return fmt.Errorf("ray tracing samples and maximum lights must each be 1 to 8")
	case !(r.HistoryWeight >= 0 && r.HistoryWeight <= .98):
		return fmt.Errorf("ray tracing history weight must be 0 to 0.98")
	case !(r.AOStrength > 0 && r.AOStrength <= 1):
		return fmt.Errorf("ray tracing AO strength must be above 0 and at most 1")
	case !(r.SunRadius >= 0 && r.SunRadius <= 1 && r.LocalRadius >= 0 && r.LocalRadius <= 100000):
		return fmt.Errorf("ray tracing sun radius must be 0 to 1 radian and local radius 0 to 100000 m")
	}
	for _, v := range [...]matrix.Float{r.ShadowDistance, r.ContactDistance, r.AORadius, r.MaxDistance} {
		if !(v >= .01 && v <= 100000) {
			return fmt.Errorf("ray tracing distances and AO radius must be 0.01 to 100000 m")
		}
	}
	return nil
}
