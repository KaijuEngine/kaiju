package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/vfx"
)

func TestVFXResolutionSelection(t *testing.T) {
	ext := vk.Extent2D{Width: 1279, Height: 721}
	screen := matrix.Float(ext.Width * ext.Height)
	for _, tc := range []struct {
		area matrix.Float
		want int
	}{
		{0, 1}, {screen - 1, 1}, {screen, 2}, {screen*8 - 1, 2}, {screen * 8, 4},
	} {
		if got := adaptiveVFXDivisor(tc.area, ext); got != tc.want {
			t.Fatalf("area %v: divisor %d, want %d", tc.area, got, tc.want)
		}
	}

	var reduction vfxReduction
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 1))
	groups := make([]DrawInstanceGroup, 2)
	for i, mode := range []VFXResolution{VFXQuarter, VFXHalf} {
		batch := &SpriteBatch{Sprites: []vfx.Sprite{testSprite(0, 0, -1)}, Resolution: mode}
		g := NewDrawInstanceGroup(nil, batch.Size(), nil)
		g.MaterialInstance = &Material{}
		g.AddInstance(batch)
		g.CaptureDataForView(LightsForRender{}, view)
		groups[i] = g
	}
	draws := []ShaderDraw{{instanceGroups: groups}}
	reduction.prepare(draws, view, ext, false)
	if got := reduction.extent(ext); got.Width != 640 || got.Height != 361 {
		t.Fatalf("mixed budgets should honor the finest resolution, got %v", got)
	}
	groups[1].viewStates[view.Key()].visibleCount = 0
	reduction.prepare(draws, view, ext, false)
	if got := reduction.extent(ext); got.Width != 320 || got.Height != 181 {
		t.Fatalf("hidden sprites changed the requested resolution, got %v", got)
	}
}

func TestVFXAdaptiveCoverage(t *testing.T) {
	const count = 128
	plan, err := vfx.Compile(vfx.NewEffect("Smoke", vfx.Layer{
		Name: "Cloud", Capacity: count, Lifetime: matrix.Vec2{1, 1},
		Emission:   vfx.Emission{Bursts: []vfx.Burst{{Count: count}}},
		Appearance: vfx.Appearance{Shape: "smoke", Size: []matrix.Float{1}, Color: []string{"#808080"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	p, _ := plan.NewGPUPool(1, 1).Acquire()
	p.Step(vfx.Tick, matrix.Vec3{0, 0, -2})
	batch := &SpriteBatch{Sprites: make([]vfx.Sprite, count)}
	for i := range batch.Sprites {
		batch.Sprites[i] = testSprite(0, 0, -2)
	}
	camera := geometryProjection{pixelScale: 100, forward: matrix.Vec3{0, 0, -1}}
	for _, b := range []*SpriteBatch{batch, {GPU: p.GPUStream(0)}} {
		g := NewDrawInstanceGroup(nil, b.Size(), nil)
		g.MaterialInstance = &Material{}
		g.AddInstance(b)
		state := g.viewStateForView(nil)
		g.captureSprites(state, nil)
		var area matrix.Float
		if allocations := testing.AllocsPerRun(100, func() {
			area = estimatedVFXArea(camera, state)
		}); allocations != 0 {
			t.Fatalf("coverage estimate allocated %v times", allocations)
		}
		if area != 50*50*count {
			t.Fatalf("GPU=%v: projected area %v", b.GPU != nil, area)
		}
	}
}

func TestVFXReducedLayerEligibility(t *testing.T) {
	for _, tc := range []struct {
		shape, blend string
		want         bool
	}{
		{"smoke", "", true}, {"smoke", "additive", false}, {"flame", "weighted", true},
		{"glow", "weighted", true}, {"spark", "weighted", false}, {"orb", "", false},
	} {
		plan, err := vfx.Compile(vfx.NewEffect("Test", vfx.Layer{
			Name: "Layer", Capacity: 1, Lifetime: matrix.Vec2{1, 1}, Rate: 1,
			Appearance: vfx.Appearance{Shape: tc.shape, Blend: tc.blend, Size: []matrix.Float{1}, Color: []string{"#808080"}},
		}))
		if err != nil {
			t.Fatal(err)
		}
		if plan.CanReduceResolution(0) != tc.want {
			t.Fatalf("unexpected resolution eligibility for %+v", tc)
		}
	}
}
