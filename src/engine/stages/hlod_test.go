package stages_test

import (
	"fmt"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func hlodStage(t *testing.T, count int, proxy string) (*engine.Host, stages.Stage) {
	t.Helper()
	mesh := kaiju_mesh.KaijuMesh{Name: "section", Verts: []rendering.Vertex{{Position: matrix.Vec3Zero()}, {Position: matrix.Vec3{1, 0, 0}}, {Position: matrix.Vec3Up()}}, Indexes: []uint32{0, 1, 2}}
	raw, err := mesh.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"detail": raw, "far": raw}
	for i := range count {
		files[fmt.Sprintf("region%d", i)] = raw
	}
	db := assets.NewMockDB(files)
	h := engine.NewHost("hlod", nil, db)
	*h.MeshCache() = rendering.NewMeshCache(nil, db)
	*h.MaterialCache() = rendering.NewMaterialCache(nil, db)
	for _, id := range []string{"rock", "soil"} {
		h.MaterialCache().AddMaterial(&rendering.Material{Id: id, Shader: rendering.NewShader(rendering.ShaderDataCompiled{Name: "basic"}), Textures: []*rendering.Texture{{Key: "solid"}}})
	}
	parent := stages.EntityDescription{Id: "parent", Scale: matrix.Vec3One(), Position: matrix.Vec3{100, 0, 0}}
	for i := range count {
		b := response.SpatialMesh{Center: matrix.Vec3{matrix.Float(i), 0, 0}, Radius: 1, Distance: 50, HLODSource: response.HLODSourceKey("detail", nil)}
		b.SetHLOD(proxy, 10, count, nil)
		parent.Children = append(parent.Children, stages.EntityDescription{
			Id: fmt.Sprint(i), Mesh: "detail", Material: "rock", Scale: matrix.Vec3One(),
			DataBinding: []stages.EntityDataBinding{{RegistraionKey: response.SpatialMeshKey(), Fields: map[string]any{
				"Center": b.Center, "Radius": b.Radius, "Distance": b.Distance, "HLODMesh": proxy, "HLODDistance": b.HLODDistance, "HLODMembers": count, "HLODSource": b.HLODSource,
			}}},
			RawDataBinding: []any{b},
		})
	}
	return h, stages.Stage{Entities: []stages.EntityDescription{parent}}
}

func TestTerrainHLODCameraSwitch(t *testing.T) {
	// Six members exceed a single frame's load budget. The proxy must
	// remain visible until the last detail draw is ready.
	h, stage := hlodStage(t, 6, "far")
	entities := stage.Load(h).EntitiesById
	children := entities["parent"].Children
	eye := func(x matrix.Float) {
		h.PrimaryCamera().SetPosition(matrix.Vec3{x, 0, 0})
		h.OnFrameEnd.Execute()
	}
	eye(126)
	if _, ok := h.MeshCache().FindMesh("detail"); ok {
		t.Fatal("loaded detail during far start")
	}
	proxies := children[0].NamedData(stages.HLODProxyKey)
	if len(proxies) != 1 {
		t.Fatal("missing or duplicate proxy", proxies)
	}
	proxy := proxies[0].(rendering.DrawInstance)
	check := func(far, near bool) {
		t.Helper()
		if proxy.IsInView() != far {
			t.Fatal("wrong proxy visibility", proxy.IsInView())
		}
		for i, e := range children {
			visible := e.ShaderData() != nil && e.ShaderData().IsInView()
			if visible != near {
				t.Fatalf("member %d drew %v, expected %v", i, visible, near)
			}
		}
	}
	check(true, false)
	eye(110)
	check(true, false)
	eye(110)
	check(false, true)
	eye(116.5)
	check(false, true) // 10% hysteresis
	eye(118)
	check(true, false)
	eye(168)
	check(false, false)
	eye(120)
	check(true, false)
	children[1].Transform.SetPosition(matrix.Vec3{0, 2, 0})
	eye(120)
	check(false, true)
	children[1].Transform.SetPosition(matrix.Vec3{})
	eye(120)
	check(true, false)
	release := children[1].ShaderData().Base().HideForVirtualTexture()
	eye(120)
	if proxy.IsInView() || children[1].ShaderData().IsInView() || !children[0].ShaderData().IsInView() {
		t.Fatal("RVT suppression leaked through aggregate")
	}
	release()
	eye(120)
	check(true, false)
	for _, e := range children {
		if len(e.NamedData("ShaderData")) != 1 {
			t.Fatal("detail draw replaced or duplicated")
		}
		e.OnDestroy.Execute()
	}
	if !proxy.IsDestroyed() || !h.OnFrameEnd.IsEmpty() {
		t.Fatal("region survived destruction")
	}
}

func TestTerrainHLODColdWriter(t *testing.T) {
	for _, mode := range []string{"always", "never", "stream only"} {
		t.Run(mode, func(t *testing.T) {
			h, stage := hlodStage(t, 1, "far")
			part := &stage.Entities[0].Children[0]
			if mode == "stream only" {
				part.DataBinding[0].Fields = map[string]any{"Distance": 10}
				part.RawDataBinding[0] = response.SpatialMesh{Distance: 10}
			}
			pass := mode
			if pass == "stream only" {
				pass = "always"
			}
			part.DataBinding = append(part.DataBinding, stages.EntityDataBinding{RegistraionKey: response.TerrainVTKey(), Fields: map[string]any{
				"Writer": true, "Receiver": false, "Asset": "projection", "MainPass": pass, "Enabled": true,
			}})
			part.RawDataBinding = append(part.RawDataBinding, response.TerrainVT{Writer: true, Asset: "projection", MainPass: pass, Enabled: true})
			h.PrimaryCamera().SetPosition(matrix.Vec3{125, 0, 0})
			e := stage.Load(h).EntitiesById["0"]
			defer e.OnDestroy.Execute()
			h.OnFrameEnd.Execute()
			if _, ok := h.MeshCache().FindMesh("detail"); ok {
				t.Fatal("far writer submitted detail geometry")
			}
			materials := e.NamedData(engine.DynamicMaterialKey)
			source := e.ShaderData()
			if mode == "stream only" {
				if len(materials) != 0 || source != nil {
					t.Fatal("ordinary spatial load stopped being deferred")
				}
			} else {
				if len(materials) != 1 || materials[0].(*rendering.Material).SelectRoot().Id != "rock" || source == nil || source.IsInView() {
					t.Fatal("cold writer did not retain its own material and suppressed draw")
				}
				if keys := e.NamedData(engine.TextureWriterMeshKey); len(keys) != 1 || keys[0] != "detail" {
					t.Fatal("lost writer source", keys)
				}
				if proxy := e.NamedData(stages.HLODProxyKey); mode == "never" && len(proxy) > 0 || mode == "always" && (len(proxy) != 1 || !proxy[0].(rendering.DrawInstance).IsInView()) {
					t.Fatal("proxy bypassed MainPass", mode)
				}
			}
			h.PrimaryCamera().SetPosition(matrix.Vec3{104, 0, 0})
			h.OnFrameEnd.Execute()
			if sd := e.ShaderData(); sd == nil || sd.IsInView() != (mode != "never") || source != nil && source != sd || len(e.NamedData(engine.DynamicMaterialKey)) != 1 {
				t.Fatal("writer replaced, duplicated or exposed on return")
			}
		})
	}
}

func TestTerrainHLODFallback(t *testing.T) {
	for _, reason := range []string{"material", "missing member", "missing asset", "override"} {
		t.Run(reason, func(t *testing.T) {
			id := "far"
			if reason == "missing asset" {
				id = "missing"
			}
			h, stage := hlodStage(t, 2, id)
			root := &stage.Entities[0]
			switch reason {
			case "material":
				root.Children[1].Material = "soil"
			case "missing member":
				root.Children = root.Children[:1]
			case "override":
				root.Children[1].Position = matrix.Vec3{2, 0, 0}
			}
			children := stage.Load(h).EntitiesById["parent"].Children
			h.PrimaryCamera().SetPosition(matrix.Vec3{125, 0, 0})
			h.OnFrameEnd.Execute()
			for _, e := range children {
				if len(e.NamedData(stages.HLODProxyKey)) > 0 || e.ShaderData() == nil || !e.ShaderData().IsInView() {
					t.Fatal("did not fall back to the original sections")
				}
			}
		})
	}
}
