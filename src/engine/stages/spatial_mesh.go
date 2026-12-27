package stages

import (
	"log/slog"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type spatialBounds interface {
	SpatialMeshBounds() (center matrix.Vec3, radius, distance matrix.Float)
}

type spatialDrawing struct {
	owner                    *engine.Entity
	source                   EntityDescription
	center                   matrix.Vec3
	radius, distance         matrix.Float
	draw                     rendering.DrawInstance
	pending                  *rendering.Drawing
	visible, failed, grouped bool
	lod                      *spatialLOD
}

func deferSpatialDrawing(e *engine.Entity, se *EntityDescription, bounds spatialBounds) (spatialDrawing, bool) {
	if bounds == nil {
		return spatialDrawing{}, false
	}
	c, r, d := bounds.SpatialMeshBounds()
	var lod *spatialLOD
	if provider, ok := bounds.(spatialLODProvider); ok {
		mesh, distance, members, pages := provider.SpatialMeshLOD(se.Mesh, se.Textures)
		if mesh != "" && distance > 0 && members > 0 && len(pages) <= len(se.Textures) {
			lod = &spatialLOD{mesh: mesh, distance: distance, members: members, pages: pages}
		}
	}
	if r < 0 || !(d > 0 || lod != nil) {
		return spatialDrawing{}, false
	}
	// Retain no Stage hierarchy or component snapshots in the load queue.
	source := EntityDescription{Id: se.Id, Mesh: se.Mesh, Material: se.Material, Textures: slices.Clone(se.Textures), ShaderData: slices.Clone(se.ShaderData)}
	return spatialDrawing{owner: e, source: source, center: c, radius: r, distance: d, lod: lod}, true
}

func (s *spatialDrawing) inRange(eye matrix.Vec3, distance matrix.Float, retain bool) bool {
	if distance == 0 {
		return true
	}
	world := s.owner.Transform.WorldMatrix()
	radius := s.radius * world.ExtractScale().Abs().LongestAxisValue()
	if retain {
		distance *= 1.1
	}
	return world.TransformPoint(s.center).SquareDistance(eye) <= (radius+distance)*(radius+distance)
}

func (s *spatialDrawing) load(host *engine.Host, models *kaiju_mesh.MeshReader) bool {
	if s.draw != nil {
		return !s.draw.IsDestroyed()
	}
	if s.failed || s.owner == nil {
		return false
	}
	var err error
	if s.pending != nil {
		// Keep the writer instance, including every override and suppression
		// accumulated while the far mesh was active.
		s.pending.Mesh, err = loadDrawingMesh(host, s.source.Mesh, models)
		if err == nil {
			host.Drawings.AddDrawing(*s.pending)
			s.draw = s.pending.ShaderData
			s.pending = nil
		}
	} else {
		s.draw, err = setupDrawing(s.owner, host, &s.source, models, false, false)
	}
	if err != nil {
		slog.Error("failed to load spatial mesh", "entity", s.source.Id, "error", err)
		s.failed = true
		return false
	}
	s.draw.Deactivate()
	return true
}

func (s *spatialDrawing) suppressed() bool {
	draw := s.draw
	if s.pending != nil {
		draw = s.pending.ShaderData
	}
	return draw != nil && (draw.IsDestroyed() || draw.Base().HiddenForVirtualTexture())
}

func (s *spatialDrawing) show(on bool) {
	if s.draw == nil || s.draw.IsDestroyed() || s.visible == on {
		return
	}
	if on {
		s.draw.Activate()
	} else {
		s.draw.Deactivate()
	}
	s.visible = on
}

// Delay mesh archive, material and sampler lookup until a section enters
// range. On exit, retaining the shared coarse cut lets the VG streamer retire
// fine pages normally without evicting assets used by another entity.
func watchSpatialDrawings(host *engine.Host, list []spatialDrawing) {
	if len(list) == 0 {
		return
	}
	groups := buildSpatialGroups(list)
	for i := range list {
		list[i].lod = nil
	}
	tick := host.OnFrameEnd.Add(func() {
		eye := host.PrimaryCamera().Position()
		var models kaiju_mesh.MeshReader
		budget := 4
		for i := range groups {
			groups[i].update(host, &models, eye, &budget)
		}
		for i := range list {
			s := &list[i]
			if s.grouped || s.owner == nil || s.failed || !s.owner.IsActive() {
				continue
			}
			near := s.inRange(eye, s.distance, s.visible)
			if s.visible == near {
				continue
			}
			if s.draw == nil {
				if budget == 0 {
					continue
				}
				budget--
				if !s.load(host, &models) {
					continue
				}
				s.source = EntityDescription{}
			}
			s.show(near)
		}
	})
	live := len(list)
	for i := range list {
		list[i].owner.OnDestroy.Add(func() {
			list[i] = spatialDrawing{}
			live--
			if live == 0 {
				host.OnFrameEnd.Remove(tick)
			}
		})
	}
}
