// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"fmt"
	"slices"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// Effect identifies a library function with color in, color out and optional
// additional artist controls. Instances share a definition within a document.
type Effect struct {
	ID, Name, Category, Description string
}

func Effects() []Effect {
	return []Effect{
		{"toon", "Toon lighting", "Lighting", "Discrete light bands with an adjustable shadow floor."},
		{"cel", "Cel shadows", "Lighting", "Two-tone shade with an art-directed shadow color."},
		{"highlight", "Painted highlight", "Lighting", "Sharp reflection from the key light with a feathered edge."},
		{"rim", "Fresnel rim", "Lighting", "View-dependent edge glow."},
		{"coat", "Clear coat", "Lighting", "Glossy reflected key over the original finish."},
		{"halftone", "Halftone", "Print", "Light-driven ink dots on a rotated screen."},
		{"hatch", "Cross hatching", "Print", "Intersecting pen strokes in dark regions."},
		{"weave", "Fabric weave", "Surface", "Warp and weft threads with alternating overpasses."},
		{"brushed", "Brushed finish", "Surface", "Anisotropic grain in UV space."},
		{"snow", "Snow", "Weather", "Noisy snow line on upward-facing surfaces."},
		{"moss", "Moss", "Weather", "Mottled growth with a preference for sheltered slopes."},
		{"wet", "Wetness", "Weather", "Darkened patches with a sky sheen."},
		{"dust", "Dust", "Weather", "Fine grit accumulating on upward-facing surfaces."},
		{"rain", "Rain", "Weather", "Falling rain streaks on vertical UVs."},
		{"frost", "Frost", "Weather", "Crystalline grain with icy edges."},
		{"ripple", "Water ripples", "Motion", "Travelling bands with broken white crests."},
		{"scan", "Scan lines", "Motion", "Travelling bright and dark bars."},
		{"shield", "Energy lattice", "Motion", "Pulsating diamond grid over the surface."},
		{"magic", "Magical emission", "Motion", "A breathing, marbled vein of light."},
	}
}

func libraryScalar(id, label string, v, lo, hi matrix.Float) materials.Parameter {
	return materials.Parameter{ID: id, Type: materials.Float, Label: label, Description: controlHints[label], Default: []matrix.Float{v}, Range: &[2]matrix.Float{lo, hi}}
}

var controlHints = map[string]string{
	"Bands":        "The number of light steps, rounded down.",
	"Shadow floor": "Keep dark regions readable in shadow.",
	"Terminator":   "Move the boundary between light and shade.",
	"Feather":      "Soften the edge of the painted stroke.",
	"Falloff":      "Higher values narrow the glow.",
	"Gloss":        "Higher values tighten the reflection.",
	"Density":      "Increase to fit more marks per UV tile.",
	"Accumulation": "Let the coating spread onto steeper slopes.",
	"Fall speed":   "Use a negative speed to reverse the rain.",
	"Flow":         "Reverse direction with a negative value.",
	"Scan speed":   "Set to zero to freeze the moving bars.",
	"Progress":     "Increase to dissolve more of the surface.",
	"Edge density": "Higher values thin the opaque outline.",
	"Wave height":  "Displace the mesh along its local Y axis.",
}

func libraryTint(id, label string, r, g, b matrix.Float) materials.Parameter {
	return materials.Parameter{ID: id, Type: materials.Color, Label: label, Default: []matrix.Float{r, g, b}}
}

// Recipes only construct ordinary, named Material IR nodes. New layers receive
// independent copies of control values even when linked to the same function.
func effectGraph(id string) (Effect, []materials.Parameter, materials.Function, error) {
	effects := Effects()
	i := slices.IndexFunc(effects, func(e Effect) bool { return e.ID == id })
	if i < 0 {
		return Effect{}, nil, materials.Function{}, fmt.Errorf("unknown effect %q", id)
	}
	effect := effects[i]
	fn := materials.Function{ID: "effect." + id, Label: effect.Name, Output: materials.Color, Result: "result"}
	var controls []materials.Parameter
	input := func(key string, typ materials.Type) {
		fn.Inputs = append(fn.Inputs, materials.Port{ID: key, Type: typ})
		fn.Nodes = append(fn.Nodes, materials.Node{ID: key, Op: "input", Ref: key})
	}
	input("base", materials.Color)
	knobs := func(params ...materials.Parameter) {
		controls = append(controls, params...)
		for _, p := range params {
			input(p.ID, p.Type)
		}
	}
	node := func(key, op string, args ...string) {
		fn.Nodes = append(fn.Nodes, materials.Apply(key, op, args...))
	}
	number := func(key string, v matrix.Float) {
		fn.Nodes = append(fn.Nodes, materials.Constant(key, materials.Float, v))
	}
	shade := func() {
		node("normal", "normal")
		node("light", "light")
		node("key", "light_direction", "light")
		node("angle", "dot", "normal", "key")
		node("lit", "saturate", "angle")
	}
	grid := func() {
		node("uv", "uv")
		node("grid", "mul", "uv", "scale")
	}
	switch id {
	case "toon":
		knobs(libraryScalar("bands", "Bands", 3, 2, 8), libraryScalar("shadow", "Shadow floor", .27, 0, 1))
		shade()
		number("one", 1)
		number("limit", .9999)
		node("steps", "floor", "bands")
		node("last", "sub", "steps", "one")
		node("bounded", "min", "lit", "limit")
		node("span", "mul", "bounded", "steps")
		node("band", "floor", "span")
		node("level", "div", "band", "last")
		node("brightness", "mix", "shadow", "one", "level")
		node("result", "mul", "base", "brightness")
	case "cel":
		knobs(libraryTint("shadow", "Shadow tint", .15, .13, .32), libraryScalar("edge", "Terminator", .35, 0, .95))
		shade()
		number("feather", .025)
		node("upper", "add", "edge", "feather")
		node("band", "smoothstep", "edge", "upper", "lit")
		node("dark", "mul", "base", "shadow")
		node("result", "mix", "dark", "base", "band")
	case "highlight", "coat":
		knobs(libraryTint("tint", "Reflection", 1, .98, .86))
		node("normal", "normal")
		node("view", "view")
		node("sun", "light")
		node("direction", "light_direction", "sun")
		number("reverse", -1)
		node("incident", "mul", "direction", "reverse")
		node("reflection", "reflect", "incident", "normal")
		node("cosine", "dot", "view", "reflection")
		if id == "highlight" {
			knobs(libraryScalar("width", "Width", .11, .005, .7), libraryScalar("softness", "Feather", .015, .001, .2))
			node("edge", "one_minus", "width")
			node("start", "sub", "edge", "softness")
			node("specular", "smoothstep", "start", "edge", "cosine")
		} else {
			knobs(libraryScalar("power", "Gloss", 48, 2, 128))
			node("positive", "saturate", "cosine")
			node("specular", "pow", "positive", "power")
		}
		node("glint", "mul", "tint", "specular")
		node("result", "add", "base", "glint")
	case "rim":
		knobs(libraryTint("tint", "Rim tint", .56, .94, 1), libraryScalar("power", "Falloff", 3.5, .2, 12), libraryScalar("intensity", "Intensity", 1.2, 0, 6))
		node("normal", "normal")
		node("view", "view")
		node("rim", "fresnel", "normal", "view", "power")
		node("edge", "mul", "rim", "intensity")
		node("halo", "mul", "tint", "edge")
		node("result", "add", "base", "halo")
	case "halftone", "hatch":
		knobs(libraryScalar("scale", "Density", 48, 3, 128), libraryTint("ink", "Ink", .026, .009, .041))
		shade()
		node("uv", "uv")
		number("tilt", .785398)
		node("sheet", "rotate_uv", "uv", "tilt")
		node("grid", "mul", "sheet", "scale")
		node("u", "x", "grid")
		node("v", "y", "grid")
		node("x", "fract", "u")
		node("y", "fract", "v")
		node("shade", "one_minus", "lit")
		if id == "halftone" {
			number("half", .5)
			number("bleed", .55)
			number("feather", .045)
			node("dx", "sub", "x", "half")
			node("dy", "sub", "y", "half")
			node("delta", "vec2", "dx", "dy")
			node("radius", "length", "delta")
			node("dotSize", "mul", "shade", "bleed")
			node("outer", "add", "dotSize", "feather")
			node("paper", "smoothstep", "dotSize", "outer", "radius")
			node("pattern", "one_minus", "paper")
		} else {
			number("stroke", .35)
			number("mid", .5)
			node("width", "mul", "shade", "stroke")
			node("first", "step", "x", "width")
			node("cross", "step", "y", "width")
			node("deep", "step", "mid", "shade")
			node("second", "mul", "deep", "cross")
			node("pattern", "max", "first", "second")
		}
		node("result", "mix", "base", "ink", "pattern")
	case "weave", "brushed":
		knobs(libraryScalar("scale", "Grain", 70, 2, 160), libraryScalar("depth", "Contrast", .37, 0, 1))
		grid()
		node("row", "y", "grid")
		if id == "weave" {
			number("pi", 3.141593)
			node("column", "x", "grid")
			node("x", "mul", "column", "pi")
			node("y", "mul", "row", "pi")
			node("u", "sin", "x")
			node("v", "sin", "y")
			node("weft", "abs", "u")
			node("warp", "abs", "v")
			node("alternate", "checker", "grid")
			node("grain", "mix", "weft", "warp", "alternate")
		} else {
			number("stretch", .05)
			node("column", "x", "grid")
			node("long", "mul", "column", "stretch")
			node("lines", "make_uv", "long", "row")
			node("grain", "noise", "lines")
		}
		node("grooves", "mul", "grain", "depth")
		node("gain", "one_minus", "grooves")
		node("result", "mul", "base", "gain")
	case "snow", "dust", "moss":
		switch id {
		case "snow":
			knobs(libraryTint("tint", "Fresh snow", .82, .91, 1), libraryScalar("scale", "Clump size", 18, 1, 70))
		case "dust":
			knobs(libraryTint("tint", "Dust tint", .48, .32, .21), libraryScalar("scale", "Grain", 74, 1, 140))
		case "moss":
			knobs(libraryTint("tint", "Moss tint", .16, .34, .037), libraryScalar("scale", "Patch frequency", 11, 1, 70))
		}
		knobs(libraryScalar("coverage", "Accumulation", .54, 0, 1))
		grid()
		node("grit", "noise", "grid")
		node("normal", "normal")
		node("slope", "y", "normal")
		number("half", .5)
		node("variation", "mul", "grit", "half")
		node("edge", "one_minus", "coverage")
		if id == "moss" {
			node("flat", "abs", "slope")
			node("shelter", "one_minus", "flat")
			node("growth", "mul", "shelter", "half")
			node("field", "add", "growth", "variation")
		} else {
			node("field", "add", "slope", "variation")
		}
		number("feather", .15)
		node("boundary", "add", "edge", "feather")
		node("mask", "smoothstep", "edge", "boundary", "field")
		if id == "dust" {
			node("powder", "mul", "grit", "mask")
			node("result", "mix", "base", "tint", "powder")
		} else {
			node("grain", "add", "variation", "half")
			node("flecks", "mul", "grain", "tint")
			node("result", "mix", "base", "flecks", "mask")
		}
	case "wet", "frost":
		knobs(libraryScalar("scale", "Patch frequency", 16, 2, 80))
		grid()
		node("patch", "noise", "grid")
		node("normal", "normal")
		node("eye", "view")
		number("power", 2)
		node("rim", "fresnel", "normal", "eye", "power")
		if id == "wet" {
			knobs(libraryScalar("dampen", "Darkening", .57, 0, 1), libraryTint("tint", "Sky sheen", .42, .64, .88))
			node("gain", "one_minus", "dampen")
			node("damp", "mul", "base", "gain")
			node("gloss", "mul", "tint", "rim")
			node("treatment", "add", "damp", "gloss")
			number("start", .26)
			number("end", .54)
			node("mask", "smoothstep", "start", "end", "patch")
		} else {
			knobs(libraryTint("tint", "Frost tint", .76, .95, 1))
			number("frequency", 8)
			node("fine", "mul", "grid", "frequency")
			node("grain", "noise", "fine")
			node("crystals", "max", "grain", "patch")
			node("treatment", "mul", "tint", "crystals")
			node("mask", "max", "rim", "patch")
		}
		node("result", "mix", "base", "treatment", "mask")
	case "rain", "ripple", "scan", "shield", "magic":
		motionEffect(id, knobs, node, number)
	}
	return effect, controls, fn, nil
}

func motionEffect(id string, knobs func(...materials.Parameter), node func(string, string, ...string), number func(string, matrix.Float)) {
	switch id {
	case "rain":
		knobs(libraryScalar("scale", "Drops", 44, 8, 120), libraryScalar("speed", "Fall speed", 6, -16, 16))
	case "ripple":
		knobs(libraryScalar("scale", "Waves", 8, 1, 32), libraryScalar("speed", "Flow", 2, -6, 6))
	case "scan":
		knobs(libraryScalar("scale", "Frequency", 50, 2, 120), libraryScalar("speed", "Scan speed", 4, -20, 20))
	case "shield":
		knobs(libraryScalar("scale", "Cells", 9, 1, 36), libraryScalar("speed", "Pulse", 3, 0, 12))
	case "magic":
		knobs(libraryScalar("scale", "Marbling", 6, 1, 24), libraryScalar("speed", "Pulse", 1.8, 0, 6))
	}
	node("uv", "uv")
	node("grid", "mul", "uv", "scale")
	node("clock", "time")
	node("phase", "mul", "clock", "speed")
	node("y", "y", "grid")
	number("half", .5)
	switch id {
	case "rain":
		number("length", .29)
		number("start", .68)
		number("end", .84)
		node("x", "x", "grid")
		node("long", "mul", "y", "length")
		node("drip", "sub", "long", "phase")
		node("drops", "make_uv", "x", "drip")
		node("noise", "noise", "drops")
		node("mask", "smoothstep", "start", "end", "noise")
		knobs(libraryTint("tint", "Drops", .35, .49, .67))
	case "ripple", "scan":
		number("cycle", 6.283185)
		node("angle", "mul", "y", "cycle")
		if id == "ripple" {
			knobs(libraryTint("tint", "Foam", .6, .9, 1))
			node("noise", "noise", "grid")
			node("chop", "mul", "noise", "cycle")
			node("irregular", "add", "angle", "chop")
			node("wave", "add", "irregular", "phase")
			node("crest", "sin", "wave")
			number("start", .73)
			number("end", .92)
			node("mask", "smoothstep", "start", "end", "crest")
		} else {
			node("travel", "add", "angle", "phase")
			node("wave", "sin", "travel")
			node("bright", "mul", "wave", "half")
			number("offset", .85)
			node("mask", "add", "bright", "offset")
			node("result", "mul", "base", "mask")
			return
		}
	case "shield", "magic":
		node("wave", "cos", "phase")
		node("pulse", "mul", "wave", "half")
		number("offset", 1)
		node("strength", "add", "pulse", "offset")
		if id == "shield" {
			knobs(libraryTint("tint", "Lattice", .4, 1.7, 2.6))
			number("angle", .785398)
			node("tilt", "rotate_uv", "grid", "angle")
			node("u", "x", "tilt")
			node("v", "y", "tilt")
			node("a", "fract", "u")
			node("b", "fract", "v")
			node("edge", "min", "a", "b")
			number("width", .055)
			node("pattern", "step", "edge", "width")
		} else {
			knobs(libraryTint("tint", "Radiance", 2, .41, 3))
			node("clouds", "noise", "grid")
			node("delta", "sub", "clouds", "half")
			node("distance", "abs", "delta")
			number("zero", 0)
			number("span", .08)
			node("falloff", "smoothstep", "zero", "span", "distance")
			node("pattern", "one_minus", "falloff")
		}
		node("mask", "mul", "strength", "pattern")
	}
	node("glow", "mul", "mask", "tint")
	node("result", "add", "base", "glow")
}
