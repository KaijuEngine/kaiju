package material_workspace

import (
	"slices"
	"strings"

	"kaijuengine.com/localization"
	m "kaijuengine.com/materials"
	"kaijuengine.com/rendering/textures"
)

// Parameter descriptions belong to the material. For controls without one,
// identify built-in effects by their function and input, not the editable
// label (for example, Rain has two different controls labeled "Drops").
func parameterHelp(d *m.Document, p m.Parameter) string {
	return localizedParameterHelp(nil, d, p)
}

func localizedParameterHelp(messages *localization.Messages, d *m.Document, p m.Parameter) string {
	help := strings.TrimSpace(libraryParameter(messages, p.ID, "description", p.Description))
	if help == "" {
		help = parameterUsage(messages, d, p)
	}
	switch p.Type {
	case m.Sampler:
		help += " " + messages.Label("editor.material.help.samplingModes", "Linear blends neighboring texels. Nearest uses the closest texel.")
	case m.Texture2D, m.ColorTexture:
		if !textures.IsEmbeddedBaked(p.Asset) {
			help += " " + messages.Label("editor.material.help.textureChoice", "Choose a texture or enter its asset ID.")
		}
	case m.Int:
		help += " " + messages.Label("editor.material.help.integers", "Use whole numbers.")
	case m.Color:
		help += " " + messages.Label("editor.material.help.swatch", "Use the swatch or enter red, green and blue values.")
	}
	return help
}

func parameterUsage(messages *localization.Messages, d *m.Document, p m.Parameter) string {
	for _, n := range d.Nodes {
		if n.Op != "param" || n.Ref != p.ID {
			continue
		}
		if text, ok := presetHelp[p.ID]; ok && n.ID == p.ID && p.Label == text.label {
			return messages.Label(text.key, text.help)
		}
		for _, output := range []string{"color", "opacity", "roughness", "metallic", "emission", "position", "normal_map"} {
			if d.Outputs[output] == n.ID {
				return messages.FormatLabel("editor.material.more.direct", "Sets the material's {output} output directly unless a material instance overrides this value.", localization.Args{"output": output})
			}
		}
		if help := connectedInputHelp(messages, d, d.Nodes, n.ID); help != "" {
			return help
		}
	}
	for _, f := range d.Functions {
		for _, n := range f.Nodes {
			if n.Op != "param" || n.Ref != p.ID {
				continue
			}
			if p.ID == f.ID+"."+n.ID && (strings.HasPrefix(f.ID, "Curve") || strings.HasPrefix(f.ID, "Gradient")) {
				if text, ok := rampHelp[n.ID]; ok {
					return messages.Label(text.key, text.english)
				}
			}
			if help := connectedInputHelp(messages, d, f.Nodes, n.ID); help != "" {
				return messages.FormatLabel("editor.material.more.funcPrefix", "{id} function. {help}", localization.Args{"id": f.ID, "help": help})
			}
			return messages.FormatLabel("editor.material.more.defaultFunction", "Sets the default {type} value for {id} in function {function}. All calls share this parameter.", localization.Args{"type": p.Type, "id": p.ID, "function": f.ID})
		}
	}
	return messages.FormatLabel("editor.material.more.default", "Sets the default {type} value for {id}. Connect a reference to this parameter in the graph to use it.", localization.Args{"type": p.Type, "id": p.ID})
}

// For artist-created graphs, describe the actual connected input. A label
// alone doesn't tell us how a shader uses the value.
func connectedInputHelp(messages *localization.Messages, d *m.Document, nodes []m.Node, id string) string {
	for _, node := range nodes {
		i := slices.Index(node.Args, id)
		if i < 0 {
			continue
		}
		if node.Op != "call" {
			if op, ok := m.Lookup(node.Op); ok && i < len(op.Inputs) {
				return messages.FormatLabel("editor.material.more.opInput", "Sets the {pin} input of {node} ({op}). {detail}", localization.Args{"pin": op.Inputs[i].Name, "node": node.ID, "op": node.Op, "detail": opDescription(messages, op.Name, op.Description)})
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
			if text, ok := effectInputHelp[effect+"."+port]; builtin && ok {
				return messages.Label(text.key, text.english)
			}
			return messages.FormatLabel("editor.material.more.funcInput", "Sets the {pin} input of function {function} at node {node}.", localization.Args{"pin": port, "function": f.ID, "node": node.ID})
		}
	}
	return ""
}

// Keep editor explanations out of the serialized graph and its revision hash.
var presetHelp = map[string]struct{ label, key, help string }{
	"tint":        {"Tint", "editor.material.help.tint", "Sets the base RGB color before effects. On textured or vertex-painted surfaces it multiplies the sampled color."},
	"roughness":   {"Roughness", "editor.material.help.roughness", "Higher values broaden reflections and soften highlights. With an ORM map this scales its green channel."},
	"metallic":    {"Metallic", "editor.material.help.metallic", "Moves the surface from nonmetal at 0 toward metallic reflections at 1. With an ORM map this scales its blue channel."},
	"opacity":     {"Opacity", "editor.material.help.opacity", "Sets base coverage from transparent at 0 to opaque at 1. Glass can still become opaque at grazing angles."},
	"scale":       {"Grain", "editor.material.help.grain", "Sets the frequency of the dissolve noise in UV space. Higher values break the surface into finer patches."},
	"fire":        {"Burn line", "editor.material.help.burn", "Sets the RGB color of the narrow edge between dissolved and intact areas."},
	"strength":    {"Distortion", "editor.material.help.distortion", "Scales the horizontal offset used to sample scene color. Zero removes the heat shimmer."},
	"feedback":    {"Feedback", "editor.material.help.feedback", "Sets the maximum fraction of the previous frame mixed into nearby opaque pixels. Zero removes the echo."},
	"reach":       {"Depth range", "editor.material.help.depth", "Sets the camera depth at which the echo fades to zero. Increase it to include more distant surfaces."},
	"baseMap":     {"Base Color and Alpha", "editor.material.help.baseMap", "Supplies base color from RGB and multiplies coverage by the texture's alpha."},
	"linear":      {"Sampling", "editor.material.help.sampling", "Controls how the material samples its texture maps between texels."},
	"normalMap":   {"Normal", "editor.material.help.normals", "Supplies tangent-space normals that change the lighting direction across the surface."},
	"ormMap":      {"Occlusion, Roughness, Metallic", "editor.material.help.orm", "Supplies ambient occlusion in red, roughness in green and metallic in blue."},
	"emissiveMap": {"Emission", "editor.material.help.emission", "Supplies the color the surface emits independently of scene lighting."},
	"occlusion":   {"Occlusion", "editor.material.help.occlusion", "Multiplies the ORM texture's red channel. Lower values reduce ambient light on the surface."},
	"emissive":    {"Emission Scale", "editor.material.help.emissive", "Multiplies the emission texture's brightness. Zero removes emission."},
}

type materialHelp struct{ key, english string }

var rampHelp = map[string]materialHelp{
	"start":  {"editor.material.help.rampStart", "Sets the ramp output at input position 0."},
	"middle": {"editor.material.help.rampMiddle", "Sets the ramp output at the adjustable middle position."},
	"end":    {"editor.material.help.rampEnd", "Sets the ramp output at input position 1."},
	"pivot":  {"editor.material.help.pivot", "Moves the middle stop along the input range, changing the span of both transitions."},
	"easing": {"editor.material.help.easing", "Blends between linear interpolation at 0 and smooth transitions that flatten at the stops at 1."},
}

var effectInputHelp = map[string]materialHelp{
	"cel.shadow":      {"editor.material.help.celShadow", "Multiplies the base color in shaded areas. White keeps the original color and black makes the shadows fully dark."},
	"highlight.tint":  {"editor.material.help.highlightTint", "Sets the color and brightness added where the key light reflects toward the camera."},
	"highlight.width": {"editor.material.help.highlightWidth", "Sets how far the highlight extends from the reflection direction. Increase it for a larger bright area."},
	"coat.tint":       {"editor.material.help.coatTint", "Sets the color and brightness of the glossy reflection added over the base surface."},
	"rim.tint":        {"editor.material.help.rimTint", "Sets the color added at grazing angles along the silhouette."},
	"rim.intensity":   {"editor.material.help.rimIntensity", "Multiplies the rim color before adding it to the surface. Zero removes the glow."},
	"halftone.ink":    {"editor.material.help.halftone", "Sets the color of the printed halftone dots."},
	"hatch.ink":       {"editor.material.help.hatch", "Sets the color of the intersecting hatch lines in shaded areas."},
	"weave.scale":     {"editor.material.help.weaveScale", "Sets how often the threads repeat across the UVs. Higher values make the weave finer."},
	"weave.depth":     {"editor.material.help.weaveDepth", "Controls how strongly the thread pattern darkens the base color. Zero leaves it unchanged."},
	"brushed.scale":   {"editor.material.help.brushScale", "Sets the frequency of the brushed grain in UV space. Higher values make the streaks finer."},
	"brushed.depth":   {"editor.material.help.brushDepth", "Controls how much the brushed grooves darken the base color. Zero removes the contrast."},
	"snow.tint":       {"editor.material.help.snowTint", "Sets the color of snow before the noise pattern varies its brightness."},
	"snow.scale":      {"editor.material.help.snowScale", "Scales the UV coordinates used for snow noise. Increasing this value makes clumps smaller."},
	"dust.tint":       {"editor.material.help.dustTint", "Sets the color mixed into the surface wherever dust accumulates."},
	"dust.scale":      {"editor.material.help.dustScale", "Sets the frequency of the dust noise. Higher values produce finer grains."},
	"moss.tint":       {"editor.material.help.mossTint", "Sets the color of moss before the growth pattern varies its brightness."},
	"moss.scale":      {"editor.material.help.mossScale", "Sets how frequently moss patches repeat in UV space. Higher values make smaller patches."},
	"wet.scale":       {"editor.material.help.wetScale", "Sets how frequently wet patches repeat in UV space. Higher values break them into smaller areas."},
	"wet.dampen":      {"editor.material.help.dampen", "Darkens the base color in wet patches before adding the sheen. A value of 1 removes the underlying color there."},
	"wet.tint":        {"editor.material.help.wetTint", "Sets the sheen added at grazing angles in wet areas."},
	"frost.scale":     {"editor.material.help.frostScale", "Sets the frequency of the frost pattern. Higher values make finer crystals."},
	"frost.tint":      {"editor.material.help.frostTint", "Sets the color of frost on the surface and around its edges."},
	"rain.scale":      {"editor.material.help.rainScale", "Scales the rain pattern in UV space. Higher values make streaks smaller and more numerous."},
	"rain.tint":       {"editor.material.help.rainTint", "Sets the color and brightness added by each rain streak."},
	"ripple.scale":    {"editor.material.help.rippleScale", "Sets the number of wave cycles per vertical UV unit and the frequency of the noise breaking up the crests."},
	"ripple.tint":     {"editor.material.help.rippleTint", "Sets the color added to the crests of the waves."},
	"scan.scale":      {"editor.material.help.scanScale", "Sets the number of bright and dark scan cycles per vertical UV unit."},
	"shield.scale":    {"editor.material.help.shieldScale", "Scales the rotated diamond grid. Higher values fit more cells across the surface."},
	"shield.speed":    {"editor.material.help.shieldSpeed", "Sets the lattice pulse rate in radians per second. Zero holds it at peak brightness."},
	"shield.tint":     {"editor.material.help.shieldTint", "Sets the color and brightness of the glowing grid lines."},
	"magic.scale":     {"editor.material.help.magicScale", "Scales the noise used for glowing veins. Higher values create a finer pattern."},
	"magic.speed":     {"editor.material.help.magicSpeed", "Sets the glow pulse rate in radians per second. Zero holds it at peak brightness."},
	"magic.tint":      {"editor.material.help.magicTint", "Sets the color and brightness added along the glowing veins."},
}
