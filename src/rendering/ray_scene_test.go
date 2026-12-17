package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
)

func TestRayOptIn(t *testing.T) {
	previous := rayDefaults.Swap(nil)
	t.Cleanup(func() { rayDefaults.Store(previous) })
	t.Setenv("KAIJU_RAY_TRACING", "")
	if rayTracingRequested() {
		t.Fatal("unexpected startup request")
	}
	g, d := new(GPUDevice), NewDrawings()
	d.InitRayTracing(g)
	if g.rays != nil || d.rays != nil || g.RayTracingStats() != (RayTracingStats{}) {
		t.Fatal("disabled game created ray state")
	}
	SetRayTracingDefaults(RayTracingSettings{ContactShadows: true, ContactDistance: .25})
	if s := rayTracingSettings(); !s.ContactShadows || s.AmbientOcclusion || s.ContactDistance != .25 || s.MaxDistance <= 0 {
		t.Fatal(s)
	}
	d.InitRayTracing(g)
	if g.rays != nil || d.rays != nil {
		t.Fatal("unsupported device created ray state")
	}
	g.LogicalDevice.rayLimits = &rayQueryLimits{}
	for _, tc := range []struct {
		env         string
		contact, ao bool
	}{
		{"off", false, false}, {"0", false, false}, {"bad", false, false}, {"contact", true, false}, {"ao", false, true}, {"auto", true, true}, {"1", true, true},
	} {
		t.Setenv("KAIJU_RAY_TRACING", tc.env)
		s := rayTracingSettings()
		if s.ContactShadows != tc.contact || s.AmbientOcclusion != tc.ao {
			t.Fatalf("%q: %+v", tc.env, s)
		}
	}
	d.InitRayTracing(g)
	if g.rays == nil || g.rays != d.rays {
		t.Fatal("capture and recording must share ray state")
	}
}

func TestRayRejectsInvalidSettingsAndPlacements(t *testing.T) {
	s := DefaultRayTracingSettings()
	s.ContactDistance = -1
	s.MaxDistance = matrix.Inf(1)
	s.AORadius = matrix.NaN()
	s.AOStrength = 2
	if s.normalized() != DefaultRayTracingSettings() {
		t.Fatal("invalid push constants")
	}
	for _, test := range []struct {
		i     int
		value matrix.Float
	}{
		{0, 0}, {3, 1}, {15, 0}, {10, matrix.NaN()}, {13, matrix.Inf(-1)},
	} {
		m := matrix.Mat4Identity()
		m[test.i] = test.value
		if len(appendRay(nil, &Mesh{}, m)) != 0 {
			t.Fatalf("accepted %v", m)
		}
	}
	mirrored := matrix.Mat4Identity()
	mirrored[0] = -1
	if len(appendRay(nil, &Mesh{}, mirrored)) != 1 {
		t.Fatal("negative scale is valid")
	}
}

func TestRayStockMaterials(t *testing.T) {
	m := &Material{Shader: &Shader{pipelineInfo: &ShaderPipelineDataCompiled{}}}
	p := m.Shader.pipelineInfo
	p.InputAssembly.Topology = gpu_enums.PrimitiveTopologyTriangleList
	p.Rasterization.PolygonMode = gpu_enums.PolygonModeFill
	p.DepthStencil.DepthWriteEnable = true
	m.Shader.data.Vertex = "basic.vert.spv"
	for frag, want := range map[string]bool{"basic.frag.spv": true, "basic_transparent_basic.frag.spv": false, "pbr.frag.spv": false} {
		m.Shader.data.Fragment = frag
		if m.rayCaster() != want {
			t.Error(frag)
		}
	}
	m.Shader.data.Vertex = "pbr.vert.spv"
	for frag, want := range map[string]bool{"pbr.frag.spv": true, "pbr_opaque.frag.spv": true, "pbr_masked.frag.spv": false, "water.frag.spv": false} {
		m.Shader.data.Fragment = frag
		if m.rayCaster() != want {
			t.Error(frag)
		}
	}
	m.Shader.data.Fragment = "pbr.frag.spv"
	m.Shader.data.Geometry = "displaced.geom.spv"
	if m.rayCaster() {
		t.Error("displaced surface should not cast")
	}
}

func TestRayRigidCapture(t *testing.T) {
	b := &ShaderDataCombine{ShaderDataBase: NewShaderDataBase()}
	b.viewCulled = true
	g := DrawInstanceGroup{Mesh: &Mesh{}, Instances: []DrawInstance{b}}
	var s rayScene
	var p geometryProjection
	s.add(&g, &p, 5)
	b.model[12] = 2
	s.add(&g, &p, 5)
	b.Deactivate()
	s.add(&g, &p, 5)
	b.Activate()
	b.SetEntityActive(false)
	s.add(&g, &p, 5)
	b.SetEntityActive(true)
	g.Mesh.dynamic = true
	s.add(&g, &p, 5)
	g.Mesh.dynamic = false
	b.aabb.Center[1] = 10
	s.add(&g, &p, 5)
	if len(s.moving) != 2 || s.moving[0].model[12] != 0 || s.moving[1].model[12] != 2 {
		t.Fatalf("rigid capture %v", s.moving)
	}
}

func rayTestField(t testing.TB, count int) *StaticInstances {
	t.Helper()
	models := make([]matrix.Mat4, count)
	for i := range models {
		models[i] = matrix.Mat4Identity()
		models[i][12] = matrix.Float(i)
	}
	field, err := NewStaticInstances(&Mesh{}, models)
	if err != nil {
		t.Fatal(err)
	}
	return field
}

func TestRayStaticCache(t *testing.T) {
	f := rayTestField(t, 1024)
	s := rayScene{fields: []*StaticInstances{f}}
	p := &geometryProjection{}
	s.resolve(p, 2)
	if s.staticCount != 3 {
		t.Fatalf("static: %d", s.staticCount)
	}
	s.moving = appendRay(nil, &Mesh{}, matrix.Mat4Identity())
	if n := testing.AllocsPerRun(100, func() { s.resolve(p, 2) }); n != 0 {
		t.Fatalf("cached capture: %g allocs", n)
	}
	if len(s.instances) != 4 {
		t.Fatal("lost rigid body")
	}
	p.eye[0] = 500
	s.resolve(p, 2)
	if len(s.instances) != 6 {
		t.Fatal("stale eye")
	}
	s.fields = nil
	s.resolve(p, 2)
	if len(s.instances) != 1 {
		t.Fatal("stale field")
	}
}

func BenchmarkRayCapture(b *testing.B) {
	f := rayTestField(b, 100000)
	for _, moving := range []bool{false, true} {
		name := "stationary"
		if moving {
			name = "moving"
		}
		b.Run(name, func(b *testing.B) {
			s := rayScene{fields: []*StaticInstances{f}}
			p := &geometryProjection{}
			p.eye[0] = 50000
			s.resolve(p, 5000)
			b.ReportAllocs()
			for b.Loop() {
				if moving {
					p.eye[0] = 100001 - p.eye[0]
				}
				s.resolve(p, 5000)
			}
		})
	}
}
