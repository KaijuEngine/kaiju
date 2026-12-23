package meshgi

import (
	"runtime"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

type streamProbe struct {
	rgb     vec
	covered bool
}

// TestResponseStream measures a single resident operator with explicit
// retirement before loading a different scene. Recreate each edited solver
// from scratch against the same refit to isolate stale derived transport.
// The file cache is warm. "cold" means no live scene or solver.
//
// STREAM,solver,phase,gc_ms,scene_ms,solve_ms,triangles,scene_bytes,
// scene_alloc,retained_bytes,solve_alloc,heap_before,heap_after,heap_upper,
// fresh,post_n,post_mallocs,post_alloc,covered,energy,max_diff
//
// All memory columns except post_mallocs are bytes. Heap upper is the
// absolute process Go heap at phase entry plus all Go allocations through
// solve completion, an upper bound including garbage, test harness, geometry
// and overlap with the old operator on edits. It excludes nonheap memory,
// stacks and GPU buffers. GC is a separate forced collection to stabilize
// baselines and collect evicted scenes. Post counters cover post_n moving
// updates after the cold solve, not calibration, logging, lookup or GC.
func TestResponseStream(t *testing.T) {
	modes, _, _, _, cfg := experiment27(t)
	for _, name := range modes {
		var w *Scene
		var op Operator27
		var c Camera
		var l Light
		var screen Screen
		var cold, edit, blocked []streamProbe
		for _, phase := range []string{"cold", "pleats", "edit", "fresh_edit", "screen", "fresh_screen", "reload"} {
			var compare []streamProbe
			switch phase {
			case "cold", "pleats", "reload":
				op, w, screen = nil, nil, Screen{}
				if phase == "reload" {
					compare = cold
				}
			case "fresh_edit":
				op = nil
				compare = edit
			case "fresh_screen":
				op = nil
				compare = blocked
			}
			start := time.Now()
			runtime.GC()
			gc := time.Since(start)
			var before, loaded, after runtime.MemStats
			runtime.ReadMemStats(&before)
			start = time.Now()
			switch phase {
			case "cold", "reload":
				var err error
				w, c, l, _, err = Demo(benchmarkGallery())
				if err != nil {
					t.Fatal(err)
				}
			case "pleats":
				var seed heldView
				w, seed, _ = pleatedScene(t)
				c, l = seed.c, seed.l
			case "edit":
				x := matrix.Mat4Identity()
				x.Translate(vec{0, 0, .47})
				if err := w.SetTransform(len(w.Instances)-1, x); err != nil {
					t.Fatal(err)
				}
			case "screen":
				screen = Screen{Axis: 2, Plane: 1.5, X: .25, Width: 3, Low: .4, High: 3.6}
			}
			sceneTime := time.Since(start)
			runtime.ReadMemStats(&loaded)
			sceneAlloc := loaded.TotalAlloc - before.TotalAlloc
			if phase == "edit" {
				for _, h := range responseHits(w, c) {
					if h.Instance >= 0 {
						if _, ok := op.Lookup(h); ok {
							t.Fatalf("%s stale revision", name)
						}
					}
				}
				// Exclude probes from solve accounting but retain them in
				// the conservative upper bound on phase allocations.
				runtime.ReadMemStats(&loaded)
			}
			start = time.Now()
			if op == nil {
				op = NewOperator27(name, w, cfg)
			}
			st := op.Update(c, l, screen)
			elapsed := time.Since(start)
			runtime.ReadMemStats(&after)
			if st.Rebuilt == 0 || st.Bytes <= 0 || st.Fresh == 0 {
				t.Fatalf("%s %s missing operator build %+v", name, phase, st)
			}
			var probes []streamProbe
			var maxDiff, energy scalar
			var covered int
			for _, h := range responseHits(w, c) {
				if h.Instance < 0 {
					continue
				}
				v, miss := probe27(t, op, h)
				p := streamProbe{v, miss == 0}
				if compare != nil {
					i := len(probes)
					if i >= len(compare) || compare[i].covered != p.covered {
						t.Fatalf("%s %s coverage changed at %d", name, phase, i)
					}
					for _, d := range compare[i].rgb.Subtract(v) {
						maxDiff = max(maxDiff, matrix.Abs(d))
					}
				}
				probes = append(probes, p)
				covered += 1 - miss
				energy += luminance(v)
			}
			if !(energy > 0) || compare != nil && (len(probes) != len(compare) || maxDiff > 1e-5) {
				t.Fatalf("%s %s invalid response energy=%g diff=%g hits=%d expected=%d", name, phase, energy, maxDiff, len(probes), len(compare))
			}
			var postN int
			var mallocs, postBytes uint64
			switch phase {
			case "cold":
				cold = probes
				postN = 16
				var start, end runtime.MemStats
				runtime.ReadMemStats(&start)
				for i := range postN {
					camera, lamp := moved27(c, l, "relight", i)
					op.Update(camera, lamp, screen)
				}
				runtime.ReadMemStats(&end)
				mallocs, postBytes = end.Mallocs-start.Mallocs, end.TotalAlloc-start.TotalAlloc
			case "edit":
				edit = probes
			case "screen":
				blocked = probes
			}
			t.Logf("STREAM,%s,%s,%.7f,%.7f,%.7f,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%.9g,%.9g",
				name, phase, ms(gc), ms(sceneTime), ms(elapsed), w.Triangles, w.Bytes, sceneAlloc, st.Bytes, after.TotalAlloc-loaded.TotalAlloc,
				before.HeapAlloc, after.HeapAlloc, before.HeapAlloc+after.TotalAlloc-before.TotalAlloc, st.Fresh, postN, mallocs, postBytes, covered, energy, maxDiff)
			runtime.KeepAlive(op)
		}
	}
}
