package mesh_terrain

import (
	"errors"
	"maps"
	"slices"

	"kaijuengine.com/matrix"
)

// SimplifyPreviewSection operates on an isolated section from BuildSections.
// Collapse only interior edges, leaving positions on section seams intact.
func SimplifyPreviewSection(m *Mesh, edgeLength matrix.Float, minVertices int) {
	if edgeLength <= 0 || len(m.Positions) < minVertices {
		return
	}
	simplifySection(m, edgeLength, false)
}

func simplifySection(m *Mesh, edgeLength matrix.Float, keepNormals bool) {
	for range 8 {
		n := len(m.Indices)
		collapseInterior(m, Operation{Frequency: edgeLength}, func(matrix.Vec3) matrix.Float { return 1 }, keepNormals)
		if n == len(m.Indices) {
			break
		}
	}
	if len(m.Normals) == 0 {
		m.RecalculateNormals()
	}
}

// BuildSections applies the output triangle budget after the entire modifier
// stack. It keeps authored IDs, including sparse IDs, on the first part of
// each section. Additional IDs never collide with an authored ID. The input
// mesh, its triangle order, normals and attached foliage remain unchanged.
func BuildSections(m *Mesh, limit int) ([]Mesh, error) {
	if limit < 0 || limit > MaxTriangles {
		return nil, errors.New("invalid section triangle limit")
	}
	n := len(m.Indices) / 3
	if limit == 0 || n <= limit {
		return Sections(m), nil
	}
	ids := make(map[int]int)
	if len(m.Sections) == 0 {
		ids[0] = 0
	}
	for _, id := range m.Sections {
		ids[id] = 0
		if len(ids) > MaxSections {
			return nil, errors.New("too many sections for a triangle budget")
		}
	}
	original := slices.Sorted(maps.Keys(ids))
	for i, id := range original {
		ids[id] = i
	}
	mesh := *m
	mesh.Sections = make([]int, n)
	for i, id := range m.Sections {
		mesh.Sections[i] = ids[id]
	}
	err := subdivideSections(mesh.Sections, len(ids), limit, func(i int) matrix.Vec3 {
		t := m.Indices[i*3 : i*3+3]
		return m.Positions[t[0]].Add(m.Positions[t[1]]).Add(m.Positions[t[2]]).Shrink(3)
	})
	if err != nil {
		return nil, err
	}
	next := 0
	for i, id := range mesh.Sections {
		for id >= len(original) {
			if _, reserved := ids[next]; !reserved {
				original = append(original, next)
			}
			next++
		}
		mesh.Sections[i] = original[id]
	}
	return Sections(&mesh), nil
}
