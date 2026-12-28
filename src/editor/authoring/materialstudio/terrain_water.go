package materialstudio

import (
	m "kaijuengine.com/materials"
)

// terrainWater consumes the normalized vertex-color payload produced by
// Mesh Terrain water bodies. Object XZ keeps the ripple scale independent of
// strip width and makes the same graph usable on lake and ocean polygons.
func terrainWater(name string) m.Document {
	d := m.New(name, m.DomainSurface)
	add := func(nodes ...m.Node) { d.Nodes = append(d.Nodes, nodes...) }
	param := func(group string, p m.Parameter) {
		p.Group = group
		d.Parameters = append(d.Parameters, p)
		add(m.Node{ID: p.ID, Op: "param", Ref: p.ID})
	}
	param("Water", libraryTint("shallow", "Shallow water", .047, .245, .212))
	param("Water", libraryTint("deep", "Deep water", .009, .060, .084))
	param("Water", libraryScalar("absorption", "Absorption depth", 3.5, .1, 16))
	param("Water", libraryScalar("opacity", "Shallow opacity", .49, .05, 1))
	param("Water", libraryScalar("deepOpacity", "Deep opacity", .90, .05, 1))
	param("Waves", libraryScalar("current", "Flow multiplier", 1, -3, 3))
	param("Waves", libraryScalar("wind", "Wind drift", .12, 0, 1))
	param("Waves", libraryScalar("scale", "Ripple frequency", 1.65, .05, 12))
	param("Waves", libraryScalar("swell", "Ripple strength", .18, 0, .6))
	param("Surface", libraryScalar("roughness", "Roughness", .16, .02, .75))
	param("Surface", libraryScalar("fresnelPower", "Fresnel exponent", 4.5, .25, 10))
	param("Surface", libraryTint("sky", "Horizon tint", .32, .46, .56))
	param("Surface", libraryTint("froth", "Foam tint", .62, .75, .70))
	param("Surface", libraryScalar("foam", "Whitecaps", .26, 0, 1))
	add(m.Constant("half", m.Float, .5), m.Constant("one", m.Float, 1), m.Constant("two", m.Float, 2),
		m.Constant("span", m.Float, 32), m.Constant("depthRange", m.Float, 16), m.Constant("period", m.Float, 4),
		m.Apply("packed", "vertex_color"), m.Apply("r", "x", "packed"), m.Apply("g", "y", "packed"), m.Apply("b", "z", "packed"),
		m.Apply("vx", "sub", "r", "half"), m.Apply("vz", "sub", "g", "half"), m.Apply("packedFlow", "make_uv", "vx", "vz"),
		m.Apply("velocity", "mul", "packedFlow", "span"), m.Apply("flow", "mul", "velocity", "current"),
		m.Apply("depth", "mul", "b", "depthRange"), m.Apply("density", "div", "depth", "absorption"),
		m.Apply("absorb", "saturate", "density"), m.Apply("water", "mix", "shallow", "deep", "absorb"),
		m.Apply("translucency", "mix", "opacity", "deepOpacity", "absorb"))
	// Crossfade two staggered advection windows. At each reset the other
	// window has full weight, so bends cannot stretch with total elapsed time.
	add(m.Apply("clock", "time"), m.Apply("cycles", "div", "clock", "period"),
		m.Apply("phaseA", "fract", "cycles"), m.Apply("shift", "add", "phaseA", "half"), m.Apply("phaseB", "fract", "shift"),
		m.Apply("twice", "mul", "phaseA", "two"), m.Apply("linear", "sub", "twice", "one"), m.Apply("blend", "abs", "linear"),
		m.Apply("position", "position"), m.Apply("east", "x", "position"), m.Apply("south", "z", "position"),
		m.Apply("plane", "make_uv", "east", "south"), m.Constant("gust", m.UV, .81, .46),
		m.Apply("travel", "mul", "clock", "wind"), m.Apply("drift", "mul", "gust", "travel"), m.Apply("fetch", "sub", "plane", "drift"),
		m.Constant("angle", m.Float, 1.12), m.Constant("fine", m.Float, 3.45))
	for _, suffix := range []string{"A", "B"} {
		node := func(id, op string, inputs ...string) { add(m.Apply(id+suffix, op, inputs...)) }
		node("age", "mul", "phase"+suffix, "period")
		node("advect", "mul", "flow", "age"+suffix)
		node("field", "sub", "fetch", "advect"+suffix)
		node("uv", "mul", "field"+suffix, "scale")
		node("swell", "noise", "uv"+suffix)
		node("cross", "rotate_uv", "uv"+suffix, "angle")
		node("chop", "mul", "cross"+suffix, "fine")
		node("ripple", "noise", "chop"+suffix)
	}
	add(m.Apply("waves", "mix", "swellA", "swellB", "blend"), m.Apply("ripples", "mix", "rippleA", "rippleB", "blend"),
		m.Apply("waveX", "sub", "waves", "half"), m.Apply("waveY", "sub", "ripples", "half"),
		m.Apply("nx", "mul", "waveX", "swell"), m.Apply("ny", "mul", "waveY", "swell"),
		m.Apply("u", "add", "nx", "half"), m.Apply("v", "add", "ny", "half"), m.Apply("detail", "vec4", "u", "v", "one", "one"),
		m.Apply("normal", "normal"), m.Apply("eye", "view"), m.Apply("fresnel", "fresnel", "normal", "eye", "fresnelPower"),
		m.Apply("reflectance", "mix", "water", "sky", "fresnel"), m.Apply("coverage", "mix", "translucency", "one", "fresnel"),
		m.Constant("start", m.Float, .52), m.Constant("end", m.Float, .84), m.Apply("crest", "mul", "waves", "ripples"),
		m.Apply("cap", "smoothstep", "start", "end", "crest"), m.Apply("mask", "mul", "cap", "foam"),
		m.Apply("color", "mix", "reflectance", "froth", "mask"), m.Apply("alpha", "mix", "coverage", "one", "mask"),
		m.Apply("finish", "mix", "roughness", "half", "mask"))
	d.Outputs["color"], d.Outputs["opacity"] = "color", "alpha"
	d.Outputs["normal_map"], d.Outputs["roughness"] = "detail", "finish"
	return d
}
