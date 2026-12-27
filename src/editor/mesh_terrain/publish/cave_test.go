package publish

import (
	"testing"

	"kaijuengine.com/box3d"
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/geometry"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// A vertical ray from inside must find the underside of the roof while
// an exterior ray at the same XZ finds the top. A height field cannot
// represent all three surfaces.
func TestMeshTerrainTunnel(t *testing.T) {
	t.Run("through solid box", func(t *testing.T) {
		checkCave(t, 4, 0, -1,
			mt.Operation{Tool: "box", Size: matrix.Vec3{12, 8, 10}},
			mt.Operation{Tool: "boolean", Mode: "subtract", Size: matrix.Vec3{3, 3, 16}})
	})
	t.Run("cave in sculpted hill", func(t *testing.T) {
		// The opening faces -Z. From Z=-7 the first obstacle must be the
		// back wall at Z=2, nine units past the start of the ray.
		checkCave(t, 6, 2.5, 9,
			mt.Operation{Tool: "rectangle", Size: matrix.Vec3{20, 1, 20}, Segments: 32},
			mt.Operation{Tool: "heightSculpt", Radius: 7, Strength: 6, Falloff: .75},
			mt.Operation{Tool: "boolean", Mode: "subtract", Center: matrix.Vec3{0, 2.5, -3}, Size: matrix.Vec3{3, 3, 10}})
	})
}

func checkCave(t *testing.T, roof, centerY, passage matrix.Float, ops ...mt.Operation) {
	root := newProject(t)
	d := openProject(t, root)
	s, err := mt.New("Tunnel", mt.Mesh{})
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.Collision = true
	for _, op := range ops {
		if err := s.Apply(op); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Save(d.Files.Root, ""); err != nil {
		t.Fatal(err)
	}
	result, err := Publish(d, &s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	fresh := openProject(t, root)
	stage := fresh.Stage.Entities[0]
	if stage.Id != result.Root || len(stage.Children) != result.Sections {
		t.Fatal("lost tunnel on reopen")
	}

	// Exercise the real debug game asset index and component deserializer.
	// No GPU is required for cluster selection or Box3D ray queries.
	t.Chdir(root)
	db, err := assets.NewDebugContentDatabase()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	host := engine.NewHost("Tunnel", nil, db)
	host.Physics().Start()
	t.Cleanup(host.Physics().Destroy)
	body := codegen.GeneratedTypeFromValue(physics.BindingKey(), physics.Box3DBodyEntityData{})
	var converted, cut, coarse []mt.Mesh
	for _, part := range stage.Children {
		mesh, err := Convert(fresh.Files, fresh.Cache, part.Mesh)
		if err != nil {
			t.Fatal(err)
		}
		converted = append(converted, mesh)
		product, err := km.ReadMesh(part.Mesh, host)
		if err != nil {
			t.Fatal(err)
		}
		h := product.VirtualizedGeometry
		if h == nil {
			t.Fatal("missing virtualized geometry", part.Mesh)
		}
		positions := make([]matrix.Vec3, len(product.Verts))
		for i, v := range product.Verts {
			positions[i] = v.Position
		}
		all := func(int) bool { return true }
		selectMesh := func(resident func(int) bool) mt.Mesh {
			detail := mt.Mesh{Positions: positions}
			h.Cut(make([]bool, len(h.Groups)), all, resident, func(int) {}, func(i, j int) {
				c := h.Groups[i].Clusters[j]
				detail.Indices = append(detail.Indices, h.Indices[c.First:c.First+c.Count]...)
			})
			return detail
		}
		cut = append(cut, selectMesh(all))
		coarse = append(coarse, selectMesh(h.Root))
		if !generatedCollider(part) {
			t.Fatal("missing tunnel collider", part.Name)
		}
		binding := part.DataBinding[0]
		var entry entity_data_binding.EntityDataEntry
		if err := entry.LoadSaved(body, binding.Version, binding.Fields, false); err != nil {
			t.Fatal(err)
		}
		e := engine.NewEntity(host.WorkGroup())
		e.Transform.SetPosition(part.Position)
		e.Transform.SetRotation(part.Rotation)
		e.Transform.SetScale(part.Scale)
		entry.BoundData.(engine.EntityData).Init(e, host)
	}
	for _, probe := range []struct {
		name        string
		from, delta matrix.Vec3
		want        matrix.Float // distance, negative for a clear path
	}{
		{"roof", matrix.Vec3{.17, roof + 2, .31}, matrix.Vec3{0, -12, 0}, 2},
		{"ceiling", matrix.Vec3{.17, centerY, .31}, matrix.Vec3{0, 6, 0}, 1.5},
		{"floor", matrix.Vec3{.17, centerY, .31}, matrix.Vec3{0, -6, 0}, 1.5},
		{"wall", matrix.Vec3{0, centerY + .23, .31}, matrix.Vec3{7, 0, 0}, 1.5},
		{"passage", matrix.Vec3{.17, centerY + .23, -7}, matrix.Vec3{0, 0, 14}, passage},
	} {
		test := func(label string, hit matrix.Float) {
			if matrix.Abs(hit-probe.want) > 1e-4 {
				t.Errorf("%s %s: distance %g, want %g", label, probe.name, hit, probe.want)
			}
		}
		ray := geometry.Ray{Origin: probe.from, Direction: probe.delta.Normal()}
		test("converted", tunnelDistance(ray, probe.delta.Length(), converted))
		test("virtualized", tunnelDistance(ray, probe.delta.Length(), cut))
		// The coarsest cut can simplify the hill, but must leave the mouth
		// open even before the requested refinement pages are resident.
		if probe.name == "passage" {
			test("root clusters", tunnelDistance(ray, probe.delta.Length(), coarse))
		}
		hit := box3d.WorldCastRayClosest(host.Physics().World(), engine.PhysicsVector(probe.from), engine.PhysicsVector(probe.delta), box3d.DefaultQueryFilter())
		dist := matrix.Float(-1)
		if hit.Hit {
			dist = matrix.Float(hit.Fraction) * probe.delta.Length()
		}
		test("collider", dist)
	}
}

func tunnelDistance(ray geometry.Ray, length matrix.Float, parts []mt.Mesh) matrix.Float {
	best := matrix.Float(-1)
	for _, part := range parts {
		for i := 0; i < len(part.Indices); i += 3 {
			tri := part.Indices[i : i+3]
			if p, ok := ray.TriangleHit(length, part.Positions[tri[0]], part.Positions[tri[1]], part.Positions[tri[2]]); ok {
				if d := p.Distance(ray.Origin); best < 0 || d < best {
					best = d
				}
			}
		}
	}
	return best
}
