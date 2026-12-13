package rendering

import (
	"math"

	"kaijuengine.com/matrix"
)

// SkyEnvironment stores scene-linear radiance before exposure. A positive
// exposure enables sky lighting. The zero value preserves the legacy view.
type SkyEnvironment struct {
	Zenith, Horizon, Ground matrix.Vec3
	SunDirection            matrix.Vec3  // Unit vector from the observer to the sun.
	SunRadiance             matrix.Vec3  // RGB weight for a unit-intensity directional light.
	Exposure                matrix.Float // Linear multiplier applied at display time.
	Transmission            matrix.Float // Fraction of light transmitted through thin leaves.
	AerialDensity           matrix.Float // Extinction per meter along a ground-level ray.
}

// SkyAtmosphere describes a clear daylight sky. Densities are relative
// to sea-level air, haze and ozone at unit density.
type SkyAtmosphere struct {
	Altitude       matrix.Float // Meters above sea level.
	AirDensity     matrix.Float
	AerosolDensity matrix.Float
	OzoneDensity   matrix.Float
	GroundAlbedo   matrix.Float
}

// Environment approximates single scattering with two samples of the
// azimuth-averaged sky and one diffuse ground bounce. Evaluate it when the
// atmosphere or sun changes. Strength scales the world, while sunIntensity
// scales only the direct solar disc. The directional light is submitted
// separately so that it can cast shadows.
func (a SkyAtmosphere) Environment(towardSun matrix.Vec3, strength, sunIntensity matrix.Float) SkyEnvironment {
	length := towardSun.Length()
	if !(length > 0) || matrix.IsInf(length, 0) {
		return SkyEnvironment{}
	}
	env := SkyEnvironment{SunDirection: towardSun.Shrink(length), Exposure: 1}
	mu := env.SunDirection.Y()
	if mu < 0 {
		return env
	}

	// Approximate vertical RGB optical depths. Rayleigh scattering favors
	// blue, aerosol scattering is nearly gray and ozone only absorbs.
	alt := max(a.Altitude, 0)
	air := max(a.AirDensity, 0) * skyTransmittance(alt/8000)
	haze := max(a.AerosolDensity, 0) * skyTransmittance(alt/1200)
	rayleigh := matrix.Vec3{.05, .11, .24}.Scale(air)
	aerosol := matrix.Vec3{.035, .045, .055}.Scale(haze)
	ozone := matrix.Vec3{.014, .025, .002}.Scale(max(a.OzoneDensity, 0))
	env.AerialDensity = rayleigh.Y()/8000 + aerosol.Y()/1200
	// Scale the incident white light to the engine's daylight range.
	source := 13 * max(strength, 0)
	sunPath := skyAirMass(mu)
	albedo := matrix.Clamp(a.GroundAlbedo, 0, 1)
	for i := range env.SunRadiance {
		depth := rayleigh[i] + aerosol[i] + ozone[i]
		direct := skyTransmittance(depth * sunPath)
		env.SunRadiance[i] = source * max(sunIntensity, 0) * direct
		scatter := func(viewY matrix.Float) matrix.Float {
			// Azimuthal mean of cos²(scattering angle) for Rayleigh.
			// Approximate the aerosol contribution as isotropic.
			cos2 := mu*mu*viewY*viewY + .5*(1-mu*mu)*(1-viewY*viewY)
			phase := (.75*(1+cos2)*rayleigh[i] + aerosol[i]) / (4 * math.Pi)
			viewPath := skyAirMass(viewY)
			// Integrate exp(-depth * ((1-t)*sunPath + t*viewPath))
			// through the column. When the optical paths nearly coincide,
			// the midpoint limit avoids subtracting equal transmittances.
			delta := depth * (viewPath - sunPath)
			var mean matrix.Float
			if matrix.Abs(delta) < .001 {
				mean = skyTransmittance(.5 * depth * (viewPath + sunPath))
			} else {
				mean = (direct - skyTransmittance(depth*viewPath)) / delta
			}
			return source * phase * viewPath * mean
		}
		env.Zenith[i] = scatter(1)
		// Sample just above the horizon to represent the whole low sky.
		env.Horizon[i] = scatter(.08)
		// Cosine-weighted integral of the linear sky gradient, plus
		// Lambertian reflection of direct sunlight.
		sky := (2*env.Zenith[i] + env.Horizon[i]) / 3
		env.Ground[i] = albedo * (sky + mu*env.SunRadiance[i]/math.Pi)
	}
	return env
}

// Relative distance through an 8 km spherical shell. Rationalizing the
// ray/sphere intersection keeps the path finite at the horizon.
func skyAirMass(y matrix.Float) matrix.Float {
	const h = 8000.0 / 6371000.0
	return (2 + h) / (matrix.Sqrt(y*y+h*(2+h)) + y)
}

func skyTransmittance(opticalDepth matrix.Float) matrix.Float {
	return matrix.Float(math.Exp(-float64(opticalDepth)))
}
