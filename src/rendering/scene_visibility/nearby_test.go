package scene_visibility

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Compare both hierarchy builders against a linear reference, including
// partial leaves, unsorted IDs, negative positions and LOD boundaries.
func TestNearbyOriginalIDs(t *testing.T) {
	const count = 1031
	src := make([]Placement, count)
	for i := range src {
		src[i] = Placement{Center: matrix.Vec3{matrix.Float((i*17)%137) - 70, matrix.Float(i % 5), matrix.Float(i % 27)}, Extent: matrix.Vec3{matrix.Float(i%4 + 1), .5, 1}}
	}
	ordered, err := BuildSpatiallyOrdered(count, func(i int) Placement { return src[i] })
	if err != nil {
		t.Fatal(err)
	}
	unsorted, err := Build(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, idx := range []*Index{ordered, unsorted} {
		for _, eye := range []matrix.Vec3{{}, {-17, 3, 6}, {70, 0, 0}, {500, 10, 0}} {
			for _, band := range []DetailBand{{Eye: eye}, {Eye: eye, PixelScale: 512, MinPixels: 40}, {Eye: eye, PixelScale: 512, MaxPixels: 40}, {Eye: eye, PixelScale: 512, MinPixels: 12, MaxPixels: 60}} {
				var got, want []uint32
				idx.VisitNearby(band, 32, func(id uint32) { got = append(got, id) })
				for i, p := range src {
					b, _ := p.bounds()
					if !band.accepts(b) {
						continue
					}
					inside := true
					for j := range 3 {
						inside = inside && matrix.Abs(p.Center[j]-eye[j]) <= 32+p.Extent[j]
					}
					if inside {
						want = append(want, uint32(i))
					}
				}
				slices.Sort(got)
				if !slices.Equal(got, want) {
					t.Fatalf("band %+v: got %d IDs, expected %d", band, len(got), len(want))
				}
			}
		}
	}
}

func TestNearbyExclusiveBand(t *testing.T) {
	idx, err := Build([]Placement{{Center: matrix.Vec3{10, 0, 0}, Extent: matrix.Vec3{1, 0, 0}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, minPixels := range []matrix.Float{0, 10} {
		band := DetailBand{PixelScale: 100, MinPixels: minPixels, MaxPixels: minPixels + 10}
		hits := 0
		idx.VisitNearby(band, 9, func(uint32) { hits++ })
		if (hits == 1) != (minPixels == 10) {
			t.Errorf("boundary returned %d hits for %+v", hits, band)
		}
	}
}
