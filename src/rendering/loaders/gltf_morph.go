/******************************************************************************/
/* gltf_morph.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package loaders

import (
	"fmt"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/gltf"
	"kaijuengine.com/rendering/loaders/load_result"
)

func gltfReadMeshMorphTargets(doc *fullGLTF, task gltfPrimitiveTask, verts []rendering.Vertex, workers int) ([]load_result.MorphTarget, error) {
	defer tracing.NewRegion("loaders.gltfReadMeshMorphTargets").End()
	mesh := &doc.glTF.Meshes[task.MeshIndex]
	src := mesh.Primitives[task.PrimitiveIndex].Targets
	if len(src) == 0 {
		return nil, nil
	}
	weights := mesh.Weights
	if override := doc.glTF.Nodes[task.NodeIndex].Weights; override != nil {
		weights = override
	}
	if weights != nil && len(weights) != len(src) {
		return nil, fmt.Errorf("mesh %d has %d weights for %d morph targets", task.MeshIndex, len(weights), len(src))
	}
	extras, _ := mesh.Extras.(map[string]any)
	names, _ := extras["targetNames"].([]any)
	out := make([]load_result.MorphTarget, len(src))
	for i, target := range src {
		t := &out[i]
		if i < len(names) {
			t.Name, _ = names[i].(string)
		}
		if weights != nil {
			t.DefaultWeight = matrix.Float(weights[i])
		}
		for _, attr := range []struct {
			name  string
			index *int32
			dst   *[]matrix.Vec3
		}{
			{"POSITION", target.POSITION, &t.Positions},
			{"NORMAL", target.NORMAL, &t.Normals},
			{"TANGENT", target.TANGENT, &t.Tangents},
		} {
			if attr.index == nil {
				continue
			}
			deltas, err := gltfMorphDeltas(doc, *attr.index, len(verts), workers)
			if err != nil {
				return nil, fmt.Errorf("morph target %d %s: %w", i, attr.name, err)
			}
			*attr.dst = deltas
		}
	}
	// Keep the original single-target vertex interface for older consumers.
	// The mesh-level slices are authoritative, even for all-zero deltas.
	if _, hasUV1 := mesh.Primitives[task.PrimitiveIndex].Attributes[gltf.TEXCOORD_1]; !hasUV1 {
		for i, delta := range out[0].Positions {
			verts[i].MorphTarget = delta
		}
	}
	return out, nil
}

func gltfMorphDeltas(doc *fullGLTF, index int32, count, workers int) ([]matrix.Vec3, error) {
	if index < 0 || int(index) >= len(doc.glTF.Accessors) {
		return nil, fmt.Errorf("invalid accessor index %d", index)
	}
	a := &doc.glTF.Accessors[index]
	if a.Type != gltf.VEC3 || a.ComponentType != gltf.FLOAT || int(a.Count) != count {
		return nil, fmt.Errorf("expected %d FLOAT VEC3 deltas", count)
	}
	out := make([]matrix.Vec3, count)
	if a.BufferView != -1 {
		base, err := gltfAccessor(doc, index)
		if err != nil {
			return nil, err
		}
		gltfParallelFor(count, workers, 8192, func(from, to int) {
			for i := from; i < to; i++ {
				out[i] = matrix.Vec3{base.float(i, 0), base.float(i, 1), base.float(i, 2)}
			}
		})
	} else if a.ByteOffset != 0 {
		return nil, fmt.Errorf("byte offset without a base buffer view")
	}

	// Sparse values replace selected entries of the dense or zero base.
	s := a.Sparse
	if s == nil {
		return out, nil
	}
	if s.Count <= 0 || s.Count > a.Count || s.Indices.BufferView == nil || s.Values.BufferView == nil {
		return nil, fmt.Errorf("invalid sparse count or missing buffer view")
	}
	ct := s.Indices.ComponentType
	if ct != gltf.UNSIGNED_BYTE && ct != gltf.UNSIGNED_SHORT && ct != gltf.UNSIGNED_INT {
		return nil, fmt.Errorf("invalid sparse index component type %d", ct)
	}
	indices, err := gltfBufferAccessor(doc, index, &gltf.Accessor{
		BufferView: *s.Indices.BufferView, ByteOffset: s.Indices.ByteOffset,
		ComponentType: ct, Type: gltf.SCALAR, Count: s.Count,
	})
	if err != nil {
		return nil, err
	}
	values, err := gltfBufferAccessor(doc, index, &gltf.Accessor{
		BufferView: *s.Values.BufferView, ByteOffset: s.Values.ByteOffset,
		ComponentType: gltf.FLOAT, Type: gltf.VEC3, Count: s.Count,
	})
	if err != nil {
		return nil, err
	}
	var prev uint32
	for i := range int(s.Count) {
		idx := indices.uint32(i, 0)
		if idx >= uint32(count) || (i > 0 && idx <= prev) {
			return nil, fmt.Errorf("invalid sparse index %d at element %d", idx, i)
		}
		out[idx] = matrix.Vec3{values.float(i, 0), values.float(i, 1), values.float(i, 2)}
		prev = idx
	}
	return out, nil
}

func gltfTargetCount(doc *fullGLTF, node int32) int {
	if node < 0 || int(node) >= len(doc.glTF.Nodes) {
		return 0
	}
	id := doc.glTF.Nodes[node].Mesh
	if id == nil || *id < 0 || int(*id) >= len(doc.glTF.Meshes) {
		return 0
	}
	prim := doc.glTF.Meshes[*id].Primitives
	if len(prim) == 0 {
		return 0
	}
	n := len(prim[0].Targets)
	for _, p := range prim[1:] {
		if len(p.Targets) != n {
			return 0
		}
	}
	return n
}

func gltfWeightKey(acc gltfAccessorView, key, width int, cubic bool) (*load_result.MorphKey, error) {
	n := width
	if cubic {
		n *= 3
	}
	values := make([]matrix.Float, n)
	for i := range values {
		v := acc.float(key*n+i, 0)
		if matrix.IsNaN(v) || matrix.IsInf(v, 0) {
			return nil, fmt.Errorf("non-finite morph weight at key %d", key)
		}
		values[i] = v
	}
	if cubic {
		return &load_result.MorphKey{In: values[:width:width], Values: values[width : 2*width : 2*width], Out: values[2*width:]}, nil
	}
	return &load_result.MorphKey{Values: values}, nil
}

// Follow indexed corners before flat normal generation rewrites the indices.
func gltfExpandDeltas(src []matrix.Vec3, indices []uint32) []matrix.Vec3 {
	if src == nil {
		return nil
	}
	out := make([]matrix.Vec3, len(indices))
	for i, idx := range indices {
		out[i] = src[idx]
	}
	return out
}
