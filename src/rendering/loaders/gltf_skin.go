// Copyright (c) 2015-present Brent Farris. MIT License.

package loaders

import (
	"fmt"
	"strings"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/gltf"
	"kaijuengine.com/rendering/loaders/load_result"
)

func gltfReadSkins(doc *fullGLTF, res *load_result.Result) error {
	// A cycle would also hang the animation ancestor walk.
	state := make([]byte, len(res.Nodes))
	for i, n := range doc.glTF.Nodes {
		if n.Skin != nil && (*n.Skin < 0 || int(*n.Skin) >= len(doc.glTF.Skins)) {
			return fmt.Errorf("node %d has invalid skin %d", i, *n.Skin)
		}
		p := i
		for p >= 0 && state[p] == 0 {
			state[p] = 1
			p = res.Nodes[p].Parent
		}
		if p >= 0 && state[p] == 1 {
			return fmt.Errorf("cycle at node %d", p)
		}
		for p = i; p >= 0 && state[p] == 1; p = res.Nodes[p].Parent {
			state[p] = 2
		}
	}
	for index, src := range doc.glTF.Skins {
		var binds gltfAccessorView
		if src.InverseBindMatrices != nil {
			var err error
			binds, err = gltfAccessor(doc, *src.InverseBindMatrices)
			if err != nil {
				return err
			}
			if err = gltfValidateAccessor(binds, gltf.FLOAT, gltf.MAT4, "inverse bind matrices"); err != nil {
				return err
			}
			if int(binds.accessor.Count) < len(src.Joints) {
				return fmt.Errorf("skin %d has too few inverse bind matrices", index)
			}
		}
		if len(src.Joints) == 0 {
			return fmt.Errorf("skin %d has no joints", index)
		}
		skin := load_result.Skin{Name: src.Name}
		seen := map[int32]bool{}
		for i, id := range src.Joints {
			if id < 0 || int(id) >= len(res.Nodes) || seen[id] {
				return fmt.Errorf("skin %d has invalid or duplicate joint %d", index, id)
			}
			seen[id] = true
			m := matrix.Mat4Identity()
			if src.InverseBindMatrices != nil {
				for k := range m {
					m[k] = binds.float(i, k)
				}
			}
			skin.Joints = append(skin.Joints, load_result.Joint{Id: id, Skin: m})
		}
		// Keep intervening transform nodes, including animated armature roots.
		// Append them after the original palette so joint indices stay stable.
		for _, id := range src.Joints {
			for p := res.Nodes[id].Parent; p >= 0 && !seen[int32(p)]; p = res.Nodes[p].Parent {
				seen[int32(p)] = true
				skin.Joints = append(skin.Joints, load_result.Joint{Id: int32(p), Skin: matrix.Mat4Identity(), Helper: true})
			}
		}
		res.Skins = append(res.Skins, skin)
	}
	if len(res.Skins) == 1 {
		res.Joints = res.Skins[0].Joints
	}
	return nil
}

func gltfReadInfluences(doc *fullGLTF, task gltfPrimitiveTask, verts []rendering.Vertex) ([][]load_result.InfluenceSet, error) {
	prim := doc.glTF.Meshes[task.MeshIndex].Primitives[task.PrimitiveIndex]
	skin := doc.glTF.Nodes[task.NodeIndex].Skin
	slots := 0
	if skin != nil {
		slots = len(doc.glTF.Skins[*skin].Joints)
	}
	count := 0
	for name := range prim.Attributes {
		if strings.HasPrefix(name, "JOINTS_") || strings.HasPrefix(name, "WEIGHTS_") {
			count++
		}
	}
	if count == 0 {
		if skin != nil {
			return nil, fmt.Errorf("skinned node %d lacks JOINTS_0 and WEIGHTS_0", task.NodeIndex)
		}
		return nil, nil
	}
	var extra [][]load_result.InfluenceSet
	for s := 0; s*2 < count; s++ {
		joints, err := gltfRequiredPrimitiveAccessor(doc, prim, fmt.Sprintf("JOINTS_%d", s))
		if err != nil {
			return nil, err
		}
		weights, err := gltfRequiredPrimitiveAccessor(doc, prim, fmt.Sprintf("WEIGHTS_%d", s))
		if err != nil {
			return nil, err
		}
		j, w := joints.accessor, weights.accessor
		if j.Type != gltf.VEC4 || int(j.Count) != len(verts) || j.Normalized || (j.ComponentType != gltf.UNSIGNED_BYTE && j.ComponentType != gltf.UNSIGNED_SHORT && j.ComponentType != gltf.UNSIGNED_INT) {
			return nil, fmt.Errorf("invalid JOINTS_%d accessor", s)
		}
		valid := w.ComponentType == gltf.FLOAT && !w.Normalized || w.Normalized && (w.ComponentType == gltf.UNSIGNED_BYTE || w.ComponentType == gltf.UNSIGNED_SHORT)
		if !valid || w.Type != gltf.VEC4 || int(w.Count) != len(verts) {
			return nil, fmt.Errorf("invalid WEIGHTS_%d accessor", s)
		}
		if s > 0 {
			extra = append(extra, make([]load_result.InfluenceSet, len(verts)))
		}
		for i := range verts {
			var set load_result.InfluenceSet
			for c := range 4 {
				id, v := joints.int32(i, c), weights.normalizedFloat(i, c)
				if !(v >= 0) || matrix.IsInf(v, 0) || id < 0 || slots > 0 && v > 0 && int(id) >= slots {
					return nil, fmt.Errorf("invalid influence at vertex %d, set %d", i, s)
				}
				set.IDs[c], set.Weights[c] = id, v
			}
			if s == 0 {
				verts[i].JointIds, verts[i].JointWeights = set.IDs, set.Weights
			} else {
				extra[s-1][i] = set
			}
		}
	}
	for i := range verts {
		var sum matrix.Float
		for _, w := range verts[i].JointWeights {
			sum += w
		}
		for _, set := range extra {
			for _, w := range set[i].Weights {
				sum += w
			}
		}
		if matrix.IsInf(sum, 0) {
			return nil, fmt.Errorf("invalid weight sum at vertex %d", i)
		}
		if sum > 0 && !matrix.Approx(sum, 1) {
			verts[i].JointWeights = verts[i].JointWeights.Scale(1 / sum)
			for _, set := range extra {
				set[i].Weights = set[i].Weights.Scale(1 / sum)
			}
		}
	}
	return extra, nil
}
