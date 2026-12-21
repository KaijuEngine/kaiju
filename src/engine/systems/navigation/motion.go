package navigation

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/recastnavigation/detour"
	crowd "kaijuengine.com/recastnavigation/detour_crowd"
)

// Projector is an optional motor query for the nearest local walk or swim surface.
// Use ConstrainStep as well when moving, to check connectivity to the previous point.
type Projector interface {
	Project(profile string, pos Position) (Position, bool)
}

func (w *StreamRuntime) Project(profile string, pos Position) (Position, bool) {
	if detail, ok := w.Runtime.(Projector); ok {
		return detail.Project(profile, pos)
	}
	return Position{}, false
}

func (w *WorldMesh) Project(profile string, pos Position) (Position, bool) {
	ref, point := w.projectPoint(profile, pos)
	if ref == 0 || !w.SegmentClear(profile, pos, point) {
		return Position{}, false
	}
	return point, true
}

func (w *WorldMesh) projectPoint(profile string, pos Position) (detour.PolyRef, Position) {
	g := w.groups[profile]
	if g == nil || w.err != nil || !validPoint(pos) {
		return 0, Position{}
	}
	extent := Position{cellSize, w.profiles[profile].Height*.75 + cellHeight, cellSize}
	ref, a, err := g.project.FindNearestPoly(pos, extent, w.filters[profile])
	if err != nil || ref == 0 || matrix.Abs(a[1]-pos[1]) > extent[1] || matrix.Abs(a[0]-pos[0]) > cellSize*.5 || matrix.Abs(a[2]-pos[2]) > cellSize*.5 {
		return 0, Position{}
	}
	return ref, a
}

// ConstrainStep checks the proposed local movement against the active mesh.
// Both endpoints must remain on connected polygons on the same surface.
func (w *WorldMesh) ConstrainStep(profile string, from, to Position) bool {
	if !w.SegmentClear(profile, from, to) {
		return false
	}
	ref, a := w.projectPoint(profile, from)
	if ref == 0 {
		return false
	}
	g := w.groups[profile]
	f := w.filters[profile]
	var hit detour.RaycastHit
	var endRef detour.PolyRef
	if err := g.project.Raycast(ref, a, to, f, 0, 0, &hit); err != nil || hit.T < 1 {
		// A ray along a tile seam can hit a portal vertex shared by several polygons.
		// Resolve that local step across the connected fan, within the voxel footprint.
		delta := to.Subtract(from)
		if delta[0]*delta[0]+delta[2]*delta[2] > cellSize*cellSize {
			return false
		}
		var visited [16]detour.PolyRef
		var point Position
		end := to
		end[1] = a[1]
		count, err := g.project.MoveAlongSurface(ref, a, end, f, point[:], visited[:], len(visited))
		if err != nil || count == 0 || matrix.Abs(point[0]-to[0]) >= 1e-4 || matrix.Abs(point[2]-to[2]) >= 1e-4 {
			return false
		}
		endRef = visited[count-1]
	} else if hit.PathCount > 0 {
		endRef = hit.Path[hit.PathCount-1]
	} else {
		return false
	}
	// Detour raycasts in the horizontal plane. Project on the polygon reached
	// by this ray so a destination on a disconnected floor cannot pass.
	end, _, err := g.project.ClosestPointOnPoly(endRef, to)
	return err == nil && matrix.Abs(end[1]-to[1]) <= w.profiles[profile].Height*.75+cellHeight
}

type Neighbor struct {
	Position, Velocity Position
	Radius             float32
}
type Avoidance interface {
	Velocity(Position, Position, Position, float32, float32, []Neighbor) Position
}

// CrowdAvoidance selects a local velocity with DetourCrowd's adaptive sampler.
// Callers supply nearby agents in stable order from their spatial index.
type CrowdAvoidance struct {
	initialized bool
	q           crowd.ObstacleAvoidanceQuery
}

func (c *CrowdAvoidance) Velocity(pos, velocity, desired Position, radius, speed float32, neighbors []Neighbor) Position {
	if len(neighbors) == 0 {
		return desired
	}
	if !c.initialized {
		c.initialized = c.q.Init(16, 0)
		if !c.initialized {
			return desired
		}
	}
	c.q.Reset()
	for _, n := range neighbors {
		c.q.AddCircle(n.Position, n.Radius, n.Velocity, n.Velocity)
	}
	p := crowd.ObstacleAvoidanceParams{VelBias: .45, WeightDesVel: 2, WeightCurVel: .75, WeightSide: .75, WeightToi: 2.5, HorizTime: 1.6, AdaptiveDivs: 5, AdaptiveRings: 2, AdaptiveDepth: 2}
	v, _ := c.q.SampleVelocityAdaptive(pos, radius, speed, velocity, desired, &p, nil)
	return v
}
