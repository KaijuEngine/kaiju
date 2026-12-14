package integration_testing

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestVFXCometTrail(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "docs", "examples", "vfx", "comet-trail.vfx"))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := vfx.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	pool := plan.NewPool(1)
	if n := testing.AllocsPerRun(10, func() {
		h, _ := pool.AcquireSeeded(17)
		for tick := range 240 {
			pose := matrix.Mat4Identity()
			pose.Rotate(matrix.Vec3{0, 0, matrix.Float(tick)})
			h.StepTransform(vfx.Tick, pose)
		}
		for layer := range plan.Layers() {
			if len(h.RenderSprites(layer)) == 0 || h.Dropped(layer) != 0 {
				t.Fatalf("unexpected comet population for %s", plan.LayerName(layer))
			}
		}
		h.Release()
	}); n != 0 {
		t.Fatalf("%g allocations replaying the moving source", n)
	}
}

func TestVFXAllocationGate(t *testing.T) {
	before := runtime.MemStats{Mallocs: 10, TotalAlloc: 160, NumGC: 1}
	requireZeroAllocations(&before, &before)
	for _, field := range []string{"malloc", "byte", "gc"} {
		t.Run(field, func(t *testing.T) {
			after := before
			switch field {
			case "malloc":
				after.Mallocs++
			case "byte":
				after.TotalAlloc++
			case "gc":
				after.NumGC++
			}
			defer func() {
				if recover() == nil {
					t.Fatal("missed heap activity in measured interval")
				}
			}()
			requireZeroAllocations(&before, &after)
		})
	}
}
