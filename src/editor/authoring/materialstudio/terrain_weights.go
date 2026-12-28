// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	m "kaijuengine.com/materials"
	"kaijuengine.com/rendering/textures"
)

// terrainWeights builds a normal editable PBR graph. The two data samplers
// sort in the same order as the section's texture overrides. The embedded
// neutral maps also let the artist open the material outside a terrain.
func terrainWeights(name string) (m.Document, error) {
	d := m.New(name, m.DomainSurface)
	add := func(nodes ...m.Node) { d.Nodes = append(d.Nodes, nodes...) }
	param := func(p m.Parameter) {
		p.Group = "Terrain"
		d.Parameters = append(d.Parameters, p)
		add(m.Node{ID: p.ID, Op: "param", Ref: p.ID})
	}
	neutral, err := textures.EncodeLinearRGBA8(1, 1, []byte{0, 0, 0, 0})
	if err != nil {
		return d, err
	}
	param(m.Parameter{ID: "filter", Type: m.Sampler, Asset: "linear"})
	add(m.Apply("uv", "uv"), m.Constant("baseLevel", m.Float, 0))
	for _, page := range []struct{ id, label string }{
		{"atlas0", "Soil, Gravel, Grass, Moss"},
		{"atlas1", "Snow, Wetness"},
	} {
		param(m.Parameter{ID: page.id, Label: page.label, Type: m.Texture2D, Asset: textures.EmbedBaked(neutral)})
		// Coarser generated mips can cross disconnected UV charts.
		add(m.Apply(page.id+"Weights", "sample_level", page.id, "filter", "uv", "baseLevel"))
	}
	param(libraryTint("rock", "Rock", .26, .235, .20))
	base := "rock"
	for _, layer := range []struct {
		tint            m.Parameter
		component, page string
	}{
		{libraryTint("soil", "Soil", .16, .095, .046), "x", "atlas0Weights"},
		{libraryTint("gravel", "Gravel", .37, .32, .25), "y", "atlas0Weights"},
		{libraryTint("grass", "Grass", .18, .245, .057), "z", "atlas0Weights"},
		{libraryTint("moss", "Moss", .067, .105, .032), "w", "atlas0Weights"},
		{libraryTint("snow", "Snow", .87, .89, .93), "x", "atlas1Weights"},
	} {
		param(layer.tint)
		key := layer.tint.ID
		add(m.Apply(key+"Weight", layer.component, layer.page), m.Apply(key+"Mix", "mix", base, key, key+"Weight"))
		base = key + "Mix"
	}
	param(libraryScalar("dry", "Dry roughness", .86, .02, 1))
	param(libraryScalar("wet", "Wet roughness", .18, .02, 1))
	param(libraryScalar("darken", "Wet reflectance", .43, 0, 1))
	add(m.Apply("wetness", "y", "atlas1Weights"), m.Apply("dark", "mul", base, "darken"),
		m.Apply("albedo", "mix", base, "dark", "wetness"), m.Apply("roughness", "mix", "dry", "wet", "wetness"),
		m.Apply("vertex", "vertex_color"), m.Apply("tint", "rgb", "vertex"), m.Apply("pigment", "mul", "albedo", "tint"))
	d.Outputs["color"] = "pigment"
	d.Outputs["roughness"] = "roughness"
	return d, nil
}
