package game_host

import (
	"fmt"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"log/slog"
)

const segments = 96

type cone struct {
	key       string
	vertices  [segments + 2]rendering.Vertex
	perimeter [segments + 1]point
}

func (g *GameHost) initSight() {
	h := g.host
	mat, err := h.MaterialCache().Material(g.SightMaterial)
	if err != nil {
		slog.Error("SightStyle material", "error", err)
		return
	}
	indices := make([]uint32, 0, 3*segments)
	for i := uint32(1); i <= segments; i++ {
		indices = append(indices, 0, i, i+1)
	}
	for i := range g.sight {
		draw, err := mat.NewInstance()
		if err != nil {
			slog.Error("Sight material instance", "error", err)
			return
		}
		g.looks.bindSight(i, draw)
		c := &g.sight[i]
		c.key = fmt.Sprint("vision", i)
		for j := range c.vertices {
			v := &c.vertices[j]
			v.Normal = matrix.Vec3Up()
			v.Color = matrix.ColorWhite()
			v.UV0 = matrix.Vec2{scalar(j-1) / segments, 1}
		}
		c.vertices[0].UV0 = matrix.Vec2{.5, 0}
		c.pose(g, i)
		mesh := h.MeshCache().DynamicMesh(c.key, c.vertices[:], indices)
		e := h.NewEntity()
		e.OnDestroy.Add(draw.Destroy)
		h.Drawings.AddDrawing(rendering.Drawing{Material: mat, Mesh: mesh, ShaderData: draw, Transform: &e.Transform, SkipShadows: true})
	}
}
func (c *cone) pose(g *GameHost, i int) {
	a := &g.guards[i]
	rim := a.settings.Fan(c.perimeter[:0], a.pos, a.dir, g.solid(), segments)
	for j := range c.vertices {
		p := a.pos
		if j > 0 && j <= len(rim) {
			p = rim[j-1]
		}
		c.vertices[j].Position = matrix.Vec3{p[0], .078, p[1]}
	}
}
func (c *cone) update(g *GameHost, i int) {
	if c.key != "" {
		c.pose(g, i)
		g.host.MeshCache().UpdateMeshVertices(c.key, c.vertices[:])
	}
}
