package meshgi

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestGeometryFirstCavity(t *testing.T) {
	w, rooms := cavity27(t)
	// Use uniform subsampling of each equal-area cavity, covering all faces.
	var sites []Hit
	for _, room := range rooms {
		for i, h := range room {
			if i%9 == 0 {
				sites = append(sites, h)
			}
		}
	}
	for _, quality := range []bool{false, true} {
		st := Stats{}
		g := newGeometryFirst(w, sites, Screen{}, .24, quality, &st).(*geometryFirst)
		if st.Fresh != len(sites)*g.taps || st.Discovery == 0 || g.Bytes() <= size(g.links) || g.Bytes() > 11000000 {
			t.Fatalf("invalid build %+v, %d bytes", st, g.Bytes())
		}
		dst := make([]vec, len(sites))
		for lit := range rooms {
			light := Light{Position: vec{scalar(lit) * 6.04, 1.5, 0}, Power: vec{1, 1, 1}}
			r := Stats{}
			g.Evaluate(light, dst, &r)
			if r.Fresh != 0 || r.Direct != len(g.points) || r.Edges != len(g.links) {
				t.Fatalf("invalid update %+v", r)
			}
			var sum vec
			for i, v := range dst {
				if sites[i].Instance != lit && v != (vec{}) {
					t.Fatalf("light reached a disconnected cavity at %d", i)
				}
				sum.AddAssign(v)
			}
			// First incident bounce, before reflecting by the receiver albedo.
			integral := sum.Scale(108 / scalar(len(sites)/2))
			for k, rho := range rooms[lit][0].Albedo {
				if matrix.Abs(integral[k]/(4*rho)-1) > .08 {
					t.Fatalf("quality %v room %d first-bounce integral %v expected %v", quality, lit, integral, rooms[lit][0].Albedo.Scale(4))
				}
			}
			saved := slices.Clone(dst)
			g.Evaluate(Light{}, dst, &Stats{})
			for _, v := range dst {
				if v != (vec{}) {
					t.Fatal("light remained after blackout")
				}
			}
			g.Evaluate(light, dst, &Stats{})
			if !slices.Equal(dst, saved) {
				t.Fatal("lamp restoration did not restore field")
			}
		}
	}
}

func TestGeometryFirstDivider(t *testing.T) {
	scene, _ := closure27(t)
	wall := wallProbes27(t, scene)
	_, l := pose(0)
	l.Power = vec{1, 1, 1}
	for _, quality := range []bool{false, true} {
		for _, screen := range []Screen{{}, {Axis: 2, Width: 8, Low: -1, High: 4}} {
			g := newGeometryFirst(scene, wall[:], screen, .24, quality, &Stats{})
			dst := make([]vec, len(wall))
			g.Evaluate(l, dst, &Stats{})
			var sum vec
			for _, v := range dst {
				sum.AddAssign(v)
			}
			if (sum == (vec{})) != (screen.Width > 0) {
				t.Fatalf("quality %v screen %v sum %v", quality, screen, sum)
			}
		}
	}
}
