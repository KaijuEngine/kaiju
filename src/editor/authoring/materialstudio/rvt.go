// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"errors"
	"fmt"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

// ConnectRVTOutput only populates unused pins. In particular, a separately
// authored low-frequency color survives reconnecting the visible material.
func ConnectRVTOutput(d *m.Document) error {
	if d.Domain != m.DomainSurface || d.Outputs["color"] == "" {
		return errors.New("RVT Output needs a surface with a color output")
	}
	for _, name := range []string{"color", "roughness", "normal"} {
		if d.Outputs["rvt_"+name] == "" && d.Outputs[name] != "" {
			d.Outputs["rvt_"+name] = d.Outputs[name]
		}
	}
	return nil
}

// AddRVTSample inserts a group of ordinary graph nodes. Texture parameters
// can be reused across lookups at different positions in the same volume.
func AddRVTSample(d *m.Document, id string, position *[2]matrix.Float) (string, error) {
	if d.Domain != m.DomainSurface {
		return "", errors.New("RVT Sample needs a surface graph")
	}
	g, err := OpenGraph(d, "")
	if err != nil {
		return "", err
	}
	suffixes := []string{"", "Table", "Nearest", "Atlas", "Linear", "Position", "Attributes", "Color", "Height", "Valid", "Normal", "Roughness", "Specular", "Extra", "Mask", "Displacement"}
	taken := func(base string) bool {
		for _, end := range suffixes {
			if g.Nodes[base+end] != nil {
				return true
			}
		}
		return false
	}
	if id == "" {
		id = nextGraphID("rvt", taken)
	} else if taken(id) {
		return "", fmt.Errorf("RVT Sample node prefix %q already in use", id)
	}
	neutral, err := textures.EncodeLinearRGBA8(1, 1, []byte{0, 0, 0, 0})
	if err != nil {
		return "", err
	}
	empty := textures.EmbedBaked(neutral)
	params := []m.Parameter{
		{ID: "vt0Table", Label: "Page table", Type: m.Texture2D, Asset: empty, Description: "Stage supplies the page addresses from the TerrainVT asset. Keep this placeholder for preview."},
		{ID: "vtLookup", Label: "Table filter", Type: m.Sampler, Asset: "nearest", Description: "Keep Nearest to preserve exact page addresses."},
		{ID: "vt1Atlas", Label: "Physical atlas", Type: m.Texture2D, Asset: empty, Description: "Stage supplies the projected layers from the TerrainVT asset. Keep this placeholder for preview."},
		{ID: "vtLinear", Label: "Atlas filter", Type: m.Sampler, Asset: "linear", Description: "Keep Linear for smooth filtering across tile borders."},
	}
	for _, p := range params {
		if old := Parameter(d, p.ID); old != nil && (old.Type != p.Type || p.Type == m.Sampler && old.Asset != p.Asset) {
			return "", fmt.Errorf("RVT Sample needs a compatible %s parameter", p.ID)
		}
	}
	start := len(d.Nodes)
	for i, p := range params {
		if Parameter(d, p.ID) == nil {
			p.Group = "Runtime virtual texture"
			d.Parameters = append(d.Parameters, p)
		}
		d.Nodes = append(d.Nodes, m.Node{ID: id + suffixes[i+1], Op: "param", Ref: p.ID})
	}
	add := func(end, label, op string, args ...string) {
		n := m.Apply(id+end, op, args...)
		n.Label = label
		d.Nodes = append(d.Nodes, n)
	}
	add("Position", "World position", "world_position")
	inputs := []string{id + "Table", id + "Nearest", id + "Atlas", id + "Linear", id + "Position"}
	add("", "RVT Sample", "rvt_sample", inputs...)
	add("Attributes", "RVT Attributes", "rvt_attributes", inputs...)
	add("Extra", "RVT Extra", "rvt_extra", inputs...)
	add("Color", "Base color", "rgb", id)
	add("Height", "World height", "w", id)
	add("Valid", "Coverage", "rvt_valid", id)
	add("Normal", "World normal", "rvt_normal", id+"Attributes")
	add("Roughness", "Roughness", "z", id+"Attributes")
	add("Specular", "Specular", "w", id+"Attributes")
	add("Mask", "Mask", "x", id+"Extra")
	add("Displacement", "Displacement", "y", id+"Extra")
	positionNewNodes(d, start, position)
	return id, nil
}

func rvtPreset(name string, writer bool) (m.Document, error) {
	d := m.New(name, m.DomainSurface)
	control := func(p m.Parameter) {
		p.Group = "Surface"
		switch p.ID {
		case "specular":
			p.Description = "Writes specular reflectance to Surface and Extended layouts. Read it from the receiver's Specular node."
		case "mask":
			p.Description = "Scales contact blending on Extended layouts. Zero hides the projection and one gives full coverage."
		case "displacement":
			p.Description = "Stores a normalized displacement on Extended layouts. The receiver controls its scale in world units."
		case "elevation":
			p.Description = "Offsets the projected height along world Y. A positive offset moves the contact upward."
		case "vtDistance":
			p.Description = "Sets the vertical fade distance in world units. Zero disables blending."
		case "vtAmount":
			p.Description = "Sets the maximum fraction of projected color, roughness and normal to blend at contact."
		case "vtScale":
			p.Description = "Offsets the blend height by the projected displacement times this distance in world units. Geometry stays in place."
		}
		d.Parameters = append(d.Parameters, p)
		d.Nodes = append(d.Nodes, m.Node{ID: p.ID, Op: "param", Ref: p.ID})
	}
	op := func(id, kind string, args ...string) { d.Nodes = append(d.Nodes, m.Apply(id, kind, args...)) }
	op("surfaceNormal", "normal")
	if writer {
		control(libraryTint("base", "Base color", .055, .47, .048))
		control(libraryScalar("roughness", "Roughness", .64, 0, 1))
		control(libraryScalar("specular", "Specular", .5, 0, 1))
		control(libraryScalar("mask", "Mask", 1, 0, 1))
		control(libraryScalar("displacement", "Displacement", 0, 0, 1))
		control(libraryScalar("elevation", "Height offset", 0, -4, 4))
		op("world", "world_position")
		op("y", "y", "world")
		op("height", "add", "y", "elevation")
		d.Outputs = map[string]string{"color": "base", "normal": "surfaceNormal", "roughness": "roughness", "rvt_specular": "specular", "rvt_height": "height"}
		d.Outputs["rvt_mask"], d.Outputs["rvt_displacement"] = "mask", "displacement"
		return d, ConnectRVTOutput(&d)
	}
	if _, err := AddRVTSample(&d, "rvt", nil); err != nil {
		return d, err
	}
	control(libraryTint("base", "Base color", .26, .235, .2))
	control(libraryScalar("roughness", "Roughness", .85, 0, 1))
	control(libraryScalar("vtDistance", "Blend distance", 1, 0, 64))
	control(libraryScalar("vtAmount", "Blend amount", 1, 0, 1))
	control(libraryScalar("vtScale", "Displacement scale", 0, -4, 4))
	d.Nodes = append(d.Nodes, m.Constant("zero", m.Float, 0), m.Constant("epsilon", m.Float, .00001))
	op("width", "max", "vtDistance", "epsilon")
	op("enabled", "step", "epsilon", "vtDistance")
	op("y", "y", "rvtPosition")
	op("offset", "mul", "vtScale", "rvtDisplacement")
	op("height", "add", "rvtHeight", "offset")
	op("difference", "sub", "y", "height")
	op("distance", "abs", "difference")
	op("fade", "smoothstep", "zero", "width", "distance")
	op("near", "one_minus", "fade")
	op("coverage", "mul", "rvtValid", "rvtMask")
	op("weight", "mul", "coverage", "near")
	op("active", "mul", "enabled", "weight")
	op("contact", "mul", "active", "vtAmount")
	op("albedo", "mix", "base", "rvtColor", "contact")
	op("finish", "mix", "roughness", "rvtRoughness", "contact")
	op("own", "xyz", "surfaceNormal")
	op("sampled", "xyz", "rvtNormal")
	op("mixed", "mix", "own", "sampled", "contact")
	op("normal", "rvt_world_normal", "mixed")
	d.Outputs = map[string]string{"color": "albedo", "roughness": "finish", "normal": "normal"}
	return d, nil
}
