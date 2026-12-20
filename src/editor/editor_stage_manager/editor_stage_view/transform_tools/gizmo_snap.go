/******************************************************************************/
/* gizmo_snap.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package transform_tools

import (
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// Snapshots keep both the source bounds and the surface support calculation
// independent of the previous preview, including when a parent is selected.
type snapObject struct {
	entity   *editor_stage_manager.StageEntity
	box      geometry.AABB
	world    matrix.Mat4
	selected bool
}

type gizmoSnap struct {
	objects         []snapObject
	manager         *editor_stage_manager.StageManager
	supportNormal   matrix.Vec3
	supportOffset   matrix.Float
	pivot, preview  matrix.Vec3
	source          geometry.AABB
	guides          [3]snapGuide
	contact, normal matrix.Vec3
	aligning        bool
}

type snapGuide struct {
	label    string
	from, to matrix.Vec3
	delta    matrix.Float
	snapped  bool
}

func inSnapSelection(e *editor_stage_manager.StageEntity, m *editor_stage_manager.StageManager) bool {
	for _, root := range m.Selection() {
		if e == root || e.HasParent(&root.Entity) {
			return true
		}
	}
	return false
}

func snapshotObject(e *editor_stage_manager.StageEntity) snapObject {
	obj := snapObject{entity: e, world: e.Transform.WorldMatrix()}
	switch {
	case e.StageData.Mesh != nil:
		obj.box = e.StageData.Mesh.Bounds().Transform(obj.world)
	case e.StageData.Bvh != nil:
		obj.box = e.StageData.Bvh.Bounds()
	default:
		obj.box = geometry.NewAABB(obj.world.TransformPoint(matrix.Vec3Zero()), matrix.Vec3Zero())
	}
	return obj
}

// Only read the moving hierarchy on press. Ordinary drags never pay for
// scanning other entities, but enabling snapping mid-drag still uses the
// original selection and pivot.
func (s *gizmoSnap) begin(stage StageInterface, pivot matrix.Vec3) {
	*s = gizmoSnap{pivot: pivot, manager: stage.Manager(), source: geometry.NewAABB(pivot, matrix.Vec3Zero())}
	var visit func(*editor_stage_manager.StageEntity)
	visit = func(e *editor_stage_manager.StageEntity) {
		if e.IsDeleted() || !e.IsActive() {
			return
		}
		o := snapshotObject(e)
		o.selected = true
		s.objects = append(s.objects, o)
		if !o.box.Extent.IsZero() {
			if s.source.Extent.IsZero() {
				s.source = o.box
			} else {
				s.source = geometry.AABBUnion(s.source, o.box)
			}
		}
		for _, child := range e.Children {
			visit(editor_stage_manager.EntityToStageEntity(child))
		}
	}
	for _, root := range s.manager.HierarchyRespectiveSelection() {
		visit(root)
	}
}

func (s *gizmoSnap) loadTargets() {
	if s.manager == nil {
		return
	}
	for _, e := range s.manager.Entities() {
		if e != nil && !e.IsDeleted() && e.IsActive() && !inSnapSelection(e, s.manager) {
			s.objects = append(s.objects, snapshotObject(e))
		}
	}
	s.manager = nil
}

func (s *gizmoSnap) overSelection(stage StageInterface, f *gizmoFrame) bool {
	manager := stage.Manager()
	_, e := RaycastStageSurface(manager, f.ray(f.cursor), matrix.Float(f.cam.FarPlane()))
	return e != nil && inSnapSelection(e, manager)
}

// RaycastStageSurface finds the closest active mesh triangle, including the
// current selection. Stage bounds alone also hit empty space inside a mesh.
func RaycastStageSurface(manager *editor_stage_manager.StageManager, ray geometry.Ray, length matrix.Float) (matrix.Vec3, *editor_stage_manager.StageEntity) {
	var candidates gizmoSnap
	for _, e := range manager.Entities() {
		if e == nil || e.IsDeleted() || !e.IsActive() || e.StageData.Mesh == nil {
			continue
		}
		if b := e.StageData.Bvh; b != nil {
			bounds := b.Bounds()
			if _, ok := bounds.RayHit(ray); !ok {
				continue
			}
		}
		o := snapshotObject(e)
		if _, ok := o.box.RayHit(ray); ok {
			candidates.objects = append(candidates.objects, o)
		}
	}
	point, _, e := candidates.cast(ray, length, true)
	return point, e
}

func localSnapRay(ray geometry.Ray, e *editor_stage_manager.StageEntity) geometry.Ray {
	inv := e.Transform.InverseWorldMatrix()
	return geometry.Ray{
		Origin:    inv.TransformPoint(ray.Origin),
		Direction: matrix.Mat4MultiplyVec4(inv, ray.Direction.AsVec4WithW(0)).AsVec3(),
	}
}

// Exclude the whole moving hierarchy except when editing the pivot itself.
// The stage BVH stores only boxes. Narrow-phase against the actual triangles
// avoids floating on a sloping roof or filling the hole in an archway.
func (s *gizmoSnap) cast(ray geometry.Ray, length matrix.Float, pivotEdit bool) (matrix.Vec3, [3]matrix.Vec3, *editor_stage_manager.StageEntity) {
	var hit matrix.Vec3
	var tri [3]matrix.Vec3
	var found *editor_stage_manager.StageEntity
	for i := range s.objects {
		o := &s.objects[i]
		if o.selected && !pivotEdit {
			continue
		}
		if p, ok := o.box.RayHit(ray); !ok || p.SquareDistance(ray.Origin) > length*length {
			continue
		}
		mesh := o.entity.StageData.Mesh
		if mesh == nil {
			continue
		}
		point, face, ok := mesh.RaycastSurface(localSnapRay(ray, o.entity), length)
		if !ok {
			continue
		}
		hit = o.world.TransformPoint(point)
		length = ray.Origin.Distance(hit)
		found = o.entity
		for j, p := range face {
			tri[j] = o.world.TransformPoint(p)
		}
	}
	return hit, tri, found
}

// Compute support in the rotated group's local frame, before applying the
// preview. Project only once per vertex, without transforming a mesh copy.
func (s *gizmoSnap) surfacePosition(rotation matrix.Quaternion) matrix.Vec3 {
	rotation.Conjugate()
	n := rotation.MultiplyVec3(s.normal)
	if n == s.supportNormal {
		return s.contact.Subtract(s.normal.Scale(s.supportOffset))
	}
	offset := matrix.Inf(1)
	for i := range s.objects {
		o := &s.objects[i]
		if !o.selected || o.box.Extent.IsZero() {
			continue
		}
		local := matrix.Vec4MultiplyMat4(n.AsVec4WithW(0), o.world).AsVec3()
		if points := o.entity.StageData.SnapVertices; len(points) > 0 {
			d := matrix.Inf(1)
			for _, p := range points {
				d = min(d, p.Dot(local))
			}
			origin := o.world.TransformPoint(matrix.Vec3Zero())
			offset = min(offset, d+origin.Subtract(s.pivot).Dot(n))
		} else {
			offset = min(offset, o.box.Center.Subtract(s.pivot).Dot(n)-o.box.Extent.Dot(n.Abs()))
		}
	}
	if offset == matrix.Inf(1) {
		return s.contact
	}
	s.supportNormal, s.supportOffset = n, offset
	return s.contact.Subtract(s.normal.Scale(offset))
}

func (s *gizmoSnap) adjust(f *gizmoFrame, proposed matrix.Vec3, surface, pivotEdit bool) (matrix.Vec3, matrix.Vec3, bool) {
	s.loadTargets()
	s.guides = [3]snapGuide{}
	s.normal = matrix.Vec3Zero()
	s.aligning = !surface && !pivotEdit
	if s.aligning {
		return s.align(f, proposed)
	}
	ray := f.ray(f.cursor)
	point, tri, hit := s.cast(ray, matrix.Float(f.cam.FarPlane()), pivotEdit)
	if pivotEdit {
		if target, label := s.pivotFeature(f, point, tri, hit != nil); label != "" {
			s.guides[0] = snapGuide{label: label, from: s.pivot, to: target, snapped: true}
			return target, s.normal, true
		}
	}
	if hit == nil {
		return proposed, s.normal, false
	}
	s.contact = point
	s.normal = tri[1].Subtract(tri[0]).Cross(tri[2].Subtract(tri[0])).Normal()
	if s.normal.Dot(ray.Direction) > 0 {
		s.normal.NegativeAssign()
	}
	s.guides[0] = snapGuide{label: "Surface", from: point.Add(s.normal.Scale(f.unit * 70)), to: point, snapped: true}
	return s.surfacePosition(matrix.QuaternionIdentity()), s.normal, true
}

func (s *gizmoSnap) pivotFeature(f *gizmoFrame, point matrix.Vec3, tri [3]matrix.Vec3, hit bool) (matrix.Vec3, string) {
	const reach = 12
	best := matrix.Float(reach)
	depth := matrix.Inf(1)
	ray := f.ray(f.cursor)
	label := ""
	var target matrix.Vec3
	offer := func(p matrix.Vec3, name string) {
		z := p.Subtract(ray.Origin).Dot(ray.Direction)
		if z < 0 || z > matrix.Float(f.cam.FarPlane()) {
			return
		}
		d := f.project(p).Distance(f.cursor)
		if d < best || d == best && z < depth {
			target, label, best, depth = p, name, d, z
		}
	}
	for i := range s.objects {
		o := &s.objects[i]
		offer(o.world.TransformPoint(matrix.Vec3Zero()), "Origin")
		offer(o.box.Center, "Center")
		if o.box.Extent.IsZero() {
			continue
		}
		// Keep silhouette vertices reachable even with the cursor just
		// outside the mesh, without scanning the entire stage's vertices.
		expanded := o.box
		unit := f.unit
		if !f.cam.IsOrthographic() {
			unit = 2 * (ray.Origin.Distance(o.box.Center) + o.box.Extent.Length()) / (f.size.Y() * matrix.Abs(f.cam.Projection()[matrix.Mat4x1y1]))
		}
		expanded.Extent.AddAssign(matrix.NewVec3XYZ(unit * reach))
		if _, ok := expanded.RayHit(ray); !ok {
			continue
		}
		for _, corner := range o.box.Corners() {
			offer(corner, "Corner")
		}
		if !hit {
			for _, v := range o.entity.StageData.SnapVertices {
				offer(o.world.TransformPoint(v), "Vertex")
			}
		}
	}
	if hit {
		for _, p := range tri {
			offer(p, "Vertex")
		}
		if label == "" {
			offer(closestSnapEdge(point, tri), "Edge")
		}
		if label == "" {
			return point, "Surface"
		}
	}
	return target, label
}

func closestSnapEdge(p matrix.Vec3, tri [3]matrix.Vec3) matrix.Vec3 {
	best := tri[0]
	for i, a := range tri {
		edge := tri[(i+1)%3].Subtract(a)
		t := matrix.Clamp(p.Subtract(a).Dot(edge)/edge.LengthSquared(), 0, 1)
		if q := a.Add(edge.Scale(t)); q.SquareDistance(p) < best.SquareDistance(p) {
			best = q
		}
	}
	return best
}
