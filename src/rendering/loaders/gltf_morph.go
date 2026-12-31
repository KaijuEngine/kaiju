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
		}{
			{gltf.POSITION, target.POSITION},
			{gltf.NORMAL, target.NORMAL},
			{gltf.TANGENT, target.TANGENT},
			{gltf.TEXCOORD_0, target.TEXCOORD_0},
			{gltf.TEXCOORD_1, target.TEXCOORD_1},
		} {
			if attr.index == nil {
				continue
			}
			acc, err := gltfAccessor(doc, *attr.index)
			if err == nil {
				err = gltfValidateAttribute(doc, acc.accessor, attr.name, true)
			}
			if err == nil {
				err = gltfValidateAccessorCount(acc, int32(len(verts)), attr.name)
			}
			if err != nil {
				return nil, fmt.Errorf("morph target %d %s: %w", i, attr.name, err)
			}
			switch attr.name {
			case gltf.POSITION:
				t.Positions = gltfMorphDeltas(len(verts), workers, acc.attributeVec3)
			case gltf.NORMAL:
				t.Normals = gltfMorphDeltas(len(verts), workers, acc.attributeVec3)
			case gltf.TANGENT:
				t.Tangents = gltfMorphDeltas(len(verts), workers, acc.attributeVec3)
			case gltf.TEXCOORD_0, gltf.TEXCOORD_1:
				if _, ok := mesh.Primitives[task.PrimitiveIndex].Attributes[attr.name]; !ok {
					return nil, fmt.Errorf("morph target %d has no base %s", i, attr.name)
				}
				deltas := gltfMorphDeltas(len(verts), workers, acc.attributeVec2)
				if attr.name == gltf.TEXCOORD_0 {
					t.UV0 = deltas
				} else {
					t.UV1 = deltas
				}
			}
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

func gltfMorphDeltas[T any](count, workers int, read func(int) T) []T {
	out := make([]T, count)
	gltfParallelFor(count, workers, 8192, func(from, to int) {
		for i := from; i < to; i++ {
			out[i] = read(i)
		}
	})
	return out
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
		v := acc.normalizedFloat(key*n+i, 0)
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
func gltfExpandDeltas[T any](src []T, indices []uint32) []T {
	if src == nil {
		return nil
	}
	out := make([]T, len(indices))
	for i, idx := range indices {
		out[i] = src[idx]
	}
	return out
}
