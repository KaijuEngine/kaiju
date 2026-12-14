package rendering

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestVFXLightingSnapshots(t *testing.T) {
	surface := VFXSurface{Optics: matrix.Vec4{2, 0, 0, .4}, Controls: matrix.Vec4{.2, .3}}
	settings := VFXDensity{TargetCoverage: .5, MinPercent: 25}
	lighting := NewVFXLighting(&surface, settings)
	plan, err := vfx.Compile(vfx.NewEffect("Mist", vfx.Layer{
		Name: "Fog", Capacity: 64, Rate: 64, Lifetime: matrix.Vec2{1, 1},
		Appearance: vfx.Appearance{Shape: "smoke", Size: []matrix.Float{1}, Color: []string{"#ffffff"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	p, _ := plan.NewGPUPool(1, 1).Acquire()
	for range 60 {
		p.Step(vfx.Tick, matrix.Vec3{})
	}
	sprites := make([]vfx.Sprite, 64)
	for i := range sprites {
		sprites[i] = testSprite(0, 0, 0)
	}
	near := cameras.NewStandardCameraOrthographic(8, 8, 128, 128, matrix.Vec3{0, 0, 4})
	far := cameras.NewStandardCameraOrthographic(64, 64, 128, 128, matrix.Vec3{0, 0, 4})
	for _, b := range []*SpriteBatch{{Sprites: sprites}, {GPU: p.GPUStream(0)}} {
		b.Surface, b.Lighting = &surface, lighting
		g := NewDrawInstanceGroup(nil, b.Size(), nil)
		g.MaterialInstance = &Material{}
		g.AddInstance(b)
		var a, z DrawInstanceViewState
		capture := func() {
			lighting.SetPercent(100)
			g.captureSprites(&a, near)
			g.captureSprites(&z, far)
		}
		if n := testing.AllocsPerRun(100, capture); n != 0 {
			t.Fatalf("lighting view selection allocated %v times", n)
		}
		if a.visibleCount != 64 || z.visibleCount != 64 || z.litSurface != nil || a.litSurface == nil || a.litSurface.Optics[0] != 10 {
			t.Fatalf("GPU=%v coverage did not independently scale the near view: %d %d %v %v", b.GPU != nil, a.visibleCount, z.visibleCount, a.litSurface, z.litSurface)
		}
		lighting.SetPercent(25)
		g.captureSprites(&z, far)
		if a.litSurface.Optics[0] != 10 || z.litSurface == nil || z.litSurface.Optics[0] != 14 || surface.Optics[0] != 2 {
			t.Fatal("capture changed a different view or the registered material")
		}
		draws := &ShaderDraw{instanceGroups: []DrawInstanceGroup{g}}
		if b.GPU == nil {
			copy := &SpriteBatch{Surface: &surface, Lighting: NewVFXLighting(&surface, settings)}
			var d Drawings
			draw := Drawing{Material: g.MaterialInstance, ShaderData: copy}
			if d.matchGroup(draws, &draw) != -1 {
				t.Fatal("independently budgeted pools merged")
			}
			copy.Lighting = lighting
			if d.matchGroup(draws, &draw) != 0 {
				t.Fatal("same layer stopped batching across leases")
			}
		}
	}
}

func TestVFXLightingTiers(t *testing.T) {
	lit := &VFXSurface{Optics: matrix.Vec4{1, 1, 2, .6}}
	budget := VFXDensity{MinPercent: 30}
	l := NewVFXLighting(lit, budget)
	b := SpriteBatch{Surface: lit, Lighting: l}
	for _, tc := range []struct{ request, want int }{{100, 100}, {76, 100}, {75, 75}, {51, 75}, {50, 50}, {25, 50}} {
		l.SetPercent(tc.request)
		if got := b.LightingPercent(); got != tc.want {
			t.Fatalf("request %d yielded %d", tc.request, got)
		}
	}
	if NewVFXLighting(&VFXSurface{}, budget) != nil || NewVFXLighting(lit, VFXDensity{Priority: "critical"}) != nil {
		t.Fatal("unlit or critical layer enrolled for adaptation")
	}
	lit.Controls[3] = 1
	if NewVFXLighting(lit, budget) != nil {
		t.Fatal("overdraw debug enrolled for adaptation")
	}
}
