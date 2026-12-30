package rendering

import (
	"encoding/binary"
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

// Keep in std140 order with atmosphere_uniforms.glsl. The two lobes are
// sampled by elevation, then phased about the sun in the compositor.
const atmosphereBins = 32

type atmosphereUniforms struct {
	Fog, Color, Controls matrix.Vec4
	Spheres, Media       [4]matrix.Vec4
	Rayleigh, Mie        [atmosphereBins]matrix.Vec4
}

type atmosphereCache struct {
	bakedSun  SkyEnvironment
	active    bool
	stageSun  bool
	backdrop  string
	pixels    [lighting.BackdropWords / 4]matrix.Vec4
	hasPixels bool
	light     int32
	key       struct {
		air, haze, strength, sunY matrix.Float
	}
	sky      SkyEnvironment
	uniforms atmosphereUniforms
	shafts   *shaftGPU
	shadows  [MaxCascades]TextureId
}

// prepare runs before fitting the shadow matrices. Animated lighting changes
// only the per-view beam, never the scene's source light or another camera.
func (c *atmosphereCache) prepare(p lighting.Profile, runtime matrix.Float, lights LightsForRender, override *matrix.Vec3) {
	a := p.Atmosphere
	if !a.Enabled {
		c.active = false
		return
	}
	c.light = lights.directionalShadowLightIndex()
	if c.light < 0 {
		for i := range min(MaxLocalLights, len(lights.Lights)) {
			l := &lights.Lights[i]
			if l.IsValid() && l.Type() == LightTypeDirectional {
				c.light = int32(i)
				break
			}
		}
	}
	dir := p.Sun()
	c.bakedSun = lights.BakedSun
	if c.bakedSun.SunDirection != (matrix.Vec3{}) {
		c.light = -1
		dir = c.bakedSun.SunDirection.Negative()
		*override = matrix.Vec3{}
	}
	if a.Clock {
		dir = a.Sun(p.Azimuth, p.Elevation, runtime)
		if c.bakedSun.SunDirection == (matrix.Vec3{}) {
			*override = dir
		}
	} else if !p.OverrideSun && c.light >= 0 {
		if beam := lights.Lights[c.light].direction; beam.LengthSquared() > 1e-8 {
			dir = beam.Normal()
		}
	}
	sun := dir.Negative()
	// Rotating the sun around Y, editing a volume or moving the camera
	// leaves the atmospheric optical paths unchanged.
	if !c.active || c.key.air != a.Air || c.key.haze != a.Haze || c.key.strength != a.Strength || c.key.sunY != sun.Y() {
		c.key.air, c.key.haze, c.key.strength, c.key.sunY = a.Air, a.Haze, a.Strength, sun.Y()
		c.integrate(a, sun)
	}
	c.sky.SunDirection = sun
	c.stageSun = a.StageSun
	c.active = true
	u := &c.uniforms
	// Tint from the cosine-weighted sky. Normalize around a clear daylight
	// sky of 1/π radiance so artist colors fade naturally into twilight.
	fogLight := c.sky.Zenith.Scale(2).Add(c.sky.Horizon).Scale(math.Pi / 3)
	// A mapped backdrop has no connection to the procedural sky integral.
	// In this mode the authored fog colors are absolute linear radiance.
	worldSky := a.WorldSky && p.Reflections.Enabled && p.Reflections.Map != ""
	if worldSky {
		fogLight = matrix.Vec3One()
	}
	u.Fog = matrix.Vec4{a.FogDensity, a.FogHeight, a.FogFalloff, 1}
	u.Color = a.FogColor.Multiply(fogLight).AsVec4WithW(a.FogStart)
	u.Controls = matrix.Vec4{a.Shafts, matrix.Float(a.Samples), 0, 0}
	if c.bakedSun.SunDirection != (matrix.Vec3{}) {
		u.Controls[0] = 0
	}
	if a.FogSquared {
		u.Controls[3] = 1
	}
	if worldSky {
		u.Controls[3] += 2
		if c.backdrop != p.Reflections.Map {
			c.backdrop = p.Reflections.Map
			var raw [lighting.BackdropWords * 4]byte
			c.hasPixels = lighting.DecodeBackdrop(c.backdrop, &raw)
			if c.hasPixels {
				for i := range lighting.BackdropWords {
					c.pixels[i/4][i%4] = matrix.Float(math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:])))
				}
			}
		}
		if c.hasPixels {
			u.Controls[3] += 4
		}
	}
	n := 0
	for _, v := range a.Volumes {
		if v.Density <= 0 || v.Radius <= 0 {
			continue
		}
		u.Spheres[n] = v.Center.AsVec4WithW(v.Radius)
		u.Media[n] = v.Color.Multiply(fogLight).AsVec4WithW(v.Density)
		n++
	}
	u.Controls[2] = matrix.Float(n)
}

func (c *atmosphereCache) apply(ubo *GlobalShaderData) {
	if !c.active {
		return
	}
	env := c.sky
	env.Exposure = ubo.SceneHorizon[3]
	if env.Exposure <= 0 {
		env.Exposure = 1
	}
	env.Transmission = ubo.SceneGround[3]
	if c.uniforms.Controls[3] >= 2 {
		env.AerialDensity = 0
	}
	if c.stageSun {
		env.SunRadiance = c.bakedSun.SunRadiance
		if c.light >= 0 {
			l := &ubo.LightInfos[c.light]
			env.SunRadiance = l.Diffuse.Scale(matrix.Float(l.Intensity))
		}
	}
	ubo.setSky(env)
	ubo.Atmosphere = c.uniforms
	// The procedural LUTs are unused for a mapped sky. Reuse their space
	// in the uploaded copy so toggling the sky preserves the cached LUTs.
	if c.uniforms.Controls[3] >= 4 {
		copy(ubo.Atmosphere.Rayleigh[:], c.pixels[:atmosphereBins])
		copy(ubo.Atmosphere.Mie[:], c.pixels[atmosphereBins:])
	}
	if c.light >= 0 {
		l := &ubo.LightInfos[c.light]
		l.Direction = env.SunDirection.Negative()
		if !c.stageSun {
			l.Diffuse, l.Intensity = env.SunRadiance, 1
		}
	}
}

// Integrate a homogeneous equivalent slant column for each RGB wavelength.
// Beam optical depth decreases as view depth increases along the column.
// Separating phase from the integral allows the same LUT for every azimuth.
func (c *atmosphereCache) integrate(a lighting.Atmosphere, sun matrix.Vec3) {
	atmo := SkyAtmosphere{AirDensity: a.Air, AerosolDensity: a.Haze, OzoneDensity: 1, GroundAlbedo: .2}
	// Below the horizon the direct beam vanishes. Fade residual twilight
	// out over the six degrees of civil twilight instead of jumping to black.
	elevation := max(sun.Y(), 0)
	day := matrix.Clamp(1+sun.Y()*10, 0, 1)
	day *= day * (3 - 2*day)
	strength := a.Strength * day
	c.sky = atmo.Environment(matrix.Vec3{matrix.Sqrt(max(0, 1-elevation*elevation)), elevation, 0}, strength, 1)
	if sun.Y() < 0 {
		c.sky.SunRadiance = matrix.Vec3{}
	}
	air := matrix.Vec3{.05, .11, .24}.Scale(a.Air)
	haze := matrix.Vec3{.035, .045, .055}.Scale(a.Haze)
	depth := air.Add(haze).Add(matrix.Vec3{.014, .025, .002})
	sunPath := skyAirMass(elevation)
	for i := range atmosphereBins {
		// More resolution where the optical path varies fastest.
		t := matrix.Float(i) / (atmosphereBins - 1)
		viewPath := skyAirMass(t * t)
		for k, tau := range depth {
			delta := tau * (viewPath - sunPath)
			var mean matrix.Float
			if matrix.Abs(delta) < .001 {
				mean = skyTransmittance(.5 * tau * (viewPath + sunPath))
			} else {
				mean = (skyTransmittance(tau*sunPath) - skyTransmittance(tau*viewPath)) / delta
			}
			column := (13 / (4 * math.Pi)) * strength * mean * viewPath
			c.uniforms.Rayleigh[i][k] = column * air[k]
			c.uniforms.Mie[i][k] = column * haze[k]
		}
	}
}
