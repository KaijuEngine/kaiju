package navcook

import (
	"fmt"
	"math"
	"sync"

	"kaijuengine.com/engine/stages"
	nav "kaijuengine.com/engine/systems/navigation"
	data "kaijuengine.com/engine_entity_data/engine_entity_data_navigation"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// Provider supplies world-space geometry for procedural or terrain entities.
// Providers run synchronously while collecting the Stage, never on bake workers.
// They must treat the description as read-only. Walkable providers retain
// authored area values (including solid walls and water).
type Provider func(entity stages.EntityDescription, world matrix.Mat4) (nav.Geometry, error)

var providers sync.Map

// RegisterProvider installs a named source during editor or cooker startup.
func RegisterProvider(name string, p Provider) error {
	if name == "" || p == nil {
		return fmt.Errorf("invalid navigation geometry provider")
	}
	if _, exists := providers.LoadOrStore(name, p); exists {
		return fmt.Errorf("navigation provider %q already registered", name)
	}
	return nil
}

func (x *snapshot) surface(n *node, s data.NavigationSurface) error {
	area := nav.Walk
	switch s.Role {
	case "walkable":
	case "obstacle":
		area = nav.Solid
	default:
		return fmt.Errorf("unknown navigation surface role %q", s.Role)
	}
	if !n.box().Valid() {
		return fmt.Errorf("invalid navigation surface transform")
	}
	switch s.Source {
	case "mesh":
		return x.mesh(n.desc.Mesh, n.world, area)
	case "collision":
		if n.body == nil || n.body.IsSensor || n.body.BodyType != physics.BodyStatic {
			return fmt.Errorf("navigation collision surface requires a static, non-sensor Box3D body")
		}
		return x.collider(n, area)
	case "provider":
		provider, ok := providers.Load(s.Provider)
		if !ok {
			return fmt.Errorf("unknown navigation provider %q", s.Provider)
		}
		g, err := provider.(Provider)(*n.desc, n.world)
		if err != nil {
			return err
		}
		for _, f := range g.Faces {
			if area == nav.Solid {
				f.Area = nav.Solid
			}
			x.Source.Faces = append(x.Source.Faces, f)
		}
		x.Source.Cuts = append(x.Source.Cuts, g.Cuts...)
		x.Source.Links = append(x.Source.Links, g.Links...)
		return nil
	}
	return fmt.Errorf("unknown navigation surface source %q", s.Source)
}

func (x *snapshot) mesh(id string, m matrix.Mat4, area uint8) error {
	ref := kaiju_mesh.ParseMeshRef(id)
	set, ok := x.meshes[ref.Asset]
	if !ok {
		if verts, indices, builtin := rendering.BuiltInMeshData(ref.Asset); builtin {
			set.Meshes = []kaiju_mesh.KaijuMesh{{Verts: verts, Indexes: indices}}
		} else {
			if ref.Asset == "" || x.read == nil {
				return fmt.Errorf("missing navigation mesh %q", id)
			}
			b, err := x.read(ref.Asset)
			if err != nil {
				return fmt.Errorf("read navigation mesh %q: %w", id, err)
			}
			if set, err = kaiju_mesh.DeserializeSet(b); err != nil {
				return fmt.Errorf("decode navigation mesh %q: %w", id, err)
			}
		}
		x.meshes[ref.Asset] = set
	}
	mesh, ok := set.MeshByKey(ref.Key)
	if !ok || mesh.Topology != "" || len(mesh.Indexes) == 0 || len(mesh.Indexes)%3 != 0 {
		return fmt.Errorf("invalid or missing navigation mesh %q", id)
	}
	origin := m.TransformPoint(matrix.Vec3{})
	axis := func(i int) matrix.Vec3 { var a matrix.Vec3; a[i] = 1; return m.TransformPoint(a).Subtract(origin) }
	mirrored := axis(0).Cross(axis(1)).Dot(axis(2)) < 0
	points := make([]nav.Position, len(mesh.Verts))
	for i, v := range mesh.Verts {
		points[i] = nav.PositionFromVec3(m.TransformPoint(v.Position))
	}
	for i := 0; i < len(mesh.Indexes); i += 3 {
		face := nav.Face{Area: area}
		for j, k := range mesh.Indexes[i : i+3] {
			if uint64(k) >= uint64(len(points)) {
				return fmt.Errorf("invalid triangle index in mesh %q", id)
			}
			face.Points[j] = points[k]
		}
		if mirrored {
			face.Points[1], face.Points[2] = face.Points[2], face.Points[1]
		}
		x.Source.Faces = append(x.Source.Faces, face)
	}
	return nil
}

// Follow Box3DBodyEntityData's world-scale conventions. Only sphere and capsule
// caps are approximations; the other primitives use the authored hull vertices.
func (x *snapshot) collider(n *node, area uint8) error {
	b := n.body
	scale := matrix.Vec3Abs(n.scale)
	half := b.Extent.Multiply(scale)
	r := matrix.Float(b.Radius) * scale.LongestAxisValue()
	h := matrix.Float(b.Height) * scale[1] / 2
	transform := matrix.QuaternionFromEuler(n.rotation).ToMat4()
	transform.Translate(n.position)
	tri := func(a, b, c matrix.Vec3) {
		f := nav.Face{Area: area}
		for j, p := range [3]matrix.Vec3{a, b, c} {
			f.Points[j] = nav.PositionFromVec3(transform.TransformPoint(p))
		}
		x.Source.Faces = append(x.Source.Faces, f)
	}
	type ring struct{ radius, y matrix.Float }
	var rings []ring
	switch b.Shape {
	case physics.ShapeMesh:
		m := matrix.Mat4Identity()
		m.Scale(n.scale)
		m.MultiplyAssign(transform)
		return x.mesh(string(b.AssetKey), m, area)
	case physics.ShapeBox:
		if min(half[0], half[1], half[2]) <= 0 {
			return fmt.Errorf("invalid collision box")
		}
		offset := b.BoxOffset.Multiply(n.scale)
		for i := range 3 {
			var u, v, w matrix.Vec3
			j, k := (i+1)%3, (i+2)%3
			u[i], v[j], w[k] = half[i], half[j], half[k]
			for range 2 {
				center := offset.Add(u)
				a, b, c, d := center.Subtract(v).Subtract(w), center.Add(v).Subtract(w), center.Add(v).Add(w), center.Subtract(v).Add(w)
				tri(a, b, c)
				tri(a, c, d)
				u = u.Scale(-1)
				v = v.Scale(-1)
			}
		}
		return nil
	case physics.ShapeCone:
		if r <= 0 || h <= 0 {
			return fmt.Errorf("invalid collision cone")
		}
		rings = []ring{{0, -h}, {r, -h}, {0, h}}
	case physics.ShapeCylinder:
		r, h = max(half[0], half[2]), half[1]
		if r <= 0 || h <= 0 {
			return fmt.Errorf("invalid collision cylinder")
		}
		rings = []ring{{0, -h}, {r, -h}, {r, h}, {0, h}}
	case physics.ShapeCapsule, physics.ShapeSphere:
		if b.Shape == physics.ShapeSphere {
			h = 0
		}
		if r <= 0 || h < 0 {
			return fmt.Errorf("invalid spherical collider")
		}
		for i := -4; i <= 4; i++ {
			sin, cos := math.Sincos(float64(i) * math.Pi / 8)
			if i == -4 || i == 4 {
				cos = 0
			}
			dy := -h
			if i >= 0 {
				dy = h
			}
			if i == 0 && h > 0 {
				rings = append(rings, ring{r, -h})
			}
			rings = append(rings, ring{r * matrix.Float(cos), dy + r*matrix.Float(sin)})
		}
	default:
		return fmt.Errorf("unknown collision shape %v", b.Shape)
	}
	const sides = 16
	point := func(r ring, i int) matrix.Vec3 {
		sin, cos := math.Sincos(float64(i%sides) * 2 * math.Pi / sides)
		return matrix.Vec3{r.radius * matrix.Float(cos), r.y, r.radius * matrix.Float(sin)}
	}
	for i := 1; i < len(rings); i++ {
		lo, hi := rings[i-1], rings[i]
		for j := range sides {
			if lo.radius > 0 {
				tri(point(lo, j), point(hi, j), point(lo, j+1))
			}
			if hi.radius > 0 {
				tri(point(hi, j), point(hi, j+1), point(lo, j+1))
			}
		}
	}
	return nil
}
