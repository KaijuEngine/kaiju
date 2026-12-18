package sprite_workspace

import (
	"errors"
	"fmt"
	"slices"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

func (s *rigEditor) geometry(r *v.Rig, m *v.RigMesh, id string, i *rigInput) error {
	if m == nil {
		return errors.New("Generate a mesh first.")
	}
	switch id {
	case "rigRemove":
		r.Meshes = slices.DeleteFunc(r.Meshes, func(other v.RigMesh) bool { return m.ID == other.ID })
	case "rigVX", "rigVY":
		return m.SetVertex(s.vertex, i.point("rigVX", "rigVY"))
	case "rigVertexNew":
		m.Vertices = append(m.Vertices, i.point("rigVX", "rigVY"))
		if len(m.Weights) > 0 {
			m.Weights = append(m.Weights, nil)
		}
		s.vertex = len(m.Vertices) - 1
	case "rigVertexDelete":
		last := len(m.Vertices) - 1
		if slices.Contains(m.Triangles, uint32(last)) {
			return errors.New("The last vertex still belongs to a triangle.")
		}
		m.Vertices = m.Vertices[:last]
		if len(m.Weights) > 0 {
			m.Weights = m.Weights[:last]
		}
	case "rigTriangleNew", "rigTriangleSet", "rigTriangleDelete":
		face := 3 * s.triangle
		tris := slices.Clone(m.Triangles)
		if id == "rigTriangleDelete" {
			return m.SetTriangles(slices.Delete(tris, face, face+3))
		}
		if id == "rigTriangleNew" {
			s.triangle = len(tris) / 3
			face = len(tris)
			tris = append(tris, 0, 0, 0)
		}
		for k, field := range []string{"rigA", "rigB", "rigC"} {
			tris[face+k] = uint32(i.integer(field) - 1)
		}
		return m.SetTriangles(tris)
	}
	return nil
}

func (s *rigEditor) skeleton(r *v.Rig, id string, i *rigInput, size matrix.Vec2) error {
	if id == "rigBoneNew" {
		b := v.RigBone{ID: rigUUID(), Name: fmt.Sprintf("Bone %d", len(r.Bones)+1), Pivot: matrix.Vec2{size[0] / 4, size[1] / 2}}
		if len(r.Bones) > 0 {
			parent := r.Bones[s.bone]
			b.Parent = parent.ID
			b.Pivot = parent.End
		}
		b.End = b.Pivot.Add(matrix.Vec2{size[0] / 4, 0})
		r.Bones = append(r.Bones, b)
		s.bone = len(r.Bones) - 1
		return nil
	}
	if len(r.Bones) == 0 {
		return errors.New("Add a bone first.")
	}
	b := &r.Bones[s.bone]
	switch id {
	case "rigBoneDelete":
		r.Bones = slices.Delete(r.Bones, s.bone, s.bone+1)
	case "rigBoneName":
		b.Name = i.get(id)
	case "rigParent", "rigMountBone":
		n := i.integer(id)
		if id == "rigParent" && n == 0 {
			b.Parent = ""
			break
		}
		if n < 1 || n > len(r.Bones) {
			return errors.New("Enter a bone number. Use parent 0 to make a root.")
		}
		if id == "rigParent" {
			b.Parent = r.Bones[n-1].ID
		} else {
			r.Attachments[s.mount].Bone = r.Bones[n-1].ID
		}
	case "rigPX", "rigPY":
		b.Pivot = i.point("rigPX", "rigPY")
	case "rigEX", "rigEY":
		b.End = i.point("rigEX", "rigEY")
	case "rigLimit":
		b.Limits = &[2]matrix.Float{i.number("rigMin"), i.number("rigMax")}
	case "rigFree":
		b.Limits = nil
	case "rigIK", "rigBend", "rigClearIK":
		idx := slices.IndexFunc(r.IK, func(k v.RigIK) bool { return k.Bone == b.ID })
		if id == "rigClearIK" {
			if idx >= 0 {
				r.IK = slices.Delete(r.IK, idx, idx+1)
			}
			break
		}
		if idx < 0 {
			idx = len(r.IK)
			r.IK = append(r.IK, v.RigIK{Bone: b.ID})
		}
		k := &r.IK[idx]
		k.Target = i.point("rigTX", "rigTY")
		k.Chain = i.integer("rigLinks")
		k.Weight = i.number("rigMix")
		if id == "rigBend" {
			k.BendNegative = !k.BendNegative
		}
	case "rigMountNew":
		s.mount = len(r.Attachments)
		r.Attachments = append(r.Attachments, v.RigAttachment{ID: rigUUID(), Name: fmt.Sprintf("Point %d", s.mount+1), Bone: b.ID, Position: b.End})
	case "rigMountDelete":
		r.Attachments = slices.Delete(r.Attachments, s.mount, s.mount+1)
	case "rigMountName":
		r.Attachments[s.mount].Name = i.get(id)
	case "rigMX", "rigMY":
		r.Attachments[s.mount].Position = i.point("rigMX", "rigMY")
	}
	return nil
}
