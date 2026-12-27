package mesh_terrain_workspace

import (
	"fmt"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func (h terrainHit) paintColor(m *terrain.Mesh) string {
	color := matrix.ColorWhite()
	if len(m.Colors) > 0 {
		color = matrix.Color{}
		for j, w := range h.weights {
			for k, c := range m.Colors[m.Indices[3*h.face+j]] {
				color[k] += float32(w) * c
			}
		}
	}
	return fmt.Sprintf("   RGBA %.3f %.3f %.3f %.3f", color[0], color[1], color[2], color[3])
}

// Expand only the diagnostic preview, leaving the editable mesh shared.
func flatPaintPreview(src []rendering.Vertex, indices []uint32) ([]rendering.Vertex, []uint32) {
	out := make([]rendering.Vertex, len(indices))
	ids := make([]uint32, len(indices))
	for i, id := range indices {
		out[i] = src[id]
		ids[i] = uint32(i)
	}
	for i := 0; i < len(out); i += 3 {
		p := out[i].Position
		n := out[i+1].Position.Subtract(p).Cross(out[i+2].Position.Subtract(p))
		if n.LengthSquared() == 0 {
			continue
		}
		n = n.Normal()
		for j := range 3 {
			out[i+j].Normal = n
		}
	}
	return out, ids
}
