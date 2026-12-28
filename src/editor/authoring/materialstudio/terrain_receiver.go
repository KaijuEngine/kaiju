// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

// terrainReceiver is an editable graph. The section producer replaces
// vt0Table and vt1Atlas in that order. Zero maps leave standalone rocks dry.
func terrainReceiver(name string) (m.Document, error) {
	d := m.New(name, m.DomainSurface)
	neutral, err := textures.EncodeLinearRGBA8(1, 1, []byte{0, 0, 0, 0})
	if err != nil {
		return d, err
	}
	empty := textures.EmbedBaked(neutral)
	add := func(n m.Node) { d.Nodes = append(d.Nodes, n) }
	op := func(id, kind string, args ...string) { add(m.Apply(id, kind, args...)) }
	scalar := func(id string, v matrix.Float) { add(m.Constant(id, m.Float, v)) }
	control := func(group string, p m.Parameter) {
		p.Group = group
		d.Parameters = append(d.Parameters, p)
		add(m.Node{ID: p.ID, Op: "param", Ref: p.ID})
	}
	const volume = "Projection volume"
	control(volume, m.Parameter{ID: "vt0Table", Label: "Page table", Type: m.Texture2D, Asset: empty})
	control(volume, m.Parameter{ID: "vt1Atlas", Label: "Terrain color and height", Type: m.Texture2D, Asset: empty})
	control(volume, m.Parameter{ID: "vtLookup", Type: m.Sampler, Asset: "nearest"})
	control(volume, m.Parameter{ID: "vtLinear", Type: m.Sampler, Asset: "linear"})
	control(volume, m.Parameter{ID: "vtMin", Label: "World minimum", Type: m.Vec3, Default: []matrix.Float{-32, -16, -32}})
	control(volume, m.Parameter{ID: "vtMax", Label: "World maximum", Type: m.Vec3, Default: []matrix.Float{32, 16, 32}})
	control("Contact", libraryScalar("vtDistance", "Blend distance", 1, 0, 64))
	control("Contact", libraryTint("rock", "Rock", .26, .235, .2))
	control("Contact", libraryScalar("rockRoughness", "Rock roughness", .85, .02, 1))
	control("Contact", libraryScalar("terrainRoughness", "Terrain roughness", .58, .02, 1))
	scalar("zero", 0)
	scalar("one", 1)
	scalar("half", .5)
	scalar("byteScale", 255)
	scalar("heightRange", 254)
	scalar("epsilon", .00001)
	add(m.Constant("minimumSize", m.Vec3, .00001, .00001, .00001))
	op("world", "world_position")
	op("point", "xyz", "world")
	op("offset", "sub", "point", "vtMin")
	op("extent", "sub", "vtMax", "vtMin")
	op("size", "max", "extent", "minimumSize")
	op("relative", "div", "offset", "size")
	// Evaluate the true volume bounds before clamping lookup coordinates.
	// A point exactly on the maximum edge belongs to page 31, never page 0.
	op("upper", "one_minus", "relative")
	op("edge", "min", "relative", "upper")
	for _, axis := range []string{"x", "y", "z"} {
		op("edge"+axis, axis, "edge")
	}
	op("marginXZ", "min", "edgex", "edgez")
	op("margin", "min", "marginXZ", "edgey")
	op("inside", "step", "zero", "margin")
	op("east", "x", "relative")
	op("south", "z", "relative")
	op("projection", "vec2", "east", "south")
	add(m.Constant("low", m.Vec2, 0, 0))
	add(m.Constant("high", m.Vec2, .999999, .999999))
	op("bounded", "clamp", "projection", "low", "high")
	op("u", "x", "bounded")
	op("v", "y", "bounded")
	op("tableUV", "make_uv", "u", "v")
	op("table", "sample_level", "vt0Table", "vtLookup", "tableUV", "zero")
	op("residentCode", "z", "table")
	op("resident", "step", "half", "residentCode")
	op("pageX", "x", "table")
	op("pageY", "y", "table")
	op("encoded", "vec2", "pageX", "pageY")
	op("pageFloat", "mul", "encoded", "byteScale")
	add(m.Constant("half2", m.Vec2, .5, .5))
	op("biased", "add", "pageFloat", "half2")
	op("physical", "floor", "biased")
	// A 32x32 virtual page table addresses 8x8 physical tiles. Each
	// tile is 64x64 plus a one-pixel gutter on every edge.
	scalar("pages", 32)
	scalar("stride", 66)
	scalar("interior", 64)
	scalar("atlasSize", 528)
	add(m.Constant("border", m.Vec2, 1, 1))
	op("pageCoord", "mul", "bounded", "pages")
	op("local", "fract", "pageCoord")
	op("texel", "mul", "local", "interior")
	op("tile", "mul", "physical", "stride")
	op("tileStart", "add", "tile", "border")
	op("pixel", "add", "tileStart", "texel")
	op("atlasPoint", "div", "pixel", "atlasSize")
	op("atlasU", "x", "atlasPoint")
	op("atlasV", "y", "atlasPoint")
	op("atlasUV", "make_uv", "atlasU", "atlasV")
	op("terrain", "sample_level", "vt1Atlas", "vtLinear", "atlasUV", "zero")
	op("terrainColor", "rgb", "terrain")
	// Zero alpha means no surface. The remaining 255 possible codes
	// cover the full height interval, inclusive of both endpoints.
	op("alpha", "w", "terrain")
	op("heightCode", "mul", "alpha", "byteScale")
	op("covered", "step", "half", "heightCode")
	op("heightIndex", "sub", "heightCode", "one")
	op("height", "div", "heightIndex", "heightRange")
	op("pointHeight", "y", "relative")
	op("difference", "sub", "pointHeight", "height")
	op("heightScale", "y", "size")
	op("vertical", "mul", "difference", "heightScale")
	op("distance", "abs", "vertical")
	op("positiveWidth", "max", "vtDistance", "epsilon")
	op("away", "smoothstep", "zero", "positiveWidth", "distance")
	op("near", "one_minus", "away")
	op("enabled", "step", "epsilon", "vtDistance")
	op("validPage", "mul", "inside", "resident")
	op("validHit", "mul", "validPage", "covered")
	op("falloff", "mul", "near", "enabled")
	op("coverage", "mul", "validHit", "falloff")
	op("albedo", "mix", "rock", "terrainColor", "coverage")
	op("roughness", "mix", "rockRoughness", "terrainRoughness", "coverage")
	d.Outputs["color"], d.Outputs["roughness"] = "albedo", "roughness"
	return d, nil
}
