package animation

import "testing"

func TestAnimationVelocity(t *testing.T) {
	for _, tc := range []struct {
		mode            string
		start, mid, end float64
	}{
		{"linear", 2, 2, 2}, {"step", 0, 0, 0}, {"smooth", 0, 3, 0},
		{"auto", 2, 2, 2}, {"in", 0, 2, 4}, {"out", 4, 2, 0}, {"inout", 0, 4, 0}, {"cubic", 3, 2, 1},
	} {
		p, err := Compile(Clip{Name: "Velocity", Duration: 2, Tracks: []Track{{Property: "position", Axis: "x", Keys: []Key{{Interpolation: tc.mode, Out: 3}, {Time: 2, Value: 4, In: 1}}}}})
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range []float64{tc.start, tc.mid, tc.end} {
			if got := p.Velocity(0, float64(i)); got != want {
				t.Fatalf("%s slope at %ds = %g, want %g", tc.mode, i, got, want)
			}
		}
	}
}
