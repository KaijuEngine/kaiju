// Package publish turns evaluated mesh terrain into regular Kaiju assets
// and Stage entities. The editor and offline authoring use the same path.
package publish

import (
	"errors"
	"slices"

	"kaijuengine.com/editor/authoring"
	mt "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// Convert captures a snapshot of the selected mesh or #mesh= submesh in
// object space. Later reimports do not silently change the operation stack.
func Convert(files *pfs.FileSystem, cache *db.Cache, meshID string) (mt.Mesh, error) {
	d := authoring.Document{Files: files, Cache: cache}
	meshID, _, _ = d.TerrainPrimitive(meshID)
	verts, indices, err := d.Geometry(meshID)
	if err != nil {
		return mt.Mesh{}, err
	}
	n := len(verts)
	if n > mt.MaxVertices || len(indices) > mt.MaxTriangles*3 {
		return mt.Mesh{}, errors.New("source mesh exceeds terrain limits")
	}
	m := mt.Mesh{Positions: make([]matrix.Vec3, n), Normals: make([]matrix.Vec3, n), UVs: make([]matrix.Vec2, n),
		Colors: make([]matrix.Color, n), Indices: slices.Clone(indices)}
	for i, v := range verts {
		m.Positions[i], m.Normals[i], m.UVs[i], m.Colors[i] = v.Position, v.Normal, v.UV0, v.Color
	}
	return m, mt.ValidateMesh(&m)
}

// Vertices uses evaluated normals and computes a UV-aligned tangent frame.
// A zero-area UV island still needs a finite frame for normal mapping.
func Vertices(m *mt.Mesh) []rendering.Vertex {
	verts := make([]rendering.Vertex, len(m.Positions))
	bitangents := make([]matrix.Vec3, len(verts))
	for i, p := range m.Positions {
		v := &verts[i]
		v.Position, v.Normal, v.UV0, v.Color = p, matrix.Vec3Up(), p.XZ(), matrix.ColorWhite()
		if len(m.Normals) > 0 && m.Normals[i].LengthSquared() > 0 {
			v.Normal = m.Normals[i]
		}
		if len(m.UVs) > 0 {
			v.UV0 = m.UVs[i]
		}
		if len(m.Colors) > 0 {
			v.Color = m.Colors[i]
		}
	}
	for i := 0; i < len(m.Indices); i += 3 {
		tri := m.Indices[i : i+3]
		a, b, c := verts[tri[0]], verts[tri[1]], verts[tri[2]]
		u, v := b.UV0.Subtract(a.UV0), c.UV0.Subtract(a.UV0)
		det := u[0]*v[1] - u[1]*v[0]
		if matrix.Abs(det) < 1e-12 {
			continue
		}
		p, q := b.Position.Subtract(a.Position), c.Position.Subtract(a.Position)
		t := p.Scale(v[1]).Subtract(q.Scale(u[1])).Shrink(det)
		bt := q.Scale(u[0]).Subtract(p.Scale(v[0])).Shrink(det)
		for _, j := range tri {
			verts[j].Tangent.AddAssign(t.AsVec4WithW(0))
			bitangents[j].AddAssign(bt)
		}
	}
	for i := range verts {
		n, t := verts[i].Normal, verts[i].Tangent.AsVec3()
		t = t.Subtract(n.Scale(t.Dot(n)))
		if l := t.LengthSquared(); !(l > 1e-12) || matrix.IsInf(l, 0) {
			t = n.Orthogonal()
		}
		sign := matrix.Float(1)
		if n.Cross(t).Dot(bitangents[i]) < 0 {
			sign = -1
		}
		verts[i].Tangent = t.Normal().AsVec4WithW(sign)
	}
	return verts
}

// SectionMesh provides the pivot-relative geometry shared by the virtual
// geometry preview and the compiler. Indices alias the input section.
func SectionMesh(part *mt.Mesh) km.KaijuMesh {
	verts := Vertices(part)
	for i := range verts {
		verts[i].Position.SubtractAssign(part.Pivot)
	}
	return km.KaijuMesh{Name: "Terrain", Key: "Terrain", Verts: verts, Indexes: part.Indices,
		Node: km.KaijuMeshNode{Name: "Terrain", Position: part.Pivot, Scale: matrix.Vec3One()}}
}
