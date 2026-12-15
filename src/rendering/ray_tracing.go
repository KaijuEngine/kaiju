package rendering

import (
	"os"
	"strings"
	"sync/atomic"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

// RayTracingSettings opts the primary game view into hardware ray queries.
// Configure before starting the engine. A zero value keeps the raster path.
type RayTracingSettings struct {
	Reflections, GlobalIllumination                              bool
	ReflectionDistance, ReflectionStrength, MaxRoughness         matrix.Float
	GIDistance, GIStrength                                       matrix.Float
	IndirectSamples                                              int
	DirectionalShadows, LocalShadows, Denoise, Animated, Foliage bool
	ShadowDistance, SunRadius, LocalRadius, HistoryWeight        matrix.Float
	Samples, MaxLights                                           int
	ContactShadows, AmbientOcclusion                             bool
	ContactDistance, AORadius, AOStrength, MaxDistance           matrix.Float
}

// DefaultRayTracingSettings enables both short-range effects. Distances are
// world units. MaxDistance limits receivers, not the length of each ray.
func DefaultRayTracingSettings() RayTracingSettings {
	p := lighting.RayTracing{}.WithIndirectDefaults()
	return RayTracingSettings{ContactShadows: true, AmbientOcclusion: true,
		ReflectionDistance: p.ReflectionDistance, ReflectionStrength: p.ReflectionStrength, MaxRoughness: p.MaxRoughness,
		GIDistance: p.GIDistance, GIStrength: p.GIStrength, IndirectSamples: p.IndirectSamples,
		ShadowDistance: 10, Samples: 1, MaxLights: 4,
		ContactDistance: .35, AORadius: 1, AOStrength: .75, MaxDistance: 32}
}

// RayTracingProfile converts a saved lighting snapshot to runtime controls.
func RayTracingProfile(p lighting.RayTracing) RayTracingSettings {
	if !p.Enabled {
		return RayTracingSettings{}
	}
	return RayTracingSettings{
		Reflections: p.Reflections, GlobalIllumination: p.GlobalIllumination,
		ReflectionDistance: p.ReflectionDistance, ReflectionStrength: p.ReflectionStrength, MaxRoughness: p.MaxRoughness,
		GIDistance: p.GIDistance, GIStrength: p.GIStrength, IndirectSamples: p.IndirectSamples,
		DirectionalShadows: p.DirectionalShadows, LocalShadows: p.LocalShadows,
		Denoise: p.Denoise, Animated: p.Animated, Foliage: p.Foliage,
		ShadowDistance: p.ShadowDistance, SunRadius: p.SunRadius, LocalRadius: p.LocalRadius,
		HistoryWeight: p.HistoryWeight, Samples: p.Samples, MaxLights: p.MaxLights,
		ContactShadows: p.ContactShadows, AmbientOcclusion: p.AmbientOcclusion,
		ContactDistance: p.ContactDistance, AORadius: p.AORadius, AOStrength: p.AOStrength, MaxDistance: p.MaxDistance,
	}.normalized()
}

// RayTracingForPlatform includes reachable stage overrides, even when the
// default stage is rasterized. Device features must be chosen before launch.
func RayTracingForPlatform(c lighting.Config, platform string) bool {
	active, _ := rayProfileRequests(c, platform)
	return active
}

func rayProfileRequests(c lighting.Config, platform string) (active, indirect bool) {
	p := RayTracingProfile(c.Resolve("", platform).RayTracing)
	active, indirect = p.active(), p.indirect()
	for key := range c.Overrides {
		stage, _, _ := strings.Cut(key, "@")
		p = RayTracingProfile(c.Resolve(stage, platform).RayTracing)
		active, indirect = active || p.active(), indirect || p.indirect()
	}
	return
}

// ConfigureRayTracing reserves only the features reachable by this game.
// An editor can preview any of the effects without recreating its device.
func (app *GPUApplication) ConfigureRayTracing(c lighting.Config, platform string, preview bool) {
	active, indirect := rayProfileRequests(c, platform)
	app.RequestRayQueries = preview || active
	app.requestIndirect = preview || indirect
}

var rayDefaults atomic.Pointer[RayTracingSettings]

// SetRayTracingDefaults applies to subsequently created devices. An explicit
// KAIJU_RAY_TRACING override takes precedence for diagnostics and benchmarks.
func SetRayTracingDefaults(settings RayTracingSettings) {
	rayDefaults.Store(&settings)
}

func rayTracingSettings() RayTracingSettings {
	s := DefaultRayTracingSettings()
	switch mode := os.Getenv("KAIJU_RAY_TRACING"); mode {
	case "low", "medium", "high", "advanced":
		p, _ := lighting.RayTracingPreset(mode)
		return RayTracingProfile(p)
	case "reflections", "gi":
		p, _ := lighting.RayTracingPreset("advanced")
		p.Reflections, p.GlobalIllumination = mode == "reflections", mode == "gi"
		p.DirectionalShadows, p.LocalShadows, p.ContactShadows, p.AmbientOcclusion = false, false, false, false
		return RayTracingProfile(p)
	case "1", "auto":
	case "contact":
		s.AmbientOcclusion = false
	case "ao":
		s.ContactShadows = false
	case "":
		configured := rayDefaults.Load()
		if configured == nil {
			return RayTracingSettings{}
		}
		s = *configured
	default:
		return RayTracingSettings{}
	}
	return s.normalized()
}

func (s RayTracingSettings) normalized() RayTracingSettings {
	defaults := DefaultRayTracingSettings()
	if !(s.ReflectionDistance >= .01 && s.ReflectionDistance <= 100000) {
		s.ReflectionDistance = defaults.ReflectionDistance
	}
	if !(s.GIDistance >= .01 && s.GIDistance <= 100000) {
		s.GIDistance = defaults.GIDistance
	}
	if !(s.ReflectionStrength > 0 && s.ReflectionStrength <= 4) {
		s.ReflectionStrength = defaults.ReflectionStrength
	}
	if !(s.GIStrength > 0 && s.GIStrength <= 4) {
		s.GIStrength = defaults.GIStrength
	}
	if !(s.MaxRoughness > 0 && s.MaxRoughness <= 1) {
		s.MaxRoughness = defaults.MaxRoughness
	}
	if s.IndirectSamples < 1 || s.IndirectSamples > 4 {
		s.IndirectSamples = defaults.IndirectSamples
	}
	if !(s.ShadowDistance >= .01 && s.ShadowDistance <= 100000) {
		s.ShadowDistance = defaults.ShadowDistance
	}
	if !(s.SunRadius >= 0 && s.SunRadius <= 1) {
		s.SunRadius = 0
	}
	if !(s.LocalRadius >= 0 && s.LocalRadius <= 100000) {
		s.LocalRadius = 0
	}
	if !(s.HistoryWeight >= 0 && s.HistoryWeight <= .98) {
		s.HistoryWeight = 0
	}
	if s.Samples < 1 || s.Samples > 8 {
		s.Samples = defaults.Samples
	}
	if s.MaxLights < 1 || s.MaxLights > 8 {
		s.MaxLights = defaults.MaxLights
	}
	if !(s.ContactDistance >= .01 && s.ContactDistance <= matrix.FloatMax) {
		s.ContactDistance = defaults.ContactDistance
	}
	if !(s.AORadius >= .01 && s.AORadius <= matrix.FloatMax) {
		s.AORadius = defaults.AORadius
	}
	if !(s.AOStrength > 0 && s.AOStrength <= 1) {
		s.AOStrength = defaults.AOStrength
	}
	if !(s.MaxDistance > 0 && s.MaxDistance <= matrix.FloatMax) {
		s.MaxDistance = defaults.MaxDistance
	}
	return s
}

func rayTracingRequested() bool {
	return rayTracingSettings().active()
}

func (s RayTracingSettings) active() bool {
	return s.indirect() || s.visibility()
}
func (s RayTracingSettings) indirect() bool { return s.Reflections || s.GlobalIllumination }
func (s RayTracingSettings) visibility() bool {
	return s.ContactShadows || s.AmbientOcclusion || s.DirectionalShadows || s.LocalShadows
}

func (m *Mesh) rayRevision() uint64 { return uint64(m.geometryRevision) }

type rayInstance struct {
	material rayMaterialSource
	mask     uint32
	pose     *rayPose
	mesh     *Mesh
	model    matrix.Mat4
}
