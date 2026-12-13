package jungle

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"kaijuengine.com/matrix"
)

// PBRMaps describes the Principled subset used by the ruins, terrain and
// cutout vegetation. Follow sockets instead of guessing from file names.
type PBRMaps struct {
	BaseColor, Normal, Roughness, Metallic string
}

// Surface keeps constants in the instance data, so different paint colors
// can share the same white texture. Opacity is a separate grayscale map
// when present. Otherwise a masked material uses the base image's alpha.
type Surface struct {
	PBRMaps
	Opacity                                         string
	Masked                                          bool
	Transmission                                    string
	TransmissionSRGB                                bool
	TransmissionWeight                              matrix.Float
	Color                                           matrix.Color
	MetallicFactor, RoughnessFactor, NormalStrength matrix.Float
}

type materialNode struct {
	Name, Type, Path, ColorSpace, Space string
	Active                              bool `json:"is_active_output"`
	Inputs                              map[string]json.RawMessage
}

func (m Material) PBRMaps() (PBRMaps, error) {
	s, err := m.Surface()
	return s.PBRMaps, err
}

func (m Material) Surface() (Surface, error) {
	maps := Surface{Masked: m.AlphaLinked, Color: matrix.ColorWhite(), MetallicFactor: 1, RoughnessFactor: 1, NormalStrength: 1}
	var output materialNode
	nodes := make(map[string]materialNode, len(m.Nodes))
	for _, raw := range m.Nodes {
		var n materialNode
		if err := json.Unmarshal(raw, &n); err != nil {
			return maps, err
		}
		if _, ok := nodes[n.Name]; ok || n.Name == "" {
			return maps, fmt.Errorf("%s: invalid node name %q", m.Name, n.Name)
		}
		nodes[n.Name] = n
		if n.Type == "OUTPUT_MATERIAL" && n.Active {
			output = n
		}
	}
	link := func(n materialNode, socket, port string) materialNode {
		var edge struct{ Node, Output string }
		if json.Unmarshal(n.Inputs[socket], &edge) != nil || edge.Output != port {
			return materialNode{}
		}
		return nodes[edge.Node]
	}
	shader := link(output, "Surface", "BSDF")
	normal := link(shader, "Normal", "Normal")
	if shader.Type != "BSDF_PRINCIPLED" {
		return maps, fmt.Errorf("%s: expected Principled surface", m.Name)
	}
	if normal.Type == "NORMAL_MAP" && normal.Space == "TANGENT" {
		if raw, ok := normal.Inputs["Strength"]; ok && (json.Unmarshal(raw, &maps.NormalStrength) != nil || maps.NormalStrength < 0) {
			return maps, fmt.Errorf("%s: unsupported normal strength", m.Name)
		}
	} else {
		var n []matrix.Float
		if json.Unmarshal(shader.Inputs["Normal"], &n) != nil || len(n) != 3 || n[0] != 0 || n[1] != 0 || n[2] != 0 {
			return maps, fmt.Errorf("%s: expected tangent normal map or geometry normal", m.Name)
		}
	}
	if m.AlphaLinked {
		alpha := link(shader, "Alpha", "Alpha")
		if mask := link(shader, "Alpha", "Color"); mask.Type == "TEX_IMAGE" && filepath.IsLocal(mask.Path) {
			maps.Opacity = mask.Path
		} else if alpha.Type != "TEX_IMAGE" || alpha.Name != link(shader, "Base Color", "Color").Name {
			return maps, fmt.Errorf("%s: expected base alpha or a local opacity image", m.Name)
		}
		// Cutouts use the Principled transmission input for thin-leaf lighting.
		// Refraction through opaque or blended objects is a separate material.
		if raw, ok := shader.Inputs["Transmission Weight"]; ok {
			tex := link(shader, "Transmission Weight", "Color")
			if tex.Type == "TEX_IMAGE" && filepath.IsLocal(tex.Path) && (tex.ColorSpace == "sRGB" || tex.ColorSpace == "Non-Color") {
				maps.Transmission, maps.TransmissionSRGB = tex.Path, tex.ColorSpace == "sRGB"
			} else {
				var weight *matrix.Float
				if json.Unmarshal(raw, &weight) != nil || weight == nil || *weight < 0 || *weight > 1 {
					return maps, fmt.Errorf("%s: expected a local transmission image or weight in [0,1]", m.Name)
				}
				maps.TransmissionWeight = *weight
			}
		}
	}
	for _, input := range []struct {
		node          materialNode
		socket, space string
		dst           *string
	}{
		{shader, "Base Color", "sRGB", &maps.BaseColor},
		{normal, "Color", "Non-Color", &maps.Normal},
		{shader, "Roughness", "Non-Color", &maps.Roughness},
		{shader, "Metallic", "Non-Color", &maps.Metallic},
	} {
		tex := link(input.node, input.socket, "Color")
		if tex.Name == "" {
			switch input.socket {
			case "Color":
				if normal.Name == "" {
					continue
				}
			case "Base Color":
				var rgba []float32
				if json.Unmarshal(shader.Inputs[input.socket], &rgba) == nil && len(rgba) == 4 {
					copy(maps.Color[:3], rgba)
					continue
				}
			case "Metallic", "Roughness":
				var value *matrix.Float
				if json.Unmarshal(shader.Inputs[input.socket], &value) == nil && value != nil && *value >= 0 && *value <= 1 {
					if input.socket == "Metallic" {
						maps.MetallicFactor = *value
					} else {
						maps.RoughnessFactor = *value
					}
					continue
				}
			}
		}
		// Several tree data maps are tagged sRGB. Interpret normal and
		// scalar sockets as data and decode only the base color in GLSL.
		if tex.Type != "TEX_IMAGE" || (tex.ColorSpace != input.space && tex.ColorSpace != "sRGB") || !filepath.IsLocal(tex.Path) {
			return maps, fmt.Errorf("%s: expected local %s image for %s.%s", m.Name, input.space, input.node.Name, input.socket)
		}
		*input.dst = tex.Path
	}
	return maps, nil
}
