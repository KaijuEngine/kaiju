package material_workspace

import (
	"fmt"
	"slices"
	"strings"

	m "kaijuengine.com/materials"
	"kaijuengine.com/rendering/textures"
)

// Parameter descriptions belong to the material. For controls without one,
// identify built-in effects by their function and input, not the editable
// label (for example, Rain has two different controls labeled "Drops").
func parameterHelp(d *m.Document, p m.Parameter) string {
	help := strings.TrimSpace(p.Description)
	if help == "" {
		help = parameterUsage(d, p)
	}
	switch p.Type {
	case m.Sampler:
		help += " Linear blends neighboring texels. Nearest uses the closest texel."
	case m.Texture2D, m.ColorTexture:
		if !textures.IsEmbeddedBaked(p.Asset) {
			help += " Choose a texture or enter its asset ID."
		}
	case m.Int:
		help += " Use whole numbers."
	case m.Color:
		help += " Use the swatch or enter red, green and blue values."
	}
	return help
}

func parameterUsage(d *m.Document, p m.Parameter) string {
	for _, n := range d.Nodes {
		if n.Op != "param" || n.Ref != p.ID {
			continue
		}
		if text, ok := presetHelp[p.ID]; ok && n.ID == p.ID && p.Label == text.label {
			return text.help
		}
		for _, output := range []string{"color", "opacity", "roughness", "metallic", "emission", "position", "normal_map"} {
			if d.Outputs[output] == n.ID {
				return "Sets the material's " + output + " output directly unless a material instance overrides this value."
			}
		}
		if help := connectedInputHelp(d, d.Nodes, n.ID); help != "" {
			return help
		}
	}
	for _, f := range d.Functions {
		for _, n := range f.Nodes {
			if n.Op != "param" || n.Ref != p.ID {
				continue
			}
			if p.ID == f.ID+"."+n.ID && (strings.HasPrefix(f.ID, "Curve") || strings.HasPrefix(f.ID, "Gradient")) {
				if text := rampHelp[n.ID]; text != "" {
					return text
				}
			}
			if help := connectedInputHelp(d, f.Nodes, n.ID); help != "" {
				return f.ID + " function. " + help
			}
			return fmt.Sprintf("Sets the default %s value for %s in function %s. All calls share this parameter.", p.Type, p.ID, f.ID)
		}
	}
	return fmt.Sprintf("Sets the default %s value for %s. Connect a reference to this parameter in the graph to use it.", p.Type, p.ID)
}

// For artist-created graphs, describe the actual connected input. A label
// alone doesn't tell us how a shader uses the value.
func connectedInputHelp(d *m.Document, nodes []m.Node, id string) string {
	for _, node := range nodes {
		i := slices.Index(node.Args, id)
		if i < 0 {
			continue
		}
		if node.Op != "call" {
			if op, ok := m.Lookup(node.Op); ok && i < len(op.Inputs) {
				return fmt.Sprintf("Sets the %s input of %s (%s). %s", op.Inputs[i].Name, node.ID, node.Op, op.Description)
			}
			continue
		}
		for _, f := range d.Functions {
			if f.ID != node.Ref || i >= len(f.Inputs) {
				continue
			}
			port := f.Inputs[i].ID
			effect, builtin := strings.CutPrefix(f.ID, "effect.")
			if layer, local := strings.CutSuffix(f.ID, ".local"); local && strings.HasPrefix(layer, "layer.") {
				effect = strings.TrimRight(strings.TrimPrefix(layer, "layer."), "0123456789")
				builtin = true
			}
			if text := effectInputHelp[effect+"."+port]; builtin && text != "" {
				return text
			}
			return fmt.Sprintf("Sets the %s input of function %s at node %s.", port, f.ID, node.ID)
		}
	}
	return ""
}

// Keep editor explanations out of the serialized graph and its revision hash.
var presetHelp = map[string]struct{ label, help string }{
	"tint":        {"Tint", "Sets the base RGB color before effects. On textured or vertex-painted surfaces it multiplies the sampled color."},
	"roughness":   {"Roughness", "Higher values broaden reflections and soften highlights. With an ORM map this scales its green channel."},
	"metallic":    {"Metallic", "Moves the surface from nonmetal at 0 toward metallic reflections at 1. With an ORM map this scales its blue channel."},
	"opacity":     {"Opacity", "Sets base coverage from transparent at 0 to opaque at 1. Glass can still become opaque at grazing angles."},
	"scale":       {"Grain", "Sets the frequency of the dissolve noise in UV space. Higher values break the surface into finer patches."},
	"fire":        {"Burn line", "Sets the RGB color of the narrow edge between dissolved and intact areas."},
	"strength":    {"Distortion", "Scales the horizontal offset used to sample scene color. Zero removes the heat shimmer."},
	"feedback":    {"Feedback", "Sets the maximum fraction of the previous frame mixed into nearby opaque pixels. Zero removes the echo."},
	"reach":       {"Depth range", "Sets the camera depth at which the echo fades to zero. Increase it to include more distant surfaces."},
	"baseMap":     {"Base Color and Alpha", "Supplies base color from RGB and multiplies coverage by the texture's alpha."},
	"linear":      {"Sampling", "Controls how the material samples its texture maps between texels."},
	"normalMap":   {"Normal", "Supplies tangent-space normals that change the lighting direction across the surface."},
	"ormMap":      {"Occlusion, Roughness, Metallic", "Supplies ambient occlusion in red, roughness in green and metallic in blue."},
	"emissiveMap": {"Emission", "Supplies the color the surface emits independently of scene lighting."},
	"occlusion":   {"Occlusion", "Multiplies the ORM texture's red channel. Lower values reduce ambient light on the surface."},
	"emissive":    {"Emission Scale", "Multiplies the emission texture's brightness. Zero removes emission."},
}

var rampHelp = map[string]string{
	"start":  "Sets the ramp output at input position 0.",
	"middle": "Sets the ramp output at the adjustable middle position.",
	"end":    "Sets the ramp output at input position 1.",
	"pivot":  "Moves the middle stop along the input range, changing the span of both transitions.",
	"easing": "Blends between linear interpolation at 0 and smooth transitions that flatten at the stops at 1.",
}

var effectInputHelp = map[string]string{
	"cel.shadow":      "Multiplies the base color in shaded areas. White keeps the original color and black makes the shadows fully dark.",
	"highlight.tint":  "Sets the color and brightness added where the key light reflects toward the camera.",
	"highlight.width": "Sets how far the highlight extends from the reflection direction. Increase it for a larger bright area.",
	"coat.tint":       "Sets the color and brightness of the glossy reflection added over the base surface.",
	"rim.tint":        "Sets the color added at grazing angles along the silhouette.",
	"rim.intensity":   "Multiplies the rim color before adding it to the surface. Zero removes the glow.",
	"halftone.ink":    "Sets the color of the printed halftone dots.",
	"hatch.ink":       "Sets the color of the intersecting hatch lines in shaded areas.",
	"weave.scale":     "Sets how often the threads repeat across the UVs. Higher values make the weave finer.",
	"weave.depth":     "Controls how strongly the thread pattern darkens the base color. Zero leaves it unchanged.",
	"brushed.scale":   "Sets the frequency of the brushed grain in UV space. Higher values make the streaks finer.",
	"brushed.depth":   "Controls how much the brushed grooves darken the base color. Zero removes the contrast.",
	"snow.tint":       "Sets the color of snow before the noise pattern varies its brightness.",
	"snow.scale":      "Scales the UV coordinates used for snow noise. Increasing this value makes clumps smaller.",
	"dust.tint":       "Sets the color mixed into the surface wherever dust accumulates.",
	"dust.scale":      "Sets the frequency of the dust noise. Higher values produce finer grains.",
	"moss.tint":       "Sets the color of moss before the growth pattern varies its brightness.",
	"moss.scale":      "Sets how frequently moss patches repeat in UV space. Higher values make smaller patches.",
	"wet.scale":       "Sets how frequently wet patches repeat in UV space. Higher values break them into smaller areas.",
	"wet.dampen":      "Darkens the base color in wet patches before adding the sheen. A value of 1 removes the underlying color there.",
	"wet.tint":        "Sets the sheen added at grazing angles in wet areas.",
	"frost.scale":     "Sets the frequency of the frost pattern. Higher values make finer crystals.",
	"frost.tint":      "Sets the color of frost on the surface and around its edges.",
	"rain.scale":      "Scales the rain pattern in UV space. Higher values make streaks smaller and more numerous.",
	"rain.tint":       "Sets the color and brightness added by each rain streak.",
	"ripple.scale":    "Sets the number of wave cycles per vertical UV unit and the frequency of the noise breaking up the crests.",
	"ripple.tint":     "Sets the color added to the crests of the waves.",
	"scan.scale":      "Sets the number of bright and dark scan cycles per vertical UV unit.",
	"shield.scale":    "Scales the rotated diamond grid. Higher values fit more cells across the surface.",
	"shield.speed":    "Sets the lattice pulse rate in radians per second. Zero holds it at peak brightness.",
	"shield.tint":     "Sets the color and brightness of the glowing grid lines.",
	"magic.scale":     "Scales the noise used for glowing veins. Higher values create a finer pattern.",
	"magic.speed":     "Sets the glow pulse rate in radians per second. Zero holds it at peak brightness.",
	"magic.tint":      "Sets the color and brightness added along the glowing veins.",
}
