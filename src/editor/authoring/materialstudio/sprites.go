package materialstudio

import (
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

var spritePresets = []Preset{
	{"sprite-unlit", "Sprite Unlit", "Sprites", "Tint a sprite, layer or tile with ordered alpha blending.", "transparent", false},
	{"sprite-lit", "Sprite Lit", "Sprites", "Receive 2D lights on a flat sprite.", "transparent", false},
	{"sprite-normal", "Sprite Normal Map", "Sprites", "Shade textured relief with a companion normal atlas.", "transparent", false},
	{"sprite-palette", "Sprite Palette Swap", "Sprites", "Replace a color key within a tunable tolerance.", "transparent", false},
	{"sprite-outline", "Sprite Outline", "Sprites", "Trace an inner edge with neighboring alpha samples.", "transparent", false},
	{"sprite-silhouette", "Sprite Silhouette", "Sprites", "Fill the visible silhouette while retaining opacity.", "transparent", false},
	{"sprite-mask", "Sprite Mask", "Sprites", "Combine alpha with a companion red-channel mask.", "transparent", false},
	{"sprite-dissolve", "Sprite Dissolve", "Sprites", "Break up coverage with procedural noise.", "transparent", false},
	{"sprite-wipe", "Sprite Wipe", "Sprites", "Reveal the sprite horizontally with a soft edge.", "transparent", false},
	{"sprite-distortion", "Sprite Distortion", "Sprites", "Warp the image with an animated wave.", "transparent", false},
	{"sprite-pixel", "Sprite Pixelation", "Sprites", "Quantize the sprite to an adjustable grid.", "transparent", false},
}

func spriteFade() Response {
	return Response{ID: "fade", Type: "float", Description: "Fade this drawing from opaque to transparent.", Tracks: []ResponseTrack{{Parameter: "opacity", Keys: []ResponseKey{
		{Position: 0, Mode: "linear", Value: []matrix.Float{1}},
		{Position: 1, Mode: "linear", Value: []matrix.Float{0}},
	}}}}
}

// All controls and connections remain ordinary Studio graph nodes. Cluster
// effects around the source sample, retaining vertex color and coverage.
func spritePreset(p Preset) m.Document {
	d := m.StockUnlit()
	d.Name = p.Name
	for i := range d.Parameters {
		d.Parameters[i].Group = "Sprite"
	}
	node := func(id, op string, args ...string) string {
		d.Nodes = append(d.Nodes, m.Apply(id, op, args...))
		return id
	}
	parameter := func(param m.Parameter, description string) string {
		param.Group, param.Description = "Sprite effect", description
		d.Parameters = append(d.Parameters, param)
		d.Nodes = append(d.Nodes, m.Node{ID: param.ID, Op: "param", Ref: param.ID})
		return param.ID
	}
	control := func(id, label string, v, lo, hi matrix.Float, tip string) string {
		return parameter(libraryScalar(id, label, v, lo, hi), tip)
	}
	texture := func(id, label, asset, tip string) string {
		return parameter(m.Parameter{ID: id, Type: m.Texture2D, Label: label, Asset: asset}, tip)
	}
	local := node("frameUV", "sprite_uv", "uv")
	sample := local
	// Displace coordinates before sampling. The renderer maps these local
	// coordinates back into the signed source rectangle of each quad.
	switch p.ID {
	case "sprite-distortion":
		amount := control("strength", "Wave width", .035, 0, .25, "Maximum horizontal displacement as a fraction of the frame.")
		speed := control("speed", "Wave speed", 2, -10, 10, "Animation speed in radians per second.")
		frequency := control("frequency", "Wave frequency", 20, 0, 100, "Number of radians across the image height.")
		y := node("y", "y", local)
		phase := node("phase", "add", node("tick", "mul", node("clock", "time"), speed), node("waves", "mul", y, frequency))
		dx := node("offset", "mul", node("wave", "sin", phase), amount)
		sample = node("warped", "make_uv", node("warpedX", "add", node("x", "x", local), dx), y)
	case "sprite-pixel":
		count := control("blocks", "Pixel grid", 24, 1, 512, "Horizontal and vertical sample count per frame.")
		d.Nodes = append(d.Nodes, m.Constant("half", m.Float, .5))
		axis := func(key string) string {
			x := node(key, "mul", node(key+"Channel", key, local), count)
			rounded := node(key+"Mid", "add", node(key+"Cell", "floor", x), "half")
			return node(key+"Snapped", "div", rounded, count)
		}
		sample = node("snapped", "make_uv", axis("x"), axis("y"))
	}
	pigment, alpha := "mapColor", "mapA"
	switch p.ID {
	case "sprite-lit", "sprite-normal":
		layer := parameter(m.Parameter{ID: "spriteLayer", Label: "Sorting layer", Type: m.Float, Default: []matrix.Float{0}}, "Preview layer. Stage supplies the renderer or tile sorting layer.")
		strength := control("lightMix", "Lighting", 1, 0, 1, "Mix the original color with the light received on this layer.")
		normal := "flatNormal"
		if p.ID == "sprite-normal" {
			resource := texture("normalMap", "Normal map", "pbr_default_normal.png", "Tangent-space normals using the same atlas layout as the sprite.")
			normal = node("detail", "sample", resource, "linear", local)
		} else {
			d.Nodes = append(d.Nodes, m.Constant(normal, m.Vec4, .5, .5, 1, 1))
		}
		lit := node("lit", "mul", pigment, node("illumination", "sprite_light", normal, layer))
		pigment = node("shading", "mix", pigment, lit, strength)
	case "sprite-palette":
		key := parameter(libraryTint("key", "Source color", 1, 0, 0), "Linear RGB color to replace.")
		ink := parameter(libraryTint("replacement", "Replacement", .08, .56, .92), "Linear RGB color substituted for matching pixels.")
		tol := control("tolerance", "Color tolerance", .15, 0, 1.74, "Maximum linear RGB distance from the source color.")
		diff := node("difference", "sub", pigment, key)
		dist := node("distance", "length", node("channels", "xyz", diff))
		pigment = node("palette", "mix", pigment, ink, node("match", "step", dist, tol))
	case "sprite-silhouette":
		pigment = parameter(libraryTint("fill", "Silhouette", .025, .04, .08), "Flat color inside the sprite's alpha contour.")
	case "sprite-outline":
		ink := parameter(libraryTint("ink", "Outline color", .01, .01, .02), "Color of the inner silhouette edge.")
		width := control("width", "Outline width", .025, 0, .25, "Neighbor distance as a fraction of the current sprite rectangle.")
		d.Nodes = append(d.Nodes, m.Constant("zero", m.Float, 0))
		inside := alpha
		for _, axis := range []string{"x", "y"} {
			// A full-bleed source also has an edge at the frame boundary.
			u := node(axis+"Local", axis, local)
			edge := node(axis+"Margin", "min", u, node(axis+"Far", "one_minus", u))
			inside = node(axis+"Interior", "min", inside, node(axis+"Inside", "step", width, edge))
			x, y := width, "zero"
			if axis == "y" {
				x, y = y, x
			}
			delta := node(axis+"Step", "make_uv", x, y)
			for _, op := range []string{"add", "sub"} {
				prefix := axis + op
				tap := node(prefix+"Sample", "sample", "baseMap", "linear", node(prefix+"UV", op, local, delta))
				inside = node(prefix+"Inner", "min", inside, node(prefix+"Alpha", "w", tap))
			}
		}
		pigment = node("outline", "mix", ink, pigment, inside)
	case "sprite-mask":
		mask := texture("maskMap", "Mask", "square.png", "Red-channel coverage in the sprite's atlas layout.")
		alpha = node("masked", "mul", alpha, node("maskValue", "x", node("maskSample", "sample", mask, "linear", local)))
	case "sprite-wipe", "sprite-dissolve":
		progress := control("progress", "Progress", .5, 0, 1, "Fraction of the effect applied to the frame.")
		var visible string
		if p.ID == "sprite-wipe" {
			feather := control("feather", "Edge softness", .025, .001, .5, "Horizontal width of the transition in local frame units.")
			// Move both edges outside the frame at the endpoints, so a wipe
			// starting at zero does not leave a faint strip at the left.
			end := node("limit", "add", progress, node("softWidth", "mul", progress, feather))
			start := node("start", "sub", end, feather)
			visible = node("reveal", "one_minus", node("boundary", "smoothstep", start, end, node("positionX", "x", local)))
		} else {
			scale := control("scale", "Noise scale", 16, 1, 128, "Number of noise cells across the frame.")
			visible = node("survive", "step", progress, node("grain", "noise", node("grid", "mul", local, scale)))
		}
		alpha = node("remaining", "mul", alpha, visible)
	}
	for i := range d.Nodes {
		n := &d.Nodes[i]
		switch n.ID {
		case "base":
			n.Args[2] = sample
		case "baseColor":
			n.Args[0] = pigment
		case "coverage":
			n.Args[0] = alpha
		}
	}
	return d
}
