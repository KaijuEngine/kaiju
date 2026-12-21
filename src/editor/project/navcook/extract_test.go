package navcook

import (
	"testing"

	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/navasset"
	data "kaijuengine.com/engine_entity_data/engine_entity_data_navigation"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func binding(v any, fields map[string]any) stages.EntityDataBinding {
	return stages.EntityDataBinding{RegistraionKey: pod.QualifiedNameForLayout(v), Fields: fields}
}
func entity(id string, pos matrix.Vec3, b ...stages.EntityDataBinding) stages.EntityDescription {
	return stages.EntityDescription{Id: id, Position: pos, Scale: matrix.Vec3One(), DataBinding: b}
}
func navStage(entities ...stages.EntityDescription) stages.Stage {
	cfg := entity("settings", matrix.Vec3{}, binding(data.NavigationSettings{}, nil))
	return stages.Stage{Id: "stage", Entities: append([]stages.EntityDescription{cfg}, entities...)}
}

func TestTemplatePreviewAndRoute(t *testing.T) {
	base := entity("floor", matrix.Vec3{}, binding(data.NavigationSurface{}, nil))
	base.Scale = matrix.Vec3{20, 1, 4}
	base.Mesh = "plane"
	cut := entity("cut", matrix.Vec3{-6, .5, 0}, binding(data.NavigationCut{}, nil))
	cut.Scale = matrix.Vec3{.5, 2, 6}
	gate := entity("gate", matrix.Vec3{1, .5, 0}, binding(data.NavigationSilhouette{}, map[string]any{"Owner": "owner"}))
	gate.Scale = matrix.Vec3{.5, 2, 6}
	owner := entity("owner", matrix.Vec3{3, 0, 0})
	owner.Rotation = matrix.Vec3{0, 180, 0}
	owner.Scale = matrix.Vec3{2, 1, 1}
	owner.TemplateId = "door-template"
	owner.Children = []stages.EntityDescription{gate}
	route := entity("route", matrix.Vec3{}, binding(data.NavigationRoute{}, nil))
	route.Children = []stages.EntityDescription{entity("a", matrix.Vec3{-2, 0, 0}), entity("b", matrix.Vec3{8, 0, 0})}
	agent := entity("walker", matrix.Vec3{}, binding(data.NavigationAgent{}, map[string]any{"Route": "route"}))
	s := navStage(base, cut, owner, route, agent)
	in, m, err := Bake(t.Context(), s, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if in.DefaultProfile != "walker" || in.Silhouettes["gate"].Box.Center[0] != 4 || len(in.routes) != 1 {
		t.Fatalf("snapshot %#v", in)
	}
	w, err := in.Preview(m)
	if err != nil {
		t.Fatal(err)
	}
	check := func(from float32, want nav.PathStatus) {
		id, err := w.Request(nav.Position{from, 0, 0}, nav.Position{8, 0, 0}, "walker")
		if err != nil {
			t.Fatal(err)
		}
		w.Step(256)
		if status := w.Result(id).Status; status != want {
			t.Fatalf("from %g: %s, want %s", from, status, want)
		}
	}
	check(-8, nav.Unreachable)
	check(-2, nav.Blocked)
	w.RemoveSilhouette("gate")
	if err := w.ApplyChanges(); err != nil {
		t.Fatal(err)
	}
	check(-2, nav.Ready)
	owner.Children[0].DataBinding[0].Fields["Disabled"] = true
	other, next, err := Bake(t.Context(), s, nil, m)
	if err != nil {
		t.Fatal(err)
	}
	if next.SourceDigest != m.SourceDigest || other.Silhouettes["gate"].Enabled {
		t.Fatal("runtime toggle changed bake or was ignored")
	}
}

func TestCollisionAndSubmesh(t *testing.T) {
	v, i := rendering.MeshPlaneData()
	set := kaiju_mesh.KaijuMeshSet{Meshes: []kaiju_mesh.KaijuMesh{{Key: "other", Verts: v, Indexes: i}, {Key: "floor", Verts: v, Indexes: i}}}
	raw, err := set.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	read := func(key string) ([]byte, error) {
		if key != "asset" {
			t.Fatalf("wrong mesh %s", key)
		}
		return raw, nil
	}
	for k := physics.ShapeBox; k <= physics.ShapeMesh; k++ {
		d := entity("shape", matrix.Vec3{3, 0, 5}, binding(data.NavigationSurface{}, map[string]any{"Source": "collision"}), binding(physics.Box3DBodyEntityData{}, map[string]any{"Shape": float64(k), "AssetKey": kaiju_mesh.MeshRefString("asset", "floor")}))
		d.Scale = matrix.Vec3{6, 1, 5}
		in, err := Extract(navStage(d), read)
		if err != nil {
			t.Fatalf("shape %v: %v", k, err)
		}
		if len(in.Source.Faces) == 0 {
			t.Fatalf("missing faces for %v", k)
		}
		if k == physics.ShapeBox || k == physics.ShapeMesh {
			_, m, err := Bake(t.Context(), navStage(d), read, nil)
			if err != nil || len(m.Groups[0].Tiles) == 0 {
				t.Fatalf("empty bake for %v: %v", k, err)
			}
		}
	}
}

func TestProviderWaterAndFilters(t *testing.T) {
	key := t.Name()
	faces := []nav.Face{{Area: nav.Solid}}
	if err := RegisterProvider(key, func(e stages.EntityDescription, m matrix.Mat4) (nav.Geometry, error) {
		return nav.Geometry{Faces: faces}, nil
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { providers.Delete(key) })
	p := entity("terrain", matrix.Vec3{}, binding(data.NavigationSurface{}, map[string]any{"Source": "provider", "Provider": key}))
	water := entity("water", matrix.Vec3{2, 3, 4}, binding(data.NavigationWater{}, map[string]any{"Current": matrix.Vec2{0, 1}}))
	ignored := entity("skip", matrix.Vec3{}, binding(data.NavigationSurface{}, map[string]any{"Layer": float64(2)}))
	gate := entity("gate", matrix.Vec3{}, binding(data.NavigationSilhouette{}, map[string]any{"Layer": float64(2)}))
	s := navStage(p, water, ignored, gate)
	s.Entities[0].DataBinding[0].Fields = map[string]any{"LayerMask": float64(1)}
	in, err := Extract(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Silhouettes) != 0 {
		t.Fatal("excluded silhouette still participates in preview")
	}
	faces[0].Area = nav.Walk
	if len(in.Source.Faces) != 3 || in.Source.Faces[0].Area != nav.Solid || in.Source.Faces[1].Area != nav.Swim || in.Water.Flow(2, 4)[1] != 1 {
		t.Fatal("provider or water snapshot mismatch")
	}
}

func TestAuthoringErrors(t *testing.T) {
	if in, err := Extract(stages.Stage{}, nil); err != nil || in != nil {
		t.Fatal("legacy stage")
	}
	for _, b := range []stages.EntityDataBinding{
		binding(data.NavigationSurface{}, nil),
		binding(data.NavigationAgent{}, map[string]any{"Profile": "unknown"}),
		binding(data.NavigationSilhouette{}, map[string]any{"Owner": "absent"}),
		binding(data.NavigationLink{}, nil),
		binding(data.NavigationRoute{}, nil),
		binding(data.NavigationSettings{}, nil),
	} {
		if _, err := Extract(navStage(entity("bad", matrix.Vec3{}, b)), nil); err == nil {
			t.Errorf("accepted invalid %s", b.RegistraionKey)
		}
	}
}

func TestLinkRecookAndStreamedArchive(t *testing.T) {
	platform := func(id string, x matrix.Float) stages.EntityDescription {
		d := entity(id, matrix.Vec3{x, 0, 4}, binding(data.NavigationSurface{}, nil))
		d.Mesh = "plane"
		d.Scale = matrix.Vec3{6, 1, 6}
		return d
	}
	link := entity("link", matrix.Vec3{12, 0, 4}, binding(data.NavigationLink{}, map[string]any{"Target": "landing"}))
	dest := entity("landing", matrix.Vec3{20, 0, 4})
	s := navStage(platform("left", 11), platform("right", 21), link, dest)
	s.Entities[0].DataBinding[0].Fields = map[string]any{"SectorSize": float64(16)}
	in, m, err := Bake(t.Context(), s, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := navasset.Encode(s.Id, m, in.SectorSize)
	if err != nil {
		t.Fatal(err)
	}
	a, err := navasset.Load(func(k string) ([]byte, error) { return archive[k], nil }, s.Id)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := a.Detail(nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := in.Preview(restored)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.Trace(nav.Position{22, 0, 4}, nav.Position{10, 0, 4}, "walker"); err != nil {
		t.Fatal(err)
	}
	link.DataBinding[0].Fields["Bidirectional"] = false
	in, next, err := Bake(t.Context(), s, nil, restored)
	if err != nil {
		t.Fatal(err)
	}
	if next.SourceDigest == m.SourceDigest {
		t.Fatal("changed link reused stale bake")
	}
	w, err = in.Preview(next)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.Trace(nav.Position{22, 0, 4}, nav.Position{10, 0, 4}, "walker"); err == nil {
		t.Fatal("one-way link allowed reverse traversal")
	}
}
