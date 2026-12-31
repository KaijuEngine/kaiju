// Copyright (c) 2015-present Brent Farris. MIT License.
package gltf

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/load_result"
)

type Light load_result.PunctualLight

func (l *Light) UnmarshalJSON(data []byte) error {
	v := load_result.PunctualLight{Color: matrix.Vec3One(), Intensity: 1}
	v.Spot.OuterConeAngle = math.Pi / 4
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*l = Light(v)
	return nil
}

func (g *GLTF) ValidateExtensions() error {
	for _, name := range g.ExtensionsRequired {
		switch name {
		case "KHR_lights_punctual", "KHR_materials_unlit", "KHR_materials_variants", "KHR_texture_transform",
			"KHR_mesh_quantization", "EXT_meshopt_compression", "KHR_meshopt_compression",
			"KHR_draco_mesh_compression", "KHR_texture_basisu", "EXT_mesh_gpu_instancing":
		default:
			return fmt.Errorf("unsupported required glTF extension %q", name)
		}
		if !slices.Contains(g.ExtensionsUsed, name) {
			return fmt.Errorf("required glTF extension %q missing from extensionsUsed", name)
		}
	}
	return nil
}

// SelectScene preserves document indices. With no scenes, load all roots as
// a library. Validate the complete forest before traversing any animations.
func (g *GLTF) SelectScene(scene *int, all bool) ([]int32, []bool, error) {
	n := len(g.Nodes)
	children := make([]bool, n)
	for i, node := range g.Nodes {
		for _, c := range node.Children {
			if c < 0 || int(c) >= n || children[c] {
				return nil, nil, fmt.Errorf("invalid child %d of node %d", c, i)
			}
			children[c] = true
		}
	}
	var roots []int32
	for i, child := range children {
		if !child {
			roots = append(roots, int32(i))
		}
	}
	queue := slices.Clone(roots)
	for i := 0; i < len(queue); i++ {
		queue = append(queue, g.Nodes[queue[i]].Children...)
	}
	if len(queue) != n {
		return nil, nil, fmt.Errorf("cycle in model hierarchy")
	}
	for i, s := range g.Scenes {
		seen := map[int32]bool{}
		for _, id := range s.Nodes {
			if id < 0 || int(id) >= n || children[id] || seen[id] {
				return nil, nil, fmt.Errorf("scene %d has invalid root %d", i, id)
			}
			seen[id] = true
		}
	}
	if scene != nil && all {
		return nil, nil, fmt.Errorf("cannot select both one and all scenes")
	}
	if scene != nil || len(g.Scenes) > 0 {
		idx := int(g.Scene)
		if scene != nil {
			idx = *scene
		}
		if idx < 0 || idx >= len(g.Scenes) {
			return nil, nil, fmt.Errorf("invalid glTF scene %d", idx)
		}
		if !all {
			roots = g.Scenes[idx].Nodes
		}
	}
	active := make([]bool, n)
	queue = append(queue[:0], roots...)
	for i := 0; i < len(queue); i++ {
		id := queue[i]
		active[id] = true
		queue = append(queue, g.Nodes[id].Children...)
	}
	return roots, active, nil
}

// ResolveNode is shared by runtime loading and editor hierarchy placement.
func (g *GLTF) ResolveNode(i int, out *load_result.Node) error {
	n := g.Nodes[i]
	out.Scale = matrix.Vec3One()
	out.Rotation = matrix.QuaternionIdentity()
	if n.Matrix != nil {
		if n.Scale != nil || n.Rotation != nil || n.Translation != nil {
			return fmt.Errorf("node %d mixes matrix and TRS", i)
		}
		m := *n.Matrix
		if m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 {
			return fmt.Errorf("node %d has non-affine matrix", i)
		}
		out.Position = m.ExtractPosition()
		out.Scale = m.ExtractScale()
		out.Rotation = m.ExtractRotation()
	} else {
		if n.Scale != nil {
			out.Scale = *n.Scale
		}
		if n.Rotation != nil {
			out.Rotation = matrix.QuaternionFromXYZW(*n.Rotation)
		}
		if n.Translation != nil {
			out.Position = *n.Translation
		}
	}
	if n.Camera != nil {
		id := *n.Camera
		if id < 0 || int(id) >= len(g.Cameras) {
			return fmt.Errorf("node %d has invalid camera %d", i, id)
		}
		c := &g.Cameras[id]
		p, o := c.Perspective, c.Orthographic
		switch c.Type {
		case "perspective":
			if p == nil || p.YFov <= 0 || p.YFov >= math.Pi || p.ZNear <= 0 || p.ZFar != 0 && p.ZFar <= p.ZNear || p.AspectRatio < 0 {
				return fmt.Errorf("invalid perspective camera %d", id)
			}
		case "orthographic":
			if o == nil || o.XMag <= 0 || o.YMag <= 0 || o.ZNear < 0 || o.ZFar <= o.ZNear {
				return fmt.Errorf("invalid orthographic camera %d", id)
			}
		default:
			return fmt.Errorf("unknown camera type %q", c.Type)
		}
		out.Camera = c
	}
	if ref := n.Extensions.Light; ref != nil {
		lights := g.Extensions.Lights.Lights
		if ref.Index == nil || *ref.Index < 0 || int(*ref.Index) >= len(lights) {
			return fmt.Errorf("node %d has invalid punctual light", i)
		}
		l := &lights[*ref.Index]
		if l.Type != "point" && l.Type != "spot" && l.Type != "directional" || l.Intensity < 0 || l.Range < 0 {
			return fmt.Errorf("invalid light %d", *ref.Index)
		}
		if l.Type == "spot" && (l.Spot.InnerConeAngle < 0 || l.Spot.OuterConeAngle <= l.Spot.InnerConeAngle || l.Spot.OuterConeAngle > math.Pi/2) {
			return fmt.Errorf("invalid spot light %d", *ref.Index)
		}
		out.Light = (*load_result.PunctualLight)(l)
	}
	return nil
}
