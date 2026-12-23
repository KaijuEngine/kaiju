package rendering

import (
	"encoding/binary"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

// std140 tail in kaiju.glsl. Runtime contains the availability of metering,
// bloom, the word offset past the shafts image, and availability of shafts.
type postUniforms struct {
	Runtime, Grade, Tint, Lens matrix.Vec4
	Cube                       [lighting.CubeBytes / 4]uint32
}

// Immutable strings make a hit a pointer comparison for unchanged profiles.
// Decode the reflection maps and LUT only once per edit, never per pixel or frame.
type gradeCache struct {
	reflections lighting.Reflections
	maps        reflectionUniforms
	lut         string
	cube        [lighting.CubeBytes / 4]uint32
}

func (c *gradeCache) apply(u *GlobalShaderData, p lighting.Profile) {
	if p.Reflections.Enabled {
		p.Reflections = u.viewReflections(p.Reflections)
		if c.reflections != p.Reflections {
			u.setReflections(p.Reflections)
			c.maps = u.reflectionUniforms
			c.reflections = p.Reflections
		} else {
			u.reflectionUniforms = c.maps
		}
	}
	s := p.Post
	if !s.Enabled {
		return
	}
	eye := matrix.Vec3{u.CameraPosition[0], u.CameraPosition[1], u.CameraPosition[2]}
	for _, v := range s.Volumes {
		if v.Radius <= 0 {
			continue
		}
		t := max(0, 1-eye.Subtract(v.Center).Length()/v.Radius)
		t = t * t * (3 - 2*t)
		s.Exposure += (v.Exposure - s.Exposure) * t
		s.Saturation += (v.Saturation - s.Saturation) * t
		s.Tint = matrix.Vec3Lerp(s.Tint, v.Tint, t)
	}
	mode := matrix.Float(1)
	switch s.ToneMap {
	case "neutral":
		mode = 2
	case "reinhard":
		mode = 3
	case "none":
		mode = 4
	}
	u.Post.Grade = matrix.Vec4{s.Exposure, s.Saturation, s.Contrast, mode}
	u.Post.Tint = s.Tint.AsVec4WithW(s.Vignette)
	u.Post.Lens = matrix.Vec4{s.Bloom, s.Threshold, 0, 0}
	if s.LUT != "" && s.LUTStrength > 0 {
		if s.LUT != c.lut {
			var raw [lighting.CubeBytes]byte
			if lighting.DecodeCube(s.LUT, &raw) != nil {
				return
			}
			for i := range c.cube {
				c.cube[i] = binary.LittleEndian.Uint32(raw[4*i:])
			}
			c.lut = s.LUT
		}
		u.Post.Cube = c.cube
		u.Post.Lens[2] = s.LUTStrength
	}
}
