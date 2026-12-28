/******************************************************************************/
/* rigid_body_data_binding.go                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_physics

import (
	"log/slog"
	"math"

	"kaijuengine.com/box3d"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type Shape int

const (
	ShapeBox Shape = iota
	ShapeSphere
	ShapeCapsule
	ShapeCylinder
	ShapeCone
	ShapeMesh
)

type BodyType int

const (
	BodyStatic BodyType = iota
	BodyKinematic
	BodyDynamic
)

type Box3DBodyEntityData struct {
	AssetKey            content_id.Mesh `tip:"Choose the mesh asset whose triangles form the collider when Shape is Mesh."`
	Extent              matrix.Vec3     `default:"1,1,1" tip:"Set box half-sizes along X, Y and Z. Cylinders use Y as half-height and the larger of X and Z as radius."`
	BoxOffset           matrix.Vec3     `tip:"Local center of the box relative to the entity pivot"`
	Radius              float32         `default:"1" tip:"Set the sphere, capsule or cone radius before scaling by the largest absolute world scale component."`
	Height              float32         `default:"1" tip:"Set the cone height or the distance between capsule cap centers before Y scaling."`
	Shape               Shape           `tip:"Choose the collision geometry used for physics independently of the visible mesh."`
	BodyType            BodyType        `tip:"Static bodies stay fixed. Kinematic bodies follow assigned velocities. Dynamic bodies respond to forces and collisions."`
	Density             float32         `default:"1000" tip:"Set mass per unit volume. Increasing density makes a dynamic body of the same shape heavier."`
	Friction            float32         `default:"0.6" tip:"Control resistance to sliding against other colliders. Zero gives a frictionless surface."`
	Restitution         float32         `tip:"Set how much normal speed returns after impact. Zero suppresses bounce and 1 gives an elastic collision."`
	IsSensor            bool            `tip:"Detect overlaps without physically pushing other bodies away."`
	MeshSurfaces        string          `tip:"Assign mesh triangles by dominant vertex color. Use channel:id:friction:restitution with an optional minimum weight, for example R:1:0.6:0,G:2:0.2:0.1:0.5."`
	GeneratedMeshSource string          `tip:"Identifies the generator and separate collision mesh it owns. Clear this when replacing it with a custom mesh."`
}

func init() {
	pod.Register(Shape(0))
	pod.Register(BodyType(0))
	pod.Register(content_id.Mesh(""))
	engine.RegisterEntityData(Box3DBodyEntityData{})
}

func BindingKey() string { return pod.QualifiedNameForLayout(Box3DBodyEntityData{}) }
func (Box3DBodyEntityData) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsBody
}

func (r Box3DBodyEntityData) Init(e *engine.Entity, host *engine.Host) {
	host.StartPhysics()
	p := host.Physics()
	if !p.IsActive() {
		return
	}
	def := box3d.DefaultBodyDef()
	def.Type = box3d.BodyType(r.BodyType)
	if def.Type < 0 || def.Type >= box3d.BodyTypeCount || !nonnegative(r.Density) || !nonnegative(r.Friction) || !nonnegative(r.Restitution) {
		slog.Error("invalid Box3D body or material", "entity", e.Name())
		return
	}
	entry := p.AddEntity(e, def)
	if entry == nil {
		return
	}
	shape := box3d.DefaultShapeDef()
	shape.Density = r.Density
	shape.BaseMaterial.Friction = r.Friction
	shape.BaseMaterial.Restitution = r.Restitution
	shape.IsSensor = r.IsSensor
	// Box3D requires both the sensor and each visitor to opt in.
	shape.EnableSensorEvents = true
	if id := r.createShape(host, entry.Body, &shape, e.Transform.WorldScale()); id != box3d.NullShapeId {
		return
	}
	p.RemoveEntity(e)
	slog.Error("could not create Box3D collider", "entity", e.Name(), "shape", r.Shape)
}

func nonnegative(x float32) bool { return box3d.IsValidFloat(x) && x >= 0 }

func (r Box3DBodyEntityData) createShape(host *engine.Host, body box3d.BodyId, def *box3d.ShapeDef, worldScale matrix.Vec3) box3d.ShapeId {
	scale := matrix.Vec3Abs(worldScale)
	half := engine.PhysicsVector(r.Extent.Multiply(scale))
	radius := r.Radius * float32(scale.LongestAxisValue())
	height := r.Height * float32(scale.Y())
	if !box3d.IsValidVec3(half) || !box3d.IsValidVec3(engine.PhysicsVector(worldScale)) || !box3d.IsValidFloat(height) || !box3d.IsValidFloat(radius) {
		return box3d.NullShapeId
	}
	const sides = 16
	switch r.Shape {
	case ShapeBox:
		offset := engine.PhysicsVector(r.BoxOffset.Multiply(worldScale))
		if min(half.X, half.Y, half.Z) > 0 && box3d.IsValidVec3(offset) {
			hull := box3d.MakeOffsetBoxHull(half.X, half.Y, half.Z, offset)
			return box3d.CreateHullShape(body, def, &hull.Base)
		}
	case ShapeSphere:
		if radius > 0 {
			return box3d.CreateSphereShape(body, def, &box3d.Sphere{Radius: radius})
		}
	case ShapeCapsule:
		if radius > 0 && height >= 0 {
			return box3d.CreateCapsuleShape(body, def, &box3d.Capsule{
				Center1: box3d.Vec3{Y: -height / 2}, Center2: box3d.Vec3{Y: height / 2}, Radius: radius,
			})
		}
	case ShapeCylinder:
		r := max(half.X, half.Z)
		if r > 0 && half.Y > 0 {
			hull := box3d.CreateCylinder(2*half.Y, r, -half.Y, sides)
			return box3d.CreateHullShape(body, def, hull)
		}
	case ShapeCone:
		if radius > 0 && height > 0 {
			points := []box3d.Vec3{{Y: height / 2}}
			for i := range sides {
				sin, cos := math.Sincos(2 * math.Pi * float64(i) / sides)
				points = append(points, box3d.Vec3{X: radius * float32(cos), Y: -height / 2, Z: radius * float32(sin)})
			}
			if hull := box3d.CreateHull(points, len(points)); hull != nil {
				return box3d.CreateHullShape(body, def, hull)
			}
		}
	case ShapeMesh:
		if r.AssetKey == "" {
			break
		}
		mesh, err := kaiju_mesh.ReadMesh(string(r.AssetKey), host)
		if err != nil {
			slog.Error("reading Box3D mesh", "asset", r.AssetKey, "error", err)
			break
		}
		if len(mesh.Indexes) < 3 || len(mesh.Indexes)%3 != 0 {
			break
		}
		data := box3d.MeshDef{Vertices: make([]box3d.Vec3, len(mesh.Verts)), Indices: make([]int32, len(mesh.Indexes)), IdentifyEdges: true}
		for i, v := range mesh.Verts {
			data.Vertices[i] = engine.PhysicsVector(v.Position)
		}
		for i, index := range mesh.Indexes {
			if uint64(index) >= uint64(len(mesh.Verts)) {
				return box3d.NullShapeId
			}
			data.Indices[i] = int32(index)
		}
		if err := applyMeshSurfaces(r.MeshSurfaces, &mesh, &data, def); err != nil {
			slog.Error("invalid Box3D mesh surfaces", "asset", r.AssetKey, "error", err)
			break
		}
		if cooked := box3d.CreateMesh(&data, nil); cooked != nil {
			return box3d.CreateMeshShape(body, def, cooked, engine.PhysicsVector(worldScale))
		}
	}
	return box3d.NullShapeId
}
