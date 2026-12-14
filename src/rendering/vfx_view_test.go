package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestVFXGPUGroupIsolation(t *testing.T) {
	var d Drawings
	mat, mesh := &Material{}, &Mesh{}
	cpu := &SpriteBatch{}
	gpu := &SpriteBatch{GPU: &vfx.GPUStream{}}
	var sd ShaderDraw
	for _, b := range []*SpriteBatch{gpu, cpu} {
		group := NewDrawInstanceGroup(mesh, b.Size(), nil)
		group.MaterialInstance = mat
		group.AddInstance(b)
		sd.instanceGroups = append(sd.instanceGroups, group)
	}
	draw := Drawing{Material: mat, Mesh: mesh, ShaderData: gpu}
	if i := d.matchGroup(&sd, &draw); i != -1 {
		t.Fatal("merged two GPU streams")
	}
	draw.ShaderData = cpu
	if i := d.matchGroup(&sd, &draw); i != 1 {
		t.Fatal("CPU stream did not join its own group")
	}
	sd.instanceGroups[0].destroyed = true
	draw.ShaderData = gpu
	if i := d.matchGroup(&sd, &draw); i != 0 {
		t.Fatal("failed to recycle retired GPU group")
	}
}

func TestVFXGPUViewCapture(t *testing.T) {
	l := vfx.Sparks("Million")
	l.Lifetime = matrix.Vec2{1, 1}
	l.Capacity, l.Rate = 1_000_000, 1_000_000
	l.Emission = vfx.Emission{}
	p, err := vfx.Compile(vfx.NewEffect("Capture", l))
	if err != nil {
		t.Fatal(err)
	}
	h, _ := p.NewGPUPool(1, 1).Acquire()
	b := &SpriteBatch{GPU: h.GPUStream(0)}
	g := NewDrawInstanceGroup(nil, b.Size(), nil)
	g.MaterialInstance = &Material{}
	g.AddInstance(b)
	a, z := newRenderViewFrame(newRenderView(RenderViewOptions{}, 1)), newRenderViewFrame(newRenderView(RenderViewOptions{}, 2))
	for range 60 {
		h.Step(vfx.Tick, matrix.Vec3Zero())
	}
	g.CaptureDataForView(LightsForRender{}, a)
	s := g.viewStateForView(a.Key())
	if s.visibleCount != 1_000_000 || cap(s.frameData.raw) != 0 || len(s.vfx.words)*4 != 11072 {
		t.Fatal("expected just the 60-tick directory and fixed header")
	}
	h.Restart()
	h.Step(vfx.Tick, matrix.Vec3One())
	g.CaptureDataForView(LightsForRender{}, z)
	other := g.viewStateForView(z.Key())
	if s.vfx.words[0] != 1_000_000 || other.vfx.words[0] != 16666 || other.vfx == s.vfx {
		t.Fatal("view reused another snapshot")
	}
	if n := testing.AllocsPerRun(100, func() {
		h.Step(vfx.Tick, matrix.Vec3Zero())
		g.CaptureDataForView(LightsForRender{}, a)
	}); n != 0 {
		t.Fatalf("%g allocations capturing GPU layer", n)
	}
	b.Deactivate()
	g.CaptureDataForView(LightsForRender{}, a)
	if s.visibleCount != 0 || other.visibleCount == 0 {
		t.Fatal("hidden stream leaked across views")
	}
	b.Destroy()
	g.CaptureDataForView(LightsForRender{}, z)
	g.CaptureDataForView(LightsForRender{}, a)
	var ld GPULogicalDevice
	g.retireEmptyStatic(ld.destroyGroupViewState)
	if !g.destroyed || len(g.viewStates) != 0 || s.vfx != nil || other.vfx != nil {
		t.Fatal("retained retired GPU view")
	}
}
