package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// A single clipping plane at x = camera.
type vfxCullCamera matrix.Float

func (c vfxCullCamera) Frustum() geometry.Frustum {
	var f geometry.Frustum
	f.Planes[0] = geometry.Plane{Normal: matrix.Vec3{1, 0, 0}, Dot: -matrix.Float(c)}
	return f
}

func vfxCullGroup(t testing.TB, l vfx.Layer) (vfx.Player, *DrawInstanceGroup) {
	t.Helper()
	p, err := vfx.Compile(vfx.NewEffect("Culling", l))
	if err != nil {
		t.Fatal(err)
	}
	h, _ := p.NewGPUPool(1, 1).Acquire()
	b := &SpriteBatch{GPU: h.GPUStream(0)}
	group := NewDrawInstanceGroup(nil, b.Size(), nil)
	group.MaterialInstance = &Material{}
	group.AddInstance(b)
	return h, &group
}

func TestVFXCullReentry(t *testing.T) {
	for _, lifetime := range []matrix.Vec2{{.1, .1}, {.05, .1}} {
		h, g := vfxCullGroup(t, vfx.Layer{
			Name: "Moving emitter", Capacity: 128, Rate: 120, Lifetime: lifetime,
			Appearance: vfx.Appearance{Shape: "glow", Color: []string{"#ffffff"}, Size: []matrix.Float{1}},
		})
		var state DrawInstanceViewState
		away, here := vfxCullCamera(10), vfxCullCamera(-10)
		for i := range 8 {
			h.Step(vfx.Tick, matrix.Vec3{matrix.Float(i), 0, 0})
			g.captureGPUStream(&state, away)
		}
		if state.visibleCount != 0 || state.vfx != nil || h.Live(0) == 0 {
			t.Fatal("sleep should skip GPU allocation and keep the host birth ring advancing")
		}
		g.captureGPUStream(&state, here)
		if state.visibleCount != h.Live(0) {
			t.Fatal("camera re-entry missed births")
		}
		want := packVFX(make([]uint32, vfxInputWords(h.GPUStream(0))), h.GPUStream(0), nil)
		for i, got := range state.vfx.words[vfxLayerWords:] {
			if got != want[vfxLayerWords+i] {
				t.Fatal("wrapped history was stale after camera re-entry")
			}
		}
		// The visible birth moves into the older portion of the split
		// ring while its emitter returns to the hidden side of the plane.
		h.Step(vfx.Tick, matrix.Vec3{15, 0, 0})
		for range 3 {
			h.Step(vfx.Tick, matrix.Vec3{})
		}
		g.captureGPUStream(&state, away)
		if state.visibleCount == 0 {
			t.Fatal("old visible births disappeared when their emitter moved")
		}
		for range 4 {
			h.Step(vfx.Tick, matrix.Vec3{})
		}
		g.captureGPUStream(&state, away)
		if state.visibleCount != 0 || h.Live(0) == 0 {
			t.Fatal("expired births kept a hidden layer awake")
		}
		if n := testing.AllocsPerRun(100, func() {
			g.captureGPUStream(&state, here)
			g.captureGPUStream(&state, away)
		}); n != 0 {
			t.Fatalf("sleep and re-entry allocated %g times", n)
		}
	}
}

func TestVFXCullBounds(t *testing.T) {
	h, g := vfxCullGroup(t, vfx.Layer{
		Name: "Bounds", Capacity: 100, Lifetime: matrix.Vec2{.6, 1}, Radius: 1,
		Velocity: matrix.Vec3{4, 0, 0}, Spread: matrix.Vec3{2, 0, 0}, Acceleration: matrix.Vec3{8, 0, 0},
		Emission:   vfx.Emission{Bursts: []vfx.Burst{{Count: 100}}},
		Appearance: vfx.Appearance{Shape: "glow", Color: []string{"#ffffff"}, Size: []matrix.Float{.1, 2, .1}},
	})
	h.Step(vfx.Tick, matrix.Vec3{})
	for range 30 {
		h.Step(vfx.Tick, matrix.Vec3{-50, 0, 0})
	}
	var state DrawInstanceViewState
	// At half a second: center 3, plus spread 1, spawn radius 1 and
	// maximum style half-diagonal sqrt(2). Empty ticks still count.
	g.captureGPUStream(&state, vfxCullCamera(6.4))
	if state.visibleCount != 100 {
		t.Fatal("clipped a potentially visible cohort")
	}
	g.captureGPUStream(&state, vfxCullCamera(6.5))
	if state.visibleCount != 0 {
		t.Fatal("analytical cohort entirely beyond the plane should sleep")
	}
	// A new size override must take effect even without another birth.
	p := h.GPUStream(0).Plan
	p.Curve[255].Width = 5
	g.captureGPUStream(&state, vfxCullCamera(6.5))
	if state.visibleCount != 100 {
		t.Fatal("missed an updated style")
	}
	p.Analytical = false
	g.captureGPUStream(&state, vfxCullCamera(100))
	if state.visibleCount != 100 {
		t.Fatal("analytical bounds applied to stateful simulation")
	}
	p.Analytical = true
	planes := vfxCullCamera(100).Frustum()
	var bounds vfxCullBounds
	p.RibbonSegments = 4
	if bounds.outside(h.GPUStream(0), planes.Planes[:]) {
		t.Fatal("applied sprite bounds to a ribbon")
	}
	p.RibbonSegments, p.Event = 0, true
	if bounds.outside(h.GPUStream(0), planes.Planes[:]) {
		t.Fatal("applied sprite bounds to an event receiver")
	}
}

func TestVFXCullPool(t *testing.T) {
	players, b := vfxTestPool(t, 80, false)
	for i := range players {
		players[i].Step(vfx.Tick, matrix.Vec3{matrix.Float(i * 10), 0, 0})
	}
	var state DrawInstanceViewState
	if n := b.capturePool(&state, vfxCullCamera(999)); n != 0 || state.vfx != nil {
		t.Fatal("fully culled pool allocated a view")
	}
	if n := b.capturePool(&state, vfxCullCamera(395)); n != 40*20 || state.vfx.batch.y != 40 {
		t.Fatalf("incorrectly culled pooled candidates %d", n)
	}
	first := (*vfxLease)(unsafe.Pointer(&state.vfx.words[vfxLayerWords]))
	if first.stateBase != 40*256 {
		t.Fatal("compacted views must preserve lease indices")
	}
	if n := b.capturePool(&state, vfxCullCamera(-1)); n != 80*20 || state.vfx.batch.y != 80 {
		t.Fatal("missed pooled births on re-entry")
	}
	if n := testing.AllocsPerRun(100, func() { b.capturePool(&state, vfxCullCamera(395)) }); n != 0 {
		t.Fatalf("pooled culling allocated %g times", n)
	}
}

// CPU capture only. Neither path walks the million live particles.
func BenchmarkVFXCullMillion(b *testing.B) {
	h, g := vfxCullGroup(b, vfx.Layer{
		Name: "Field", Capacity: 1_000_000, Rate: 1_000_000, Lifetime: matrix.Vec2{1, 1},
		Radius: 1.3, Emission: vfx.Emission{Shape: "ball"}, Spread: matrix.Vec3{.13, .13, .13},
		Appearance: vfx.Appearance{Shape: "spark", Color: []string{"#ffffff"}, Size: []matrix.Float{.006}},
	})
	for range 120 {
		h.Step(vfx.Tick, matrix.Vec3{})
	}
	for _, mode := range []string{"visible", "sleeping"} {
		b.Run(mode, func(b *testing.B) {
			cam := cameras.NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3{0, 0, 4})
			at, want := matrix.Vec3{}, 1_000_000
			if mode == "sleeping" {
				at[0], want = 100, 0
			}
			cam.SetPositionAndLookAt(at.Add(matrix.Vec3{0, 0, 4}), at)
			var state DrawInstanceViewState
			g.captureGPUStream(&state, cam)
			if state.visibleCount != want {
				b.Fatalf("expected %d candidates, got %d", want, state.visibleCount)
			}
			b.ReportAllocs()
			for b.Loop() {
				g.captureGPUStream(&state, cam)
			}
		})
	}
}
