package vfx

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestGPUCollisionSelection(t *testing.T) {
	l := Sparks("Floor")
	l.Lifetime = matrix.Vec2{.3, .6}
	check := func(expect bool, threshold int, layers ...Layer) *Plan {
		t.Helper()
		p, err := Compile(NewEffect("Collision", layers...))
		if err != nil {
			t.Fatal(err)
		}
		for i, req := range p.GPULayers(1, threshold) {
			if !expect || req.Collision != l.Collision || req.Analytical || req.Batched || !req.Procedural || i != 0 {
				t.Fatalf("unexpected GPU layer %d %+v", i, req)
			}
			expect = false
		}
		if expect {
			t.Fatal("missing GPU collision")
		}
		return p
	}
	l.Collision = Collision{Shape: "plane", Response: "bounce", Restitution: .7}
	check(true, 1, l)
	check(false, l.Capacity+1, l)
	l.Collision.Shape = "scene"
	check(false, 1, l)
	l.Collision.Shape = "depth"
	p := check(true, l.Capacity+1, l)
	if !p.UsesSceneCollision() || !p.UsesDepthCollision(0) || p.UsesDepthCollision(1) {
		t.Fatal("missing CPU fallback or depth preview")
	}
	l.Collision.Response = "kill"
	check(false, 1, l)
	l.Collision.Response = "slide"
	hit := Sparks("Hit")
	hit.Events = []Event{{Source: l.Name, On: "collision", Count: 1}}
	check(false, 1, l, hit)
	l.Lifetime = matrix.Vec2{5, 6}
	check(false, 1, l)
}

func TestGPUCollisionReplayAndCPUFallback(t *testing.T) {
	l := Layer{Name: "Drops", Rate: 600, Capacity: 20, Lifetime: matrix.Vec2{.15, .3},
		Velocity: matrix.Vec3{0, -2}, Collision: Collision{Shape: "depth", Response: "slide"},
		Appearance: Appearance{Shape: "glow", Color: []string{"#ffffff"}, Size: []matrix.Float{.1}}}
	p, err := Compile(NewEffect("Contact", l))
	if err != nil {
		t.Fatal(err)
	}
	cpu, _ := p.NewPool(1).Acquire()
	probes := 0
	cpu.SetCollisionQuery(func(a, b matrix.Vec3) (Hit, bool) {
		probes++
		return Hit{Position: a, Normal: matrix.Vec3Up()}, true
	})
	cpu.Step(Tick, matrix.Vec3{})
	cpu.Step(Tick, matrix.Vec3{})
	if probes == 0 || cpu.Sprites(0)[0].Velocity != (matrix.Vec3{}) {
		t.Fatal("CPU depth fallback did not use the custom query")
	}
	gpu, _ := p.NewGPUPool(1, l.Capacity+1).Acquire()
	stream := gpu.GPUStream(0)
	if stream == nil || stream.Plan.Collision != l.Collision {
		t.Fatal("missing collision settings")
	}
	simulate := func() {
		gpu.Restart()
		for range 60 {
			gpu.Step(Tick, matrix.Vec3{})
		}
	}
	if n := testing.AllocsPerRun(100, simulate); n != 0 {
		t.Fatalf("GPU contacts allocated %g times", n)
	}
	if stream.Live != l.Capacity || stream.NextSerial <= uint64(l.Capacity) || gpu.Dropped(0) == 0 {
		t.Fatalf("invalid survivor or retirement count %d, %d", stream.Live, stream.NextSerial)
	}
}
