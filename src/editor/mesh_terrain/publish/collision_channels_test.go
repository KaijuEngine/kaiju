package publish

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/box3d"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine_entity_data/content_id"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
)

func TestTerrainCollisionTextureChannels(t *testing.T) {
	root := newProject(t)
	d := openProject(t, root)
	addWeightMaterial(t, d)
	m, err := mt.Grid(4, 2, 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"Soil", "Gravel", "Grass", "Moss", "Snow", "Wetness"}
	m.Weights = make(map[string][]matrix.Float)
	for _, name := range names {
		m.Weights[name] = make([]matrix.Float, len(m.Positions))
	}
	tint := matrix.Color{.25, .5, .75, 1}
	for i, p := range m.Positions {
		m.Colors = append(m.Colors, tint)
		w := matrix.Clamp(.5+p[0], 0, 1)
		m.Weights["Snow"][i], m.Weights["Wetness"][i] = 1-w, w
	}
	s, err := mt.New("Ridge", m)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.Material = "strata"
	s.Doc.TextureChannels = strings.Join(names, ", ")
	s.Doc.ChannelTexelWidth, s.Doc.GridSize = .25, 2
	render, err := Compile(d, &s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.Collision = true
	s.Doc.CollisionSurfaces = "Snow:43:0.8:0.2:0.5,Wetness:81:0.1:0"
	if _, err = Place(d, &s.Doc); err == nil {
		t.Fatal("placed a missing collider")
	}
	for i := range len(m.Indices) / 3 {
		tri := m.Indices[3*i : 3*i+3]
		want := uint64(43)
		if m.Positions[tri[0]][0]+m.Positions[tri[1]][0]+m.Positions[tri[2]][0] > 0 {
			want = 81
		}
		if got, err := s.Doc.BuildProfile().CollisionSurface(&m, i+1); err != nil || got != want {
			t.Fatalf("face %d, got %d, want %d, %v", i+1, got, want, err)
		}
	}
	compiled, err := Compile(d, &s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(compiled.CollisionAssets) != 4 || !slices.Equal(compiled.Assets, render.Assets) ||
		!reflect.DeepEqual(compiled.WeightMaps, render.WeightMaps) || len(compiled.WaterAssets) != 0 {
		t.Fatal("colliders affected visible products", compiled)
	}
	placed, err := Place(d, &s.Doc)
	if err != nil || !reflect.DeepEqual(placed, compiled) {
		t.Fatal(err, placed)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	cooked := d.Cache // The reopened authoring document indexes source assets.
	d = openProject(t, root)
	db := map[string][]byte{}
	var bodies []physics.Box3DBodyEntityData
	for i, e := range d.Stage.Entities[0].Children {
		if e.Mesh != render.Assets[i] || !generatedCollider(e) || len(e.DataBinding) != 1 {
			t.Fatal(e)
		}
		visible, err := Convert(d.Files, d.Cache, e.Mesh)
		if err != nil || len(visible.Colors) == 0 || slices.ContainsFunc(visible.Colors, func(c matrix.Color) bool { return c != tint }) {
			t.Fatal("lost tint", err)
		}
		fields := e.DataBinding[0].Fields
		id := fmt.Sprint(fields["AssetKey"])
		if id != placed.CollisionAssets[i] || id == e.Mesh || fields["MeshSurfaces"] != "R:43:0.8:0.2:0.5,G:81:0.1:0" {
			t.Fatal(fields)
		}
		cc, err := cooked.Read(id)
		if err != nil {
			t.Fatal(err)
		}
		db[id], err = d.Files.ReadFile(cc.Product)
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, physics.Box3DBodyEntityData{Shape: physics.ShapeMesh, AssetKey: content_id.Mesh(id), MeshSurfaces: fields["MeshSurfaces"].(string)})
	}
	host := engine.NewHost("seam", nil, assets.NewMockDB(db))
	p := host.Physics()
	p.Start()
	t.Cleanup(p.Destroy)
	for _, body := range bodies {
		body.Init(engine.NewEntity(host.WorkGroup()), host)
	}
	for i, x := range []float32{-.02, .02} {
		hit := box3d.WorldCastRayClosest(p.World(), box3d.Pos{X: x, Y: 1, Z: .25}, box3d.Vec3{Y: -2}, box3d.DefaultQueryFilter())
		if !hit.Hit || hit.UserMaterialId != []uint64{43, 81}[i] {
			t.Fatalf("ray at %v, got %+v", x, hit)
		}
		material := box3d.ShapeGetMeshSurfaceMaterial(hit.ShapeId, i+1)
		if material.Friction != []float32{.8, .1}[i] || material.Restitution != []float32{.2, 0}[i] {
			t.Fatal(material)
		}
	}
	// Switching to a legacy same-mesh collider must clear its alternate
	// ownership marker, so switching back can still replace the collider.
	s.Doc.OutputChannels = ",Snow,,Wetness"
	shared, err := Publish(d, &s.Doc)
	if err != nil || len(shared.CollisionAssets) != 0 {
		t.Fatal("failed to reuse rendered mesh", err)
	}
	for _, e := range d.Stage.Entities[0].Children {
		fields := e.DataBinding[0].Fields
		if !generatedCollider(e) || fmt.Sprint(fields["AssetKey"]) != e.Mesh || fields["MeshSurfaces"] != "G:43:0.8:0.2:0.5,A:81:0.1:0" {
			t.Fatal("failed to clear alternate collider", fields)
		}
		delete(fields, "GeneratedMeshSource") // Legacy Stage files lack this field.
	}
	s.Doc.OutputChannels = ""
	s.Doc.CollisionSurfaces = "Wetness:81:0.1:0,Snow:43:0.8:0.2:0.5"
	next, err := Publish(d, &s.Doc)
	if err != nil || slices.Equal(next.CollisionAssets, placed.CollisionAssets) || !slices.Equal(next.Assets, placed.Assets) {
		t.Fatal("failed to replace collision assets independently", err)
	}
	first := d.Stage.Entities[0].Children[0]
	if !generatedCollider(first) || fmt.Sprint(first.DataBinding[0].Fields["AssetKey"]) != next.CollisionAssets[0] {
		t.Fatal("stale generated collider", first)
	}
	first.DataBinding[0].Fields["AssetKey"] = placed.CollisionAssets[0]
	before := d.Clone()
	if _, err := Place(d, &s.Doc); err == nil || !reflect.DeepEqual(before.Stage, d.Stage) {
		t.Fatal("replaced a custom collider")
	}
	s.Doc.Collision = false
	if _, err := Place(d, &s.Doc); err != nil {
		t.Fatal(err)
	}
	for i, e := range d.Stage.Entities[0].Children {
		if (i == 0 && !reflect.DeepEqual(e.DataBinding, first.DataBinding)) || (i != 0 && len(e.DataBinding) != 0) {
			t.Fatal("unexpected collider after disabling collision", e)
		}
	}
}
