// Copyright (c) 2015-present Brent Farris. MIT License.
package loaders

import (
	"fmt"
	"strings"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/gltf"
	"kaijuengine.com/rendering/loaders/load_result"
)

// GLTFInstances reads a node's EXT_mesh_gpu_instancing transforms without
// decoding or duplicating any mesh geometry. The Stage hierarchy importer
// uses the same accessor path as the SDK, including sparse/strided data.
func GLTFInstances(graph *gltf.GLTF, buffers [][]byte, node int) (*load_result.MeshInstances, error) {
	if node < 0 || node >= len(graph.Nodes) {
		return nil, fmt.Errorf("invalid instance node %d", node)
	}
	n := &graph.Nodes[node]
	ext := n.Extensions.Instances
	if ext == nil {
		return nil, nil
	}
	if n.Mesh == nil || len(ext.Attributes) == 0 {
		return nil, fmt.Errorf("node %d: EXT_mesh_gpu_instancing requires a mesh and attributes", node)
	}
	doc := fullGLTF{glTF: *graph, bins: buffers}
	var out load_result.MeshInstances
	for name, id := range ext.Attributes {
		if id < 0 || int(id) >= len(graph.Accessors) {
			return nil, fmt.Errorf("node %d: invalid instance %s accessor %d", node, name, id)
		}
		a := &graph.Accessors[id]
		if a.Count <= 0 || a.Count > 4<<20 || out.Transforms != nil && len(out.Transforms) != int(a.Count) {
			return nil, fmt.Errorf("node %d: invalid or inconsistent instance %s count %d", node, name, a.Count)
		}
		v, err := gltfAccessor(&doc, id)
		if err != nil {
			return nil, fmt.Errorf("node %d instance %s: %w", node, name, err)
		}
		if out.Transforms == nil {
			out.Transforms = make([]load_result.MeshInstance, a.Count)
			for i := range out.Transforms {
				out.Transforms[i].Scale = matrix.Vec3One()
				out.Transforms[i].Rotation = matrix.QuaternionIdentity()
			}
		}
		switch name {
		case "TRANSLATION", "SCALE":
			if a.Type != gltf.VEC3 || a.ComponentType != gltf.FLOAT || a.Normalized {
				return nil, fmt.Errorf("node %d: instance %s requires FLOAT VEC3", node, name)
			}
			for i := range out.Transforms {
				d := matrix.Vec3{v.float(i, 0), v.float(i, 1), v.float(i, 2)}
				if !finiteAnimationVector(d.AsVec4()) {
					return nil, fmt.Errorf("node %d: non-finite instance %d %s", node, i, name)
				}
				if name == "TRANSLATION" {
					out.Transforms[i].Position = d
				} else {
					out.Transforms[i].Scale = d
				}
			}
		case "ROTATION":
			valid := a.ComponentType == gltf.FLOAT && !a.Normalized ||
				(a.ComponentType == gltf.BYTE || a.ComponentType == gltf.SHORT) && a.Normalized
			if a.Type != gltf.VEC4 || !valid {
				return nil, fmt.Errorf("node %d: instance ROTATION requires FLOAT or normalized BYTE/SHORT VEC4", node)
			}
			for i := range out.Transforms {
				q := matrix.Vec4{v.normalizedFloat(i, 0), v.normalizedFloat(i, 1), v.normalizedFloat(i, 2), v.normalizedFloat(i, 3)}
				if !finiteAnimationVector(q) || matrix.Abs(q.Length()-1) > .016 {
					return nil, fmt.Errorf("node %d: invalid instance %d quaternion", node, i)
				}
				out.Transforms[i].Rotation = matrix.QuaternionFromXYZW(q).Normal()
			}
		default:
			if !strings.HasPrefix(name, "_") {
				return nil, fmt.Errorf("node %d: invalid instance attribute %q", node, name)
			}
			if out.Attributes == nil {
				out.Attributes = make(map[string]load_result.InstanceAttribute)
			}
			data := make([]byte, v.elementSize*int(a.Count))
			for i := range out.Transforms {
				start := v.start + i*v.stride
				copy(data[i*v.elementSize:], v.data[start:start+v.elementSize])
			}
			out.Attributes[name] = load_result.InstanceAttribute{Type: a.Type, ComponentType: int(a.ComponentType), Normalized: a.Normalized, Data: data}
		}
	}
	return &out, nil
}
