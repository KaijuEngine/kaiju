package rendering

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
	"testing"
)

func TestRayAdvancedOptIn(t *testing.T) {
	previous := rayDefaults.Swap(nil)
	t.Cleanup(func() { rayDefaults.Store(previous) })
	t.Setenv("KAIJU_RAY_PIPELINE", "1")
	for _, test := range []struct {
		mode                    string
		visible, reflection, gi bool
	}{
		{"", false, false, false}, {"0", false, false, false}, {"bogus", false, false, false},
		{"1", true, false, false}, {"low", true, false, false}, {"medium", true, false, false}, {"high", true, false, false},
		{"reflections", false, true, false}, {"gi", false, false, true}, {"advanced", true, true, true},
	} {
		t.Setenv("KAIJU_RAY_TRACING", test.mode)
		s := rayTracingSettings()
		if s.visibility() != test.visible || s.Reflections != test.reflection || s.GlobalIllumination != test.gi || s.active() != (test.visible || test.reflection || test.gi) {
			t.Fatal(test, s)
		}
		g, d := new(GPUDevice), NewDrawings()
		g.LogicalDevice.rayLimits = &rayQueryLimits{}
		d.InitRayTracing(g)
		if (g.rays != nil) != s.active() || g.rays != nil && g.rays.advanced != s.indirect() {
			t.Fatal(test, "unexpected advanced device state")
		}
	}
}

func TestRayAdvancedPlatformScope(t *testing.T) {
	t.Setenv("KAIJU_RAY_TRACING", "")
	previous := rayDefaults.Swap(nil)
	t.Cleanup(func() { rayDefaults.Store(previous) })
	c := lighting.Default()
	p := c.Default
	p.RayTracing, _ = lighting.RayTracingPreset("advanced")
	c = c.With("gallery", "windows", p, false)
	p.RayTracing, _ = lighting.RayTracingPreset("medium")
	c = c.With("gallery", "linux", p, false)
	for _, tc := range []struct {
		os                      string
		preview, rays, advanced bool
	}{
		{"android", false, false, false}, {"android", true, true, true}, {"linux", false, true, false}, {"windows", false, true, true},
	} {
		var app GPUApplication
		app.ConfigureRayTracing(c, tc.os, tc.preview)
		if app.RequestRayQueries != tc.rays || app.requestIndirect != tc.advanced {
			t.Fatal(tc, app)
		}
		g, d := new(GPUDevice), NewDrawings()
		g.LogicalDevice.rayLimits = &rayQueryLimits{}
		d.InitRayTracingApplication(g, &app)
		if (g.rays != nil) != tc.rays || g.rays != nil && g.rays.advanced != tc.advanced {
			t.Fatal(tc, "unexpected negotiated profile")
		}
	}
}

func TestRayAdvancedNormalization(t *testing.T) {
	for _, n := range []matrix.Float{0, -1, matrix.NaN(), matrix.Inf(1)} {
		s := DefaultRayTracingSettings()
		s.ReflectionDistance, s.ReflectionStrength, s.GIDistance, s.GIStrength, s.MaxRoughness, s.IndirectSamples = n, n, n, n, n, 9
		if s.normalized() != DefaultRayTracingSettings() {
			t.Fatal(s.normalized())
		}
	}
}

func TestRayAdvancedStaticMaterialInvalidation(t *testing.T) {
	f := rayTestField(t, 16)
	a, b := &Material{}, &Material{}
	s := rayScene{shadeHits: true, fields: []*StaticInstances{f}, sources: []rayMaterialSource{{material: a}}}
	p := geometryProjection{}
	s.resolve(&p, 3)
	if len(s.instances) != 4 || s.instances[0].material.material != a {
		t.Fatal("no captured material")
	}
	s.sources[0].material = b
	s.resolve(&p, 3)
	for _, r := range s.instances {
		if r.material.material != b {
			t.Fatal("stale field material")
		}
	}
	if testing.AllocsPerRun(50, func() { s.resolve(&p, 3) }) != 0 {
		t.Fatal("stable capture allocated")
	}
	s.sources, s.shadeHits = nil, false
	s.resolve(&p, 3)
	if s.instances[0].material.material != nil {
		t.Fatal("retained reference in shadow mode")
	}
}

func TestRayAdvancedRetirement(t *testing.T) {
	g := new(GPUDevice)
	r := rayRenderer{settings: DefaultRayTracingSettings(), inFlight: 5, indirectSlots: 5, indirectFailed: true}
	r.materials.records = []uint32{1}
	r.accel.cache = make(map[rayMeshKey]*rayBLAS)
	for _, i := range []int{0, 1, 0, 2} {
		if r.materials.records == nil {
			t.Fatal("freed in-flight atlas")
		}
		g.Painter.currentFrame = i
		r.submitted(g)
	}
	if r.materials.records != nil || r.accel.cache == nil || r.indirectSlots != 0 || !r.indirectFailed {
		t.Fatal("failed to retire indirect resources independently")
	}
	r.settings = RayTracingSettings{}
	for _, i := range []int{0, 2} {
		g.Painter.currentFrame = i
		r.submitted(g)
	}
	if !r.indirectFailed || r.accel.cache != nil {
		t.Fatal("failed pass must wait until device reset before retry")
	}
	r.destroy(g)
	if r.indirectFailed {
		t.Fatal("device reset blocked indirect retry")
	}
}
