package mesh_terrain

import (
	"fmt"
	"slices"
	"strings"

	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
)

// MeshSurfaces resolves authored channel names to packed vertex colors. The
// rigidbody can then recover triangle materials after mesh reindexing.
func (p BuildProfile) MeshSurfaces() (string, error) {
	text, _, err := p.CollisionLayout()
	return text, err
}

// CollisionLayout returns Box3D rules and, only when the visible vertex
// colors cannot supply all rules, the names to pack on a collision mesh.
func (p BuildProfile) CollisionLayout() (string, []string, error) {
	if p.CollisionSurfaces == "" {
		return "", nil, nil
	}
	if strings.Count(p.CollisionSurfaces, ",") >= 4 {
		return "", nil, fmt.Errorf("at most four collision surfaces fit RGBA")
	}
	channels := strings.Split(p.OutputChannels, ",")
	for i := range channels {
		channels[i] = strings.TrimSpace(channels[i])
	}
	entries := strings.Split(p.CollisionSurfaces, ",")
	names := make([]string, len(entries))
	textures := p.ChannelNames()
	var packed []string
	for i, entry := range entries {
		name, values, ok := strings.Cut(strings.TrimSpace(entry), ":")
		name = strings.TrimSpace(name)
		if !ok || name == "" || slices.Contains(names[:i], name) {
			return "", nil, fmt.Errorf("expected a unique collision channel name in %q", entry)
		}
		if k := slices.Index(channels, name); k < 0 || k >= 4 {
			if !slices.Contains(textures, name) {
				return "", nil, fmt.Errorf("assign collision channel %q to RGBA or texture weights first", name)
			}
			packed = names
		}
		names[i], entries[i] = name, values
	}
	if packed != nil {
		channels = packed
	}
	for i, name := range names {
		k := slices.Index(channels, name)
		entries[i] = "RGBA"[k:k+1] + ":" + entries[i]
	}
	text := strings.Join(entries, ",")
	_, err := physics.ParseMeshSurfaces(text)
	return text, packed, err
}

// CollisionSurface returns the same material ID as a Box3D ray against the
// published face. Sample the evaluated mesh, before output channel packing.
func (p BuildProfile) CollisionSurface(m *Mesh, face int) (uint64, error) {
	if m == nil || face < 1 || face > len(m.Indices)/3 {
		return 0, fmt.Errorf("invalid terrain face %d", face)
	}
	if !p.Collision || p.CollisionSurfaces == "" {
		return 0, nil
	}
	text, channels, err := p.CollisionLayout()
	if err != nil {
		return 0, err
	}
	rules, err := physics.ParseMeshSurfaces(text)
	if err != nil {
		return 0, err
	}
	if channels == nil {
		channels = strings.Split(p.OutputChannels, ",")
	}
	var colors [3]matrix.Color
	for _, r := range rules {
		channel := strings.TrimSpace(channels[r.Channel])
		weights, ok := m.Weights[channel]
		if !ok && slices.Contains(p.ChannelNames(), channel) {
			// Unpainted texture channels are zero throughout the section.
			continue
		}
		for i, v := range m.Indices[3*(face-1) : 3*face] {
			if int(v) >= len(weights) {
				return 0, fmt.Errorf("missing collision channel %q", channel)
			}
			colors[i][r.Channel] = float32(matrix.Clamp(weights[v], 0, 1))
		}
	}
	id := physics.DominantSurface(rules, colors[0], colors[1], colors[2])
	if id == 0 {
		return 0, nil
	}
	return rules[id-1].Material.UserMaterialId, nil
}
