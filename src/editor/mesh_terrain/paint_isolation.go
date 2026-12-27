package mesh_terrain

import (
	"fmt"
	"slices"
)

func IsPaintTool(id string) bool {
	switch id {
	case "paint", "paintSmooth", "paintErase", "vertexPaint":
		return true
	}
	return false
}

// Isolated paint stores its input IDs, independent of transient editor selection.
func (op Operation) paintScope(m *Mesh) (vertices, faces []bool, err error) {
	if !IsPaintTool(op.Tool) || !op.Brush.Isolate {
		return nil, nil, nil
	}
	if op.Selection == nil {
		return nil, nil, fmt.Errorf("select faces or vertices in Mesh Inspector before isolating paint")
	}
	if err := op.Selection.check(op.Tool, len(m.Positions), len(m.Indices)/3); err != nil {
		return nil, nil, err
	}
	vertices = make([]bool, len(m.Positions))
	faces = make([]bool, len(m.Indices)/3)
	for _, id := range op.Selection.Vertices {
		vertices[id-1] = true
	}
	if len(op.Selection.Vertices) > 0 {
		for i, id := range m.Indices {
			if vertices[id] {
				faces[i/3] = true
			}
		}
	}
	for _, f := range op.Selection.Faces {
		faces[f-1] = true
		for _, id := range m.Indices[(f-1)*3 : f*3] {
			vertices[id] = true
		}
	}
	return vertices, faces, nil
}

// PaintPreview leaves unused faces as degenerate triangles so a preview
// ray's face number still indexes the original mesh and its section map.
func (op Operation) PaintPreview(m Mesh) Mesh {
	_, faces, err := op.paintScope(&m)
	if err != nil || faces == nil {
		return m
	}
	m.Indices = slices.Clone(m.Indices)
	for f, on := range faces {
		if !on {
			clear(m.Indices[3*f : 3*f+3])
		}
	}
	return m
}
