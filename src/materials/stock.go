// Copyright (c) 2015-present Brent Farris. MIT License.

package materials

import (
	"maps"
	"slices"
	"strings"
	"sync"

	"kaijuengine.com/matrix"
)

var compiledStockPBR = sync.OnceValues(func() (Program, error) {
	return Compile(StockPBR())
})

// MatchesStockPBR checks the executable graph assumed by surface GI. Slot
// names alone cannot distinguish a rotated UV, a different ORM channel or
// a custom emission expression. Ignore source locations, instance defaults
// and texture identities. The CPU donor sampler requires linear filtering.
func (p Program) MatchesStockPBR() bool {
	stock, err := compiledStockPBR()
	if err != nil || p.Domain != stock.Domain || len(p.Modules) != len(stock.Modules) ||
		len(p.Reflection.Varyings) != 0 {
		return false
	}
	for _, r := range p.Reflection.Resources {
		if r.Type == Sampler && r.Asset != "" && !strings.EqualFold(r.Asset, "linear") {
			return false
		}
	}
	for i, m := range p.Modules {
		ref := stock.Modules[i]
		if m.Stage != ref.Stage || !maps.Equal(m.Outputs, ref.Outputs) ||
			!slices.EqualFunc(m.Instructions, ref.Instructions, func(a, b Instruction) bool {
				return a.Op == b.Op && a.Type == b.Type && a.Name == b.Name &&
					slices.Equal(a.Args, b.Args) && slices.Equal(a.Value, b.Value)
			}) {
			return false
		}
	}
	return true
}

// StockUnlit returns a fresh editable mesh material with the engine's white
// texture, vertex colors, tint and opacity. All mesh and blend permutations
// use the same graph. Select them when building the material.
func StockUnlit() Document {
	return stockMesh("Unlit", DomainUnlit)
}

// StockPBR returns the standard metallic/roughness mesh material. ORM packs
// occlusion, perceptual roughness and metallic in RGB. The alpha of the base
// texture controls coverage, including in generated masked shadow passes.
func StockPBR() Document {
	d := stockMesh("PBR", DomainSurface)
	addStockParameters(&d,
		Parameter{ID: "normalMap", Type: Texture2D, Asset: "pbr_default_normal.png", Label: "Normal"},
		Parameter{ID: "ormMap", Type: Texture2D, Asset: "pbr_default_metallic_roughness.png", Label: "Occlusion, Roughness, Metallic"},
		Parameter{ID: "emissiveMap", Type: ColorTexture, Asset: "blank_square.png", Label: "Emission"},
		Parameter{ID: "roughness", Type: Float, Default: []matrix.Float{1}, Label: "Roughness"},
		Parameter{ID: "metallic", Type: Float, Default: []matrix.Float{1}, Label: "Metallic"},
		Parameter{ID: "occlusion", Type: Float, Default: []matrix.Float{1}, Label: "Occlusion"},
		Parameter{ID: "emissive", Type: Float, Default: []matrix.Float{1}, Label: "Emission Scale"},
	)
	d.Nodes = append(d.Nodes,
		Apply("normalSample", "sample", "normalMap", "linear", "uv"),
		Apply("orm", "sample", "ormMap", "linear", "uv"),
		Apply("ao", "x", "orm"), Apply("rough", "y", "orm"), Apply("metal", "z", "orm"),
		Apply("ambientOcclusion", "mul", "ao", "occlusion"), Apply("perceptualRoughness", "mul", "rough", "roughness"),
		Apply("metalness", "mul", "metal", "metallic"),
		Apply("emissiveColor", "sample", "emissiveMap", "linear", "uv"),
		Apply("radiance", "mul", "emissiveColor", "emissive"),
	)
	d.Outputs["normal_map"] = "normalSample"
	d.Outputs["metallic"] = "metalness"
	d.Outputs["roughness"] = "perceptualRoughness"
	d.Outputs["occlusion"] = "ambientOcclusion"
	d.Outputs["emission"] = "radiance"
	return d
}

func stockMesh(name string, domain Domain) Document {
	d := New(name, domain)
	addStockParameters(&d,
		Parameter{ID: "baseMap", Type: Texture2D, Asset: "square.png", Label: "Base Color and Alpha"},
		Parameter{ID: "linear", Type: Sampler, Asset: "Linear", Label: "Sampling"},
		Parameter{ID: "tint", Type: Color, Default: []matrix.Float{1, 1, 1}, Label: "Tint"},
		Parameter{ID: "opacity", Type: Float, Default: []matrix.Float{1}, Label: "Opacity"},
	)
	d.Nodes = append(d.Nodes,
		Apply("uv", "uv"), Apply("base", "sample", "baseMap", "linear", "uv"),
		Apply("mesh", "vertex_color"), Apply("meshRGB", "rgb", "mesh"), Apply("meshA", "w", "mesh"),
		Apply("mapRGB", "rgb", "base"), Apply("mapA", "w", "base"), Apply("mapColor", "srgb_to_linear", "mapRGB"),
		Apply("meshTint", "mul", "meshRGB", "tint"), Apply("baseColor", "mul", "mapColor", "meshTint"),
		Apply("meshAlpha", "mul", "meshA", "opacity"), Apply("coverage", "mul", "mapA", "meshAlpha"),
	)
	d.Outputs["color"] = "baseColor"
	d.Outputs["opacity"] = "coverage"
	return d
}

func addStockParameters(d *Document, p ...Parameter) {
	d.Parameters = append(d.Parameters, p...)
	for _, field := range p {
		d.Nodes = append(d.Nodes, Node{ID: field.ID, Op: "param", Ref: field.ID})
	}
}
