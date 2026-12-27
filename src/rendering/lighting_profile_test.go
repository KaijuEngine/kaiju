package rendering

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func TestLightingRuntimeBudget(t *testing.T) {
	m := NewRenderViewManager()
	m.SetShadowCapacity(2)
	p, _ := lighting.Preset("performance")
	v, _ := m.Default()
	if err := v.SetLighting(p); err != nil {
		t.Fatal(err)
	}
	ultra, _ := lighting.Preset("ultra")
	if v.SetLighting(ultra) == nil || v.Lighting() != p {
		t.Fatal("accepted an unavailable shadow map")
	}
	if _, err := m.Create(RenderViewOptions{Name: "probe", Lighting: ultra}); err == nil {
		t.Fatal("missing budget check")
	}
	if _, err := m.ReplaceDefault(RenderViewOptions{}); err != nil || v.Lighting() != p || !v.options.incrementalShadows {
		t.Fatal("camera replacement lost profile", err)
	}
	if _, err := m.ReplaceDefault(RenderViewOptions{Lighting: ultra}); err == nil {
		t.Fatal("replacement exceeds capacity")
	}
}

func TestLightingFilterPreviewAndBudget(t *testing.T) {
	m := NewRenderViewManager()
	v, _ := m.Default()
	p := lighting.Default().Default
	if err := v.SetLighting(p); err != nil {
		t.Fatal(err)
	}
	shadow, temporal := v.geometry.shadowRevision, v.options.temporalRevision
	p.GITargetFPS = 90
	if err := v.SetLighting(p); err != nil {
		t.Fatal(err)
	}
	if v.Lighting() != p || shadow != v.geometry.shadowRevision || temporal != v.options.temporalRevision {
		t.Fatal("editor budget lost or invalidated world histories")
	}
	next := p
	next.MaxAnisotropy = 4
	var preview LightingPreview
	if err := preview.Apply(v, next); err != nil || v.Lighting() != next {
		t.Fatal("could not preview material filtering", err)
	}
	preview.Reset(v)
	if v.Lighting() != p {
		t.Fatal("original filtering lost after preview")
	}
}

func TestLightingCloseShadowCoverage(t *testing.T) {
	cam := cameras.NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3Zero())
	cam.SetFarPlane(2000)
	var c shadowCamera
	p := lighting.Default().Default
	if p.MemoryMiB != 96 {
		t.Fatalf("default shadow depth budget = %d MiB, want 96", p.MemoryMiB)
	}
	c.configure(cam, p, MaxCascades)
	if c.count != 3 || c.splits[0] != cam.NearPlane()+10 || c.splits[1] != 44 || c.splits[2] != 320 {
		t.Fatalf("default shadow coverage = %v", c.splits)
	}
	ultra, _ := lighting.Preset("ultra")
	c.configure(cam, ultra, MaxCascades)
	if c.splits[0] != cam.NearPlane()+10 || c.splits[1] != 128 || c.splits[2] != 1024 {
		t.Fatalf("ultra shadow coverage = %v", c.splits)
	}
	// Existing saved two-map profiles keep their original split.
	p.MemoryMiB = 64
	c.configure(cam, p, MaxCascades)
	if c.count != 2 || c.splits[0] != 44 || c.splits[1] != 320 {
		t.Fatalf("two-map shadow coverage = %v", c.splits)
	}
}

func TestLightingCloseShadowClipPlanes(t *testing.T) {
	p := lighting.Default().Default
	var c shadowCamera
	cam := cameras.NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3Zero())
	cam.SetNearPlane(12)
	cam.SetFarPlane(500)
	c.configure(cam, p, MaxCascades)
	if c.splits[0] != 22 {
		t.Fatalf("large near clip = %v", c.splits)
	}
	cam.SetFarPlane(27)
	c.configure(cam, p, MaxCascades)
	if c.splits[0] != 16 || c.splits[1] != 24 || c.splits[2] != 27 {
		t.Fatalf("short frustum = %v", c.splits)
	}
	ortho := cameras.NewStandardCameraOrthographic(1280, 720, 1280, 720, matrix.Vec3Zero())
	ortho.SetFarPlane(500)
	c.configure(ortho, p, MaxCascades)
	if c.splits[0] != ortho.NearPlane()+(44-ortho.NearPlane())/3 {
		t.Fatalf("orthographic shadow coverage = %v", c.splits)
	}
}

func TestLightingSplitOverlapAndBudgets(t *testing.T) {
	cam := cameras.NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3Zero())
	cam.SetFarPlane(500)
	before := cam.CSMCascadeDistances()
	p := lighting.Default().Default
	p.Near, p.Distance, p.Blend = 60, 320, .125
	var c shadowCamera
	for n := 1; n <= 3; n++ {
		p.MemoryMiB = n * 32
		c.configure(cam, p, 3)
		if c.count != n || c.splits[n-1] != 320 || n > 1 && c.splits[n-2] != 60 {
			t.Fatal(c)
		}
		for i := 1; i < n; i++ {
			start := receiverNear(c.splits, cam.NearPlane(), i)
			if start >= c.splits[i-1] || start < cam.NearPlane() {
				t.Fatal(start)
			}
		}
	}
	if cam.CSMCascadeDistances() != before {
		t.Fatal("modified source camera")
	}
	p.Enabled = false
	if c.configure(cam, p, 3).NumCSMCascades() != 0 {
		t.Fatal("disabled profile emitted shadow work")
	}
}
func TestLightingCacheBudgetNeverDelaysInvalidation(t *testing.T) {
	k := staticShadowKey{view: &RenderView{}, matrix: matrix.Mat4Identity()}
	entry := staticShadowEntry{key: k, debt: 1024, fullCut: true, frame: 1}
	next := k
	next.evictions++
	if !entry.deferRefinement(next, 2, 128, true) {
		t.Fatal("no deferred quality update")
	}
	for _, change := range []func(*staticShadowKey){
		func(k *staticShadowKey) { k.revision++ }, func(k *staticShadowKey) { k.boundsRevision++ }, func(k *staticShadowKey) { k.matrix[0] = .1 }, func(k *staticShadowKey) { k.projection.eye[0] = 80 }, func(k *staticShadowKey) { k.instances.AddUint64(11) },
	} {
		copy := next
		change(&copy)
		if entry.deferRefinement(copy, 3, 128, true) {
			t.Fatal("delayed invalidation")
		}
	}
	if entry.deferRefinement(next, 3, 1024, true) {
		t.Fatal("debt not repaid")
	}
}
