package meshgi

import (
	"testing"

	"kaijuengine.com/matrix"
)

// Check normalization independently from the receiver gather. The room
// encloses the source so every packet has a first hit. Endpoints numerically
// coincident with edges can be rejected by the conservative support check.
func TestLightFirstFlux(t *testing.T) {
	scene, faces := cavity27(t)
	lamp := Light{Position: vec{0, 1.5, 0}, Power: vec{3, 2, 1}}
	sites := append([]Hit{}, faces[0][:160]...)
	sites = append(sites, faces[1][:160]...)
	for _, quality := range []bool{false, true} {
		st := Stats{}
		layer := newLightFirst(scene, sites, Screen{}, .24, quality, &st).(*lightFirst)
		if layer.Bytes() <= 0 || st.Fresh != layer.taps*len(sites) || st.Dropped != 0 {
			t.Fatal("bad construction accounting")
		}
		got := make([]vec, len(sites))
		layer.Evaluate(lamp, got, &st)
		if st.LightDiscovery != len(layer.directions) {
			t.Fatal("missing packet counts")
		}
		var flux vec
		for i, v := range layer.value {
			flux.AddAssign(v.Scale(layer.nodes[i].area))
		}
		want := lamp.Power.Multiply(sites[0].Albedo).Scale(4)
		for c := range 3 {
			if matrix.Abs(flux[c]/want[c]-1) > .001 {
				t.Fatalf("nonconservative deposit %v, expected %v", flux, want)
			}
		}
		for i, v := range got {
			if (v == (vec{})) != (i >= 160) {
				t.Fatalf("bad room isolation at %d, %v", i, v)
			}
		}
		layer.Evaluate(Light{Position: lamp.Position}, got, &st)
		for _, v := range got {
			if v != (vec{}) {
				t.Fatal("stale photon energy")
			}
		}
	}
}

func TestLightFirstDivider(t *testing.T) {
	scene, _ := closure27(t)
	_, l := pose(0)
	probes := wallProbes27(t, scene)
	for _, mode := range []string{"open", "screen", "mesh"} {
		var screen Screen
		if mode == "screen" {
			screen = Screen{Axis: 2, Width: 8, Low: -1, High: 4}
		}
		if mode == "mesh" {
			if err := scene.SetTransform(1, matrix.Mat4Identity()); err != nil {
				t.Fatal(err)
			}
		}
		st := Stats{}
		g := newLightFirst(scene, probes[:], screen, .24, false, &st)
		out := make([]vec, len(probes))
		g.Evaluate(l, out, &st)
		for i, v := range out {
			if (v == (vec{})) == (mode == "open") {
				t.Fatalf("bad %s intensity at %d: %v", mode, i, v)
			}
		}
	}
}

func TestLightFirstAtlas(t *testing.T) {
	scene, _, _, cfg, err := Demo(benchmarkGallery())
	if err != nil {
		t.Skip(err)
	}
	for _, q := range []bool{false, true} {
		var st Stats
		op := newLightFirst(scene, nil, Screen{}, cfg.Spacing, q, &st).(*lightFirst)
		t.Logf("q=%v knots=%d bytes=%d lost=%d", q, len(op.nodes), op.Bytes(), st.Dropped)
		if st.Dropped != 0 {
			t.Fatal("atlas overflow")
		}
	}
}
