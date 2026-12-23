package gi29

import (
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
)

// Compare the complete live histories with a fresh evaluation of every
// visibility link after each edit. Stop on the last pose of each trajectory
// and compare both temporal batches to a new graph with no prior history.
func TestMotionReplay(t *testing.T) {
	if os.Getenv("KAIJU_GI29_REFERENCE") != "1" {
		t.Skip("enable exhaustive replay")
	}
	a, err := NewWorld()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewWorld()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"rigid", "deform", "mixed", "broad", "lights", "paint"} {
		var links, baseline int
		var worst scalar
		var previous []gi.Sample
		var stop score
		for i := 0; i < 26; i++ {
			j := min(i, 23)
			var p Pose
			if name == "paint" {
				p = Start()
				if j%2 == 1 {
					p.Flags |= Paint
				}
			} else {
				p = Benchmark(name, 5*j+1)
			}
			v, dirty, err := a.Step(p)
			if err != nil {
				t.Fatal(err)
			}
			control := p
			control.Flags |= Rebuild
			full, _, err := b.Step(control)
			if err != nil {
				t.Fatal(err)
			}
			links += a.Solver.Repaired()
			baseline += b.Solver.Repaired()
			if !slices.Equal(v, full) {
				for k, site := range v {
					if site != full[k] {
						t.Fatalf("%s step %d mismatch site=%d live=%v refresh=%v", name, i, k, site, full[k])
					}
				}
			}
			if i > 0 && i < 24 && (!dirty || slices.Equal(v, previous)) {
				t.Fatalf("%s step %d stale result", name, i)
			}
			if i == 25 && (dirty || !slices.Equal(v, previous)) {
				t.Fatal("unstable stop", name)
			}
			previous = append(previous[:0], v...)
			if i >= 23 {
				cold, err := gi.NewDynamic(a.Triangles, a.Fixed, N, Directions, true)
				if err != nil {
					t.Fatal(err)
				}
				for range 2 {
					if _, _, err = cold.Update(a.Triangles, a.Lights, 3); err != nil {
						t.Fatal(err)
					}
				}
				var delta score
				for k, fresh := range cold.Filtered() {
					delta.add(fresh.Indirect, v[k].Indirect)
				}
				if i == 23 {
					stop = delta
				} else {
					worst = max(worst, delta.errorRatio())
				}
			}
		}
		t.Logf("%s repaired=%d refresh=%d first_vs_settled=%.7f second_vs_fresh=%.7f", name, links, baseline, stop.errorRatio(), worst)
		if !(worst <= 1e-4) || !(stop.ref > matrix.FloatEpsilon) {
			t.Fatalf("%s stop mismatch or no signal", name)
		}
	}
}
