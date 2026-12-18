package visual2d

import (
	"testing"

	"kaijuengine.com/matrix"
)

// The glyph is packed at a nonzero atlas location. Its first column and last
// two rows were trimmed. Compare the mesh UVs to the UI/picking sampler at every
// destination pixel, including mirrored partial tiles and narrow destinations.
func TestBorderPatchSamplerAgreement(t *testing.T) {
	frame := Frame{Size: matrix.Vec2i{9, 8}, Source: matrix.Vec4i{3, 13, 7, 5}, Trim: matrix.Vec2i{1, 1}}
	for _, mode := range [][2]string{{"", "stretch"}, {"repeat", "mirror"}, {"mirror", "repeat"}} {
		for _, fill := range []bool{false, true} {
			b := Borders{Insets: [4]matrix.Float{2, 2, 3, 3}, X: mode[0], Y: mode[1], Fill: fill}
			for _, size := range []matrix.Vec2{{9, 8}, {20, 13}, {3, 2}, {3, 15}, {12, 3}, {5, 5}} {
				patches, err := b.Patches(frame, size)
				if err != nil {
					t.Fatal(err)
				}
				for y := 0; y < int(size[1]); y++ {
					for x := 0; x < int(size[0]); x++ {
						point := matrix.Vec2{matrix.Float(x) + .5, matrix.Float(y) + .5}
						sample, visible := b.Sample(frame, size, point)
						if visible && (sample[0] < 3 || sample[0] >= 10 || sample[1] < 13 || sample[1] >= 18) {
							t.Fatalf("atlas bleed %v", sample)
						}
						hits := 0
						for _, p := range patches {
							d, s := p.Destination, p.Source
							if d[2] <= 0 || d[3] <= 0 || s[2] == 0 || s[3] == 0 {
								t.Fatal("degenerate patch", p)
							}
							u := (point[0] - d[0]) / d[2]
							v := (point[1] - d[1]) / d[3]
							if u >= 0 && u < 1 && v >= 0 && v < 1 {
								hits++
								got := matrix.Vec2{s[0] + s[2]*u, s[1] + s[3]*v}
								if got.Distance(sample) > .0001 {
									t.Fatalf("%v at %v: mesh %v sample %v", mode, point, got, sample)
								}
							}
						}
						if hits > 1 || visible != (hits == 1) {
							t.Fatalf("mode %v size %v point %v: visible %v, hits %d", mode, size, point, visible, hits)
						}
					}
				}
			}
		}
	}
}

func TestBorderDistribution(t *testing.T) {
	f := Frame{Size: matrix.Vec2i{4, 2}, Source: matrix.Vec4i{10, 3, 4, 2}}
	b := Borders{Insets: [4]matrix.Float{0, 1, 0, 1}, Fill: true, X: "mirror"}
	if b.Minimum() != (matrix.Vec2{2, 0}) {
		t.Fatal(b.Minimum())
	}
	for x, want := range []int{10, 11, 12, 12, 11, 11, 12, 12, 13} {
		p, ok := b.Sample(f, matrix.Vec2{9, 5}, matrix.Vec2{matrix.Float(x) + .5, 2.5})
		if !ok || int(p[0]) != want {
			t.Fatalf("pixel %d got %v, expected %d", x, p, want)
		}
	}
	b.Fill = false
	if _, ok := b.Sample(f, matrix.Vec2{9, 5}, matrix.Vec2{2, 1}); ok {
		t.Fatal("filled center")
	}
	if _, err := b.Patches(f, matrix.Vec2{1000000, 1}); err == nil {
		t.Fatal("unbounded mesh expansion")
	}
	for _, bad := range []Borders{{X: "bad"}, {Insets: [4]matrix.Float{0, -1, 0, 1}}, {Insets: [4]matrix.Float{1, 1, 2, 1}}} {
		if bad.Validate(f.Size) == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}
