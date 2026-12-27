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
	owner            *engine.Entity
	source           EntityDescription
	center           matrix.Vec3
	radius, distance matrix.Float
	draw             rendering.DrawInstance
	visible, failed  bool
}

func deferSpatialDrawing(e *engine.Entity, se *EntityDescription, bounds spatialBounds) (spatialDrawing, bool) {
	if bounds == nil {
		return spatialDrawing{}, false
	}
	c, r, d := bounds.SpatialMeshBounds()
	if !(d > 0 && r >= 0) {
		return spatialDrawing{}, false
	}
	// Retain no Stage hierarchy or component snapshots in the load queue.
	source := EntityDescription{Id: se.Id, Mesh: se.Mesh, Material: se.Material, Textures: slices.Clone(se.Textures), ShaderData: slices.Clone(se.ShaderData)}
	return spatialDrawing{owner: e, source: source, center: c, radius: r, distance: d}, true
}

func (s *spatialDrawing) inRange(eye matrix.Vec3) bool {
	world := s.owner.Transform.WorldMatrix()
	radius := s.radius * world.ExtractScale().Abs().LongestAxisValue()
	distance := s.distance
	if s.visible {
		distance *= 1.1
	}
	return world.TransformPoint(s.center).SquareDistance(eye) <= (radius+distance)*(radius+distance)
}

// Delay mesh archive, material and sampler lookup until a section enters
// range. On exit, retaining the shared coarse cut lets the VG streamer retire
// fine pages normally without evicting assets used by another entity.
func watchSpatialDrawings(host *engine.Host, list []spatialDrawing) {
	if len(list) == 0 {
		return
	}
	tick := host.OnFrameEnd.Add(func() {
		eye := host.PrimaryCamera().Position()
		var models kaiju_mesh.MeshReader
		budget := 4
		for i := range list {
			s := &list[i]
			if s.owner == nil || s.failed || !s.owner.IsActive() {
				continue
			}
			near := s.inRange(eye)
			if s.visible == near {
				continue
			}
			if s.draw == nil {
				if budget == 0 {
					continue
				}
				budget--
				if _, err := setupEntityFromDescription(s.owner, host, &s.source, &models, false); err != nil {
					slog.Error("failed to load spatial mesh", "entity", s.source.Id, "error", err)
					s.failed = true
					continue
				}
				draws := s.owner.NamedData("ShaderData")
				s.draw = draws[len(draws)-1].(rendering.DrawInstance)
				s.source = EntityDescription{}
			} else if !s.draw.IsDestroyed() {
				if near {
					s.draw.Activate()
				} else {
					s.draw.Deactivate()
				}
			}
			s.visible = near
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
