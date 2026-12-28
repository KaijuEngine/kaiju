// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"fmt"
	"strings"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// Preset includes the renderer options required by the editable document.
type Preset struct {
	ID, Name, Category, Description, Blend string
	PBR                                    bool
}

type libraryRecipe struct {
	Preset
	tint                         matrix.Vec3
	opacity, roughness, metallic matrix.Float
	effects                      string
}

var recipes = []libraryRecipe{
	{Preset: Preset{"rvt-writer", "RVT Output", "Environment", "Write surface color, world normal, roughness, specular and height into a runtime virtual texture.", "opaque", true}},
	{Preset: Preset{"rvt-receiver", "RVT Sample", "Environment", "Blend a surface with a runtime virtual texture near the projected material.", "opaque", true}},
	{Preset: Preset{"terrain-vt-receiver", "Mesh Terrain Receiver", "Environment", "Blend a placed rock with the terrain color and roughness near contact inside a terrain projection volume.", "opaque", true}},
	{Preset: Preset{"terrain-water", "Mesh Terrain Water", "Environment", "Flowing river ripples, depth tint, whitecaps and grazing reflections from a Mesh Terrain water surface.", "transparent", true}},
	{Preset: Preset{"terrain-weights", "Mesh Terrain Weights", "Environment", "Blend rock, soil, gravel, grass, moss, snow and wetness from two Mesh Terrain weight maps.", "opaque", true}},
	{Preset: Preset{"pbr", "PBR", "Standard", "Textured metallic, roughness, occlusion, normal and emission maps.", "opaque", true}},
	{Preset: Preset{"unlit", "Unlit", "Standard", "Texture, vertex color and artist tint without lighting.", "opaque", false}},
	{Preset{"glass", "Glass", "Standard", "Tinted transparent PBR with grazing-angle coverage.", "transparent", true}, matrix.Vec3{.60, .92, .98}, .22, .08, 0, ""},
	{Preset{"metal", "Metal", "Standard", "Copper with directional brush marks.", "opaque", true}, matrix.Vec3{.95, .52, .33}, 1, .29, .98, "brushed"},
	{Preset{"plastic", "Plastic", "Standard", "Smooth cherry-red polymer.", "opaque", true}, matrix.Vec3{.71, .035, .048}, 1, .27, 0, ""},
	{Preset{"fabric", "Fabric", "Standard", "Sapphire cloth with interlaced threads.", "opaque", true}, matrix.Vec3{.088, .19, .5}, 1, .87, 0, "weave"},
	{Preset{"clear-coat", "Clear Coat", "Standard", "Lacquer approximation with a tight second glint.", "opaque", true}, matrix.Vec3{.06, .35, .19}, 1, .23, .13, "coat"},
	{Preset{"toon-glass", "Toon Glass", "Stylized", "Aqua glass with hard key reflections and luminous edges.", "transparent", false}, matrix.Vec3{.055, .61, .83}, .37, 0, 0, "toon highlight rim"},
	{Preset{"toon", "Toon Lighting", "Stylized", "Three warm steps from light to shadow.", "opaque", false}, matrix.Vec3{1, .52, .11}, 1, 0, 0, "toon"},
	{Preset{"vertex-toon", "Vertex Color Toon", "Stylized", "Keep painted mesh colors under cel shadows, highlights and a narrow rim.", "opaque", false}, matrix.Vec3{1, 1, 1}, 1, 0, 0, "cel highlight rim"},
	{Preset{"painted", "Painted Highlight", "Stylized", "Hard-edged reflected strokes on cel-shaded porcelain.", "opaque", false}, matrix.Vec3{.5, .28, .72}, 1, 0, 0, "cel highlight"},
	{Preset{"cel", "Cel Shading", "Stylized", "Cool graphic shadows on vermilion.", "opaque", false}, matrix.Vec3{.94, .18, .08}, 1, 0, 0, "cel"},
	{Preset{"halftone", "Halftone", "Stylized", "Comic print dots sized by light angle.", "opaque", false}, matrix.Vec3{.98, .73, .54}, 1, 0, 0, "halftone"},
	{Preset{"hatch", "Cross Hatching", "Stylized", "Diagonal pen strokes on warm paper.", "opaque", false}, matrix.Vec3{.98, .88, .64}, 1, 0, 0, "hatch"},
	{Preset{"water", "Stylized Water", "Stylized", "Rolling foam, vertex waves and an illuminated edge.", "transparent", false}, matrix.Vec3{.02, .32, .62}, .67, 0, 0, "ripple rim"},
	{Preset{"snow", "Snow", "Environment", "Snow settling on the upper slopes of a rock.", "opaque", true}, matrix.Vec3{.14, .13, .17}, 1, .82, 0, "snow"},
	{Preset{"moss", "Moss", "Environment", "Green lichen growing along stone faces.", "opaque", true}, matrix.Vec3{.22, .21, .18}, 1, .85, 0, "moss"},
	{Preset{"wet", "Wetness", "Environment", "Dark rain patches on glazed stone.", "opaque", true}, matrix.Vec3{.29, .26, .24}, 1, .21, 0, "wet"},
	{Preset{"dust", "Dust", "Environment", "Layered grit over midnight blue paint.", "opaque", true}, matrix.Vec3{.021, .045, .14}, 1, .68, .28, "dust"},
	{Preset{"rain", "Rain", "Environment", "Streaking droplets on a transparent pane.", "transparent", false}, matrix.Vec3{.08, .17, .27}, .48, 0, 0, "rain rim"},
	{Preset{"ice", "Ice", "Environment", "Granular frost over turquoise ice.", "transparent", true}, matrix.Vec3{.029, .4, .64}, .82, .38, .05, "frost"},
	{Preset{"dissolve", "Dissolve", "Effects", "Animated by the progress control, with a hot cutout edge.", "masked", false}, matrix.Vec3{.14, .025, .011}, 1, 0, 0, ""},
	{Preset{"hologram", "Hologram", "Effects", "Rolling cyan scan lines with an electric rim.", "transparent", false}, matrix.Vec3{.012, .64, 1.3}, .52, 0, 0, "scan rim"},
	{Preset{"force-field", "Force Field", "Effects", "Pulsing lattice over a translucent force field.", "transparent", false}, matrix.Vec3{.02, .12, .28}, .36, 0, 0, "shield rim"},
	{Preset{"heat", "Heat Distortion", "Effects", "Rippling scene color for a screen-aligned quad with screen UVs.", "transparent", false}, matrix.Vec3{1, .96, .89}, .81, 0, 0, ""},
	{Preset{"shield", "Energy Shield", "Effects", "Violet energy grid crossed by scanning bands.", "transparent", false}, matrix.Vec3{.3, .034, .68}, .60, 0, 0, "shield scan"},
	{Preset{"magic", "Magical Emission", "Effects", "Pulsing veins of violet light on a dark core.", "opaque", false}, matrix.Vec3{.055, .009, .11}, 1, 0, 0, "magic rim"},
}

// Presets includes non-mesh targets. Library remains the list of surface
// recipes suitable for mesh-specific tools such as layer import and baking.
func Presets() []Preset {
	return append([]Preset{
		{"camera-effect", "Camera Effect", "Camera", "Full-screen pass through. Start with the previous display image.", "opaque", false},
		{"camera-echo", "Depth Echo", "Camera", "Depth-masked feedback from the previous frame, animated by time.", "opaque", false},
	}, Library()...)
}

func Library() []Preset {
	presets := make([]Preset, len(recipes))
	for i, r := range recipes {
		presets[i] = r.Preset
	}
	return presets
}

func NewPreset(id string) (materials.Document, error) {
	if id == "camera-effect" || id == "camera-echo" {
		return cameraPreset(id), nil
	}
	for _, r := range recipes {
		if id == r.ID {
			return r.build()
		}
	}
	return materials.Document{}, fmt.Errorf("unknown material preset %q", id)
}

func (r libraryRecipe) build() (materials.Document, error) {
	switch r.ID {
	case "rvt-writer", "rvt-receiver":
		return rvtPreset(r.Name, r.ID == "rvt-writer")
	case "terrain-vt-receiver":
		return terrainReceiver(r.Name)
	case "terrain-water":
		return terrainWater(r.Name), nil
	case "terrain-weights":
		return terrainWeights(r.Name)
	case "unlit":
		return materials.StockUnlit(), nil
	case "pbr":
		return materials.StockPBR(), nil
	}
	d := materials.New(r.Name, materials.DomainSurface)
	control := func(p materials.Parameter) {
		p.Group = "Body"
		d.Parameters = append(d.Parameters, p)
		d.Nodes = append(d.Nodes, materials.Node{ID: p.ID, Op: "param", Ref: p.ID})
	}
	control(libraryTint("tint", "Tint", r.tint[0], r.tint[1], r.tint[2]))
	d.Outputs["color"] = "tint"
	if r.PBR {
		control(libraryScalar("roughness", "Roughness", r.roughness, .02, 1))
		control(libraryScalar("metallic", "Metallic", r.metallic, 0, 1))
		d.Outputs["roughness"] = "roughness"
		d.Outputs["metallic"] = "metallic"
	}
	if r.Blend == "transparent" {
		control(libraryScalar("opacity", "Opacity", r.opacity, 0, 1))
		d.Outputs["opacity"] = "opacity"
	}
	switch r.ID {
	case "vertex-toon":
		d.Nodes = append(d.Nodes,
			materials.Apply("pigment", "vertex_color"),
			materials.Apply("paint", "rgb", "pigment"),
			materials.Apply("painted", "mul", "paint", "tint"))
		d.Outputs["color"] = "painted"
	case "glass", "toon-glass":
		control(libraryScalar("falloff", "Edge density", 3, .2, 12))
		d.Nodes = append(d.Nodes,
			materials.Apply("normal", "normal"), materials.Apply("view", "view"),
			materials.Apply("edge", "fresnel", "normal", "view", "falloff"),
			materials.Constant("solid", materials.Float, 1),
			materials.Apply("coverage", "mix", "opacity", "solid", "edge"))
		d.Outputs["opacity"] = "coverage"
	case "water":
		control(libraryScalar("height", "Wave height", .025, 0, .3))
		d.Nodes = append(d.Nodes,
			materials.Apply("position", "position"), materials.Apply("x", "x", "position"),
			materials.Constant("frequency", materials.Float, 8), materials.Apply("angle", "mul", "x", "frequency"),
			materials.Apply("time", "time"), materials.Apply("phase", "add", "time", "angle"),
			materials.Apply("wave", "sin", "phase"), materials.Apply("elevation", "mul", "height", "wave"),
			materials.Constant("zero", materials.Float, 0), materials.Apply("delta", "vec3", "zero", "elevation", "zero"),
			materials.Apply("crest", "add", "position", "delta"))
		d.Outputs["position"] = "crest"
	case "dissolve":
		control(libraryScalar("scale", "Grain", 13, 1, 70))
		control(libraryScalar("progress", "Progress", .43, 0, 1))
		control(libraryTint("fire", "Burn line", 4, .4, .02))
		d.Nodes = append(d.Nodes,
			materials.Apply("uv", "uv"), materials.Apply("grid", "mul", "uv", "scale"),
			materials.Apply("noise", "noise", "grid"), materials.Apply("coverage", "step", "progress", "noise"),
			materials.Constant("width", materials.Float, .074), materials.Apply("upper", "add", "progress", "width"),
			materials.Apply("edge", "smoothstep", "progress", "upper", "noise"),
			materials.Apply("embers", "mix", "fire", "tint", "edge"))
		d.Outputs["color"] = "embers"
		d.Outputs["opacity"] = "coverage"
	case "heat":
		control(libraryScalar("strength", "Distortion", .042, 0, .15))
		d.Nodes = append(d.Nodes,
			materials.Apply("uv", "uv"), materials.Apply("time", "time"), materials.Constant("zero", materials.Float, 0),
			materials.Apply("offset", "make_uv", "zero", "time"), materials.Constant("scale", materials.Float, 14),
			materials.Apply("grid", "mul", "uv", "scale"), materials.Apply("field", "add", "grid", "offset"),
			materials.Apply("noise", "noise", "field"), materials.Constant("half", materials.Float, .5),
			materials.Apply("wave", "sub", "noise", "half"), materials.Apply("shift", "mul", "wave", "strength"),
			materials.Apply("delta", "make_uv", "shift", "zero"), materials.Apply("warped", "add", "uv", "delta"),
			materials.Apply("scene", "scene_color", "warped"), materials.Apply("mirage", "mul", "scene", "tint"))
		d.Outputs["color"] = "mirage"
	}
	for _, effect := range strings.Fields(r.effects) {
		if err := AddLayer(&d, effect); err != nil {
			return materials.Document{}, err
		}
	}
	if r.ID == "vertex-toon" {
		// The full-strength glass effects would obscure dark painted details.
		Parameter(&d, "layer.cel.shadow").Default = []matrix.Float{.58, .6, .8}
		Parameter(&d, "layer.highlight.tint").Default = []matrix.Float{.14, .12, .08}
		Parameter(&d, "layer.highlight.width").Default = []matrix.Float{.045}
		Parameter(&d, "layer.rim.intensity").Default = []matrix.Float{.18}
		Parameter(&d, "layer.rim.power").Default = []matrix.Float{5}
	}
	return d, nil
}
