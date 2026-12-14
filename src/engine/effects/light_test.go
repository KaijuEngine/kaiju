package effects

import (
	"testing"

	"kaijuengine.com/engine/lighting"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func TestLightAndStripBindingLifecycle(t *testing.T) {
	beam := vfx.Beam("Beam")
	beam.Appearance.Coil, beam.Appearance.Turns = .25, 4
	plan, err := vfx.Compile(vfx.NewEffect("Cast", vfx.Light("Light"), beam, vfx.Ribbon("Trail")))
	if err != nil {
		t.Fatal(err)
	}
	pool := reserveBindings(plan, 2, 0)
	scene := lighting.NewLightingInformation(rendering.MaxLocalLights)
	pool.reserveLights(&scene.Lights, new(rendering.GPUDevice), []int{0})
	pos := matrix.Vec3{1, 0, 0}
	aim := matrix.Vec3{4, 2, -1}
	active := func() bool { return scene.Lights.UpdateCache(pos)[0].IsValid() }
	if active() {
		t.Fatal("idle slot still lit")
	}
	vfxLightOffset := vfx.Light("Light").Offset
	var stale Playback
	run := func() {
		b, ok := pool.Acquire()
		if !ok {
			t.Fatal("acquire")
		}
		b.Step(.25, pos)
		if !active() || !b.SetTarget(aim) {
			t.Fatal("light or target not bound")
		}
		slot := &pool.slots[b.player.Index()]
		if want := pos.Add(vfxLightOffset); slot.lights[0].entry.Transform.WorldPosition() != want {
			t.Fatal("light transform")
		}
		quads := slot.batches[1].Sprites
		if len(quads) != 64 {
			t.Fatal("missing helix")
		}
		n, _ := b.LayerStats(1)
		if n != 1 {
			t.Fatal("render segments counted as births")
		}
		last := quads[len(quads)-1]
		if last.Position.Add(last.Velocity.Scale(.5)).Subtract(aim).Length() > .0001 {
			t.Fatal("target ignored while paused")
		}
		b.SetLayerVisible(0, false)
		if active() {
			t.Fatal("muted light still registered")
		}
		b.SetVisible(true)
		stale.Close()
		stale.SetVisible(false)
		if !active() || stale.SetTarget(pos) {
			t.Fatal("stale binding mutated")
		}
		b.Restart()
		if active() {
			t.Fatal("restart retained light")
		}
		b.Step(vfx.Tick, pos)
		stale = b
		b.Close()
		if active() {
			t.Fatal("released light still registered")
		}
	}
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatalf("%g allocations in warmed light and beam binding", n)
	}
	b, _ := pool.Acquire()
	b.Step(.1, pos)
	pool.Close()
	if active() {
		t.Fatal("pool teardown leaked light")
	}
}
