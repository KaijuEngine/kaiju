package jungle

import (
	"encoding/json"
	"fmt"
	"path/filepath"
)

// PBRMaps describes the Principled subset used by the ruins, terrain and
// cutout vegetation. Follow sockets instead of guessing from file names.
type PBRMaps struct {
	BaseColor, Normal, Roughness, Metallic string
}

type materialNode struct {
	Name, Type, Path, ColorSpace, Space string
	Active                              bool `json:"is_active_output"`
	Inputs                              map[string]json.RawMessage
}

func (m Material) PBRMaps() (PBRMaps, error) {
	var maps PBRMaps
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
	if shader.Type != "BSDF_PRINCIPLED" || normal.Type != "NORMAL_MAP" || normal.Space != "TANGENT" {
		return maps, fmt.Errorf("%s: expected Principled surface with tangent normals", m.Name)
	}
	if m.AlphaLinked {
		alpha := link(shader, "Alpha", "Alpha")
		if alpha.Type != "TEX_IMAGE" || alpha.Name != link(shader, "Base Color", "Color").Name {
			return maps, fmt.Errorf("%s: opacity must come from base color alpha", m.Name)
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
		if input.socket == "Metallic" && tex.Name == "" {
			var value *float32
			if json.Unmarshal(shader.Inputs["Metallic"], &value) == nil && value != nil && *value == 0 {
				continue
			}
		}
		// Use the socket semantic for tangent data. A source normal map
		// tagged sRGB must still reach the PBR shader as raw components.
		normalData := input.dst == &maps.Normal && tex.ColorSpace == "sRGB"
		if tex.Type != "TEX_IMAGE" || (tex.ColorSpace != input.space && !normalData) || !filepath.IsLocal(tex.Path) {
			return maps, fmt.Errorf("%s: expected local %s image for %s.%s", m.Name, input.space, input.node.Name, input.socket)
		}
		*input.dst = tex.Path
	}
	return maps, nil
}
