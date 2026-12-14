package vfx

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestTimelineCheckpoint(t *testing.T) {
	for _, id := range []string{"campfire", "silver-rain", "helix-conduit", "arcane-charge", "solar-wind"} {
		t.Run(id, func(t *testing.T) {
			plan, err := CompilePreset(id)
			if err != nil {
				t.Fatal(err)
			}
			pool := plan.NewGPUPool(1, 16384)
			h, _ := pool.Acquire()
			step := func(i int) { h.Step(Tick, matrix.Vec3{matrix.Float(i) * .01, 0, 0}) }
			for i := range 38 {
				step(i)
			}
			var state Checkpoint
			if !h.CaptureCheckpoint(&state) {
				t.Fatal("no checkpoint")
			}
			for i := 38; i < 82; i++ {
				step(i)
			}
			sprites := make([][]Sprite, plan.Layers())
			history := make([][]GPUTick, plan.Layers())
			for i := range plan.Layers() {
				sprites[i] = slices.Clone(h.RenderSprites(i))
				if g := h.GPUStream(i); g != nil {
					a, b := g.History()
					history[i] = slices.Concat(a, b)
				}
			}
			for range 2 {
				if !h.RestoreCheckpoint(&state) {
					t.Fatal("failed restore")
				}
				for i := 38; i < 82; i++ {
					step(i)
				}
				for i := range plan.Layers() {
					if !slices.Equal(sprites[i], h.RenderSprites(i)) {
						t.Fatalf("changed layer %s", plan.LayerName(i))
					}
					if g := h.GPUStream(i); g != nil {
						a, b := g.History()
						if !slices.Equal(history[i], slices.Concat(a, b)) {
							t.Fatal("changed GPU history")
						}
					}
				}
			}
			if n := testing.AllocsPerRun(8, func() { h.CaptureCheckpoint(&state); h.RestoreCheckpoint(&state) }); n != 0 {
				t.Fatalf("reusing checkpoint allocated %v", n)
			}
			h.Release()
			next, _ := pool.Acquire()
			if next.RestoreCheckpoint(&state) {
				t.Fatal("expired checkpoint accepted")
			}
		})
	}
}
