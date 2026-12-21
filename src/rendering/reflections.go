package rendering

import (
	"encoding/binary"
	"math"
	"math/bits"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

// Keep offsets in sync with reflection_uniforms.glsl. Each map is packed
// into a contiguous range of uvec4s. No image descriptors or per-view
// resources are needed for the global map and two optional local probes.
type reflectionUniforms struct {
	settings, environment matrix.Vec4
	probes, probeSettings [2]matrix.Vec4
	texels                [3][lighting.ReflectionWords]uint32
	brdf                  [128]uint32
}

// Pick the two most relevant spheres per view without growing the uniform
// block beyond Vulkan's minimum limit. Favor the nearest part of the view
// ray, including for cameras looking down from above the probe volumes.
func (u *GlobalShaderData) viewReflections(r lighting.Reflections) lighting.Reflections {
	eye := u.CameraPosition.AsVec3()
	forward := u.View.ColumnVector(2).AsVec3().Negative()
	var selected [2]lighting.ReflectionProbe
	var scores [2]matrix.Float
	for _, p := range r.Probes {
		if p.Radius <= 0 || p.Map == "" {
			continue
		}
		delta := p.Center.Subtract(eye)
		depth := max(0, delta.Dot(forward))
		off := delta.Subtract(forward.Scale(depth))
		score := (off.LengthSquared() + 0.25*depth*depth) / (p.Radius * p.Radius)
		if selected[0].Map == "" || score < scores[0] {
			selected[1], scores[1] = selected[0], scores[0]
			selected[0], scores[0] = p, score
		} else if selected[1].Map == "" || score < scores[1] {
			selected[1], scores[1] = p, score
		}
	}
	clear(r.Probes[:])
	copy(r.Probes[:], selected[:])
	return r
}

func (u *GlobalShaderData) setReflections(r lighting.Reflections) {
	dst := &u.reflectionUniforms
	*dst = reflectionUniforms{}
	if !r.Enabled {
		return
	}
	dst.settings = matrix.Vec4{1, r.NormalFilter, r.Foliage, 0}
	dst.brdf = environmentBRDF
	dst.environment = dst.load(0, r.Map, r.Intensity, r.Rotation)
	for _, probe := range r.Probes[:len(dst.probes)] {
		if probe.Radius <= 0 || probe.Map == "" {
			continue
		}
		i := int(dst.settings[3])
		data := dst.load(i+1, probe.Map, probe.Intensity, probe.Rotation)
		if data[3] != 0 {
			dst.probes[i] = probe.Center.AsVec4WithW(probe.Radius)
			dst.probeSettings[i] = data
			dst.settings[3]++
		}
	}
}

func (dst *reflectionUniforms) load(index int, encoded string, intensity, degrees matrix.Float) matrix.Vec4 {
	angle := matrix.Deg2Rad(degrees)
	settings := matrix.Vec4{intensity, matrix.Sin(angle), matrix.Cos(angle), 0}
	var raw [lighting.ReflectionWords * 4]byte
	if encoded != "" && lighting.DecodeReflection(encoded, &raw) == nil {
		for i := range dst.texels[index] {
			dst.texels[index][i] = binary.LittleEndian.Uint32(raw[4*i:])
		}
		settings[3] = 1
	}
	return settings
}

// Integrate the two coefficients of Schlick Fresnel against the same
// correlated Smith visibility as pbrGGX. Tabulate once, independent of the
// imported environment. The LUT has denser samples near grazing angles.
var environmentBRDF = func() (lut [128]uint32) {
	const count = 512
	for y := range 8 {
		roughness := max(matrix.Float(.045), matrix.Float(y)/7)
		a2 := roughness * roughness * roughness * roughness
		for x := range 16 {
			ndv := max(matrix.Float(.005), matrix.Float(x*x)/(15*15))
			vx := matrix.Sqrt(1 - ndv*ndv)
			var scale, bias matrix.Float
			for i := range count {
				// Hammersley sequence, GGX half-vector importance sampling.
				u := matrix.Float(bits.Reverse32(uint32(i))) * (1.0 / (1 << 32))
				nh := matrix.Sqrt((1 - u) / (1 + (a2-1)*u))
				hx := matrix.Sqrt(max(0, 1-nh*nh)) * matrix.Cos(2*math.Pi*matrix.Float(i)/count)
				vh := matrix.Clamp(hx*vx+ndv*nh, 0, 1)
				nl := 2*vh*nh - ndv
				if nl <= 0 {
					continue
				}
				lambda := nl*matrix.Sqrt(ndv*ndv*(1-a2)+a2) + ndv*matrix.Sqrt(nl*nl*(1-a2)+a2)
				weight := 2 * vh * nl / (nh * lambda)
				f := matrix.Pow(1-vh, 5)
				scale += (1 - f) * weight
				bias += f * weight
			}
			pack := func(v matrix.Float) uint32 { return uint32(min(1, v/count)*65535 + .5) }
			lut[y*16+x] = pack(scale) | pack(bias)<<16
		}
	}
	return
}()
