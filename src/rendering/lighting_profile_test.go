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
	p := lighting.Default().Default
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
