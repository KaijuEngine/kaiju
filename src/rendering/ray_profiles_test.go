package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func TestRayPlatformNegotiation(t *testing.T) {
	c := lighting.Default()
	if RayTracingForPlatform(c, "windows") {
		t.Fatal("raster project requested extensions")
	}
	on, off := c.Default, c.Default
	on.RayTracing, _ = lighting.RayTracingPreset("medium")
	off.RayTracing, _ = lighting.RayTracingPreset("off")
	c = c.With("forest", "linux", on, false)
	if !RayTracingForPlatform(c, "linux") || RayTracingForPlatform(c, "windows") {
		t.Fatal("cross-platform stage leak")
	}
	c = c.With("forest", "", on, false).With("forest", "windows", off, false)
	if RayTracingForPlatform(c, "windows") || !RayTracingForPlatform(c, "darwin") {
		t.Fatal("stage override precedence")
	}
	c = c.With("", "", on, false).With("", "windows", off, false)
	if RayTracingForPlatform(c, "windows") {
		t.Fatal("overridden default requested extensions")
	}
	c = c.With("cave", "windows", on, false)
	if !RayTracingForPlatform(c, "windows") {
		t.Fatal("missing stage-only request")
	}
}

func TestRayProfileDefaultsAndOverrides(t *testing.T) {
	for _, name := range []string{"low", "medium", "high"} {
		t.Setenv("KAIJU_RAY_TRACING", name)
		p, err := lighting.RayTracingPreset(name)
		if err != nil {
			t.Fatal(err)
		}
		s := rayTracingSettings()
		if s != RayTracingProfile(p) || !s.active() || !s.Denoise || !s.DirectionalShadows || s.Samples != p.Samples || s.LocalShadows != p.LocalShadows || s.Animated != p.Animated || s.Foliage != p.Foliage {
			t.Fatal(name, s)
		}
	}
	for _, v := range []matrix.Float{-1, matrix.Inf(1), matrix.NaN()} {
		s := RayTracingSettings{LocalShadows: true, ShadowDistance: v, SunRadius: v, LocalRadius: v, HistoryWeight: v, MaxLights: 200, Samples: -1}.normalized()
		if !s.active() || s.SunRadius != 0 || s.LocalRadius != 0 || s.ShadowDistance != 10 || s.HistoryWeight != 0 || s.MaxLights != 4 || s.Samples != 1 {
			t.Fatal(s)
		}
	}
	if (RayTracingSettings{Animated: true, Foliage: true, Denoise: true}).active() {
		t.Fatal("geometry flags alone enabled effects")
	}
}

func TestRayProfileSwitchAndHistory(t *testing.T) {
	p := lighting.Default().Default
	p.RayTracing, _ = lighting.RayTracingPreset("medium")
	v := RenderViewFrame{Enabled: true, Options: RenderViewOptions{Lighting: p}}
	r := &rayRenderer{defaults: DefaultRayTracingSettings()}
	if !r.selectSettings(&v) || !r.settings.Foliage {
		t.Fatal("no medium profile")
	}
	r.effects.ready = true
	if !r.selectSettings(&v) || !r.effects.ready {
		t.Fatal("lost stable history")
	}
	v.Options.temporalRevision++
	if !r.selectSettings(&v) || r.effects.ready {
		t.Fatal("stale history after camera cut")
	}
	r.stats.Dispatched = true
	r.masks.count = 50
	r.masks.words = []uint32{1}
	v.Options.Lighting.RayTracing.Enabled = false
	if r.selectSettings(&v) || r.stats.Dispatched || r.masks.count != 0 || r.masks.words != nil {
		t.Fatal("stale geometry or dispatch after disable")
	}
	r.forced = true
	if !r.selectSettings(&v) || r.settings != r.defaults {
		t.Fatal("launch override lost")
	}
	v.Options.Lighting.RayTracing = lighting.RayTracing{}
	r.forced = false
	if !r.selectSettings(&v) || r.settings != r.defaults {
		t.Fatal("legacy profile lost defaults")
	}
	if allocs := testing.AllocsPerRun(100, func() { r.selectSettings(&v) }); allocs != 0 {
		t.Fatalf("profile selection allocated %v", allocs)
	}
}

func TestRayViewSelection(t *testing.T) {
	frames := []RenderViewFrame{
		{Enabled: true, View: &RenderView{}},
		{Enabled: true, View: &RenderView{}, Options: RenderViewOptions{Name: "stage-main", Target: &RenderTarget{}}},
		{Enabled: true, View: &RenderView{}},
		{Enabled: true, View: &RenderView{}, Options: RenderViewOptions{UIIsolation: true}},
	}
	if rayPrimaryView(frames) != &frames[1] {
		t.Fatal("missing editor preview")
	}
	frames[1].Enabled = false
	if rayPrimaryView(frames) != &frames[2] {
		t.Fatal("missing last game view")
	}
	frames[0].Destroyed = true
	frames[2].Enabled = false
	if rayPrimaryView(frames) != nil {
		t.Fatal("traced UI or destroyed view")
	}
}

func TestRayProfileRetiresOnlyAfterSlotReuse(t *testing.T) {
	g := new(GPUDevice)
	r := rayRenderer{settings: DefaultRayTracingSettings(), inFlight: 0b101}
	r.accel.cache = make(map[rayMeshKey]*rayBLAS)
	r.selectSettings(&RenderViewFrame{})
	for _, i := range []int{0, 1, 0, 2} {
		if r.accel.cache == nil {
			t.Fatal("freed in-flight scene")
		}
		g.Painter.currentFrame = i
		r.submitted(g)
	}
	if r.accel.cache != nil || r.inFlight != 0 {
		t.Fatal("retained disabled scene")
	}
}

func BenchmarkRaySelectSettings(b *testing.B) {
	v := RenderViewFrame{Enabled: true}
	v.Options.Lighting.RayTracing, _ = lighting.RayTracingPreset("high")
	var r rayRenderer
	b.ReportAllocs()
	for b.Loop() {
		r.selectSettings(&v)
	}
}
