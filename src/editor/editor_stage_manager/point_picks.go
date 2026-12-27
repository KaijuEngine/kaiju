package editor_stage_manager

import (
	"cmp"
	"slices"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type spritePick struct {
	mesh      *rendering.Mesh
	transform *matrix.Transform
	source    rendering.DrawInstance
}

// SetSpritePick mirrors the current sprite drawing, which can have a different
// mesh and transform from its owner. An empty drawing removes the proxy.
func (m *StageManager) SetSpritePick(e *StageEntity, d rendering.Drawing) {
	if d.Mesh == nil || d.Transform == nil {
		delete(m.spritePicks, e)
		return
	}
	if m.spritePicks == nil {
		m.spritePicks = make(map[*StageEntity]spritePick)
	}
	m.spritePicks[e] = spritePick{d.Mesh, d.Transform, d.ShaderData}
}

func pickEligible(e *StageEntity) bool {
	return e != nil && !e.IsDeleted() && !e.IsDestroyed() && !e.IsLocked() && e.IsActive()
}

// PointPicks returns one entry per entity at a bottom-left viewport point.
// A valid GPU sample wins over CPU geometry (including a valid empty pixel).
// Only the front layer is available from the picking attachment.
func (m *StageManager) PointPicks(cam cameras.Camera, point matrix.Vec2, id uint32, sampled bool) []*StageEntity {
	if cam == nil || (sampled && id == 0) {
		return nil
	}
	top := matrix.Vec2{point.X(), cam.Viewport().W() - point.Y()}
	cursor := point
	if cam.IsOrthographic() {
		cursor = top
	}
	ray := cam.RayCast(cursor)
	view, proj, viewport := cam.View(), cam.Projection(), cam.Viewport()
	depths := make(map[*StageEntity]matrix.Float)
	var hits []*StageEntity
	add := func(e *StageEntity, z matrix.Float) {
		if old, found := depths[e]; !found {
			hits = append(hits, e)
		} else if old <= z {
			return
		}
		depths[e] = z
	}
	if sampled {
		if front, ok := m.EntityByPickID(id); ok && pickEligible(front) {
			add(front, -1)
		}
	}
	// Compare projected depths so icon anchors, sprite quads and mesh
	// surfaces use the same units, including in orthographic panes.
	limit := matrix.Float(cam.FarPlane())
	if dot := cam.Forward().Dot(ray.Direction); dot > 0 {
		limit /= dot
	}
	test := func(e *StageEntity, mesh *rendering.Mesh, t *matrix.Transform) {
		if mesh == nil || !pickEligible(e) {
			return
		}
		p, _, ok := meshSurface(mesh, t, ray, limit)
		if !ok {
			return
		}
		if screen, ok := matrix.Mat4ToScreenSpace(p, view, proj, viewport); ok && screen.Z() >= 0 && screen.Z() <= 1 {
			add(e, screen.Z())
		}
	}
	m.visitRayCandidates(ray, limit, func(e *StageEntity, end matrix.Float) matrix.Float {
		if e != nil {
			test(e, e.StageData.Mesh, &e.Transform)
		}
		return end
	})
	for e, sprite := range m.spritePicks {
		if sprite.source == nil || !sprite.source.IsDestroyed() {
			test(e, sprite.mesh, sprite.transform)
		}
	}
	m.visitMarkersAtPoint(cam, top, add)
	slices.SortFunc(hits, func(a, b *StageEntity) int {
		return cmp.Or(cmp.Compare(depths[a], depths[b]), cmp.Compare(a.PickID, b.PickID))
	})
	return hits
}
