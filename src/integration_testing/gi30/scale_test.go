package gi30

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/trace"
	"math"
	"os"
	"slices"
	"testing"
	"time"
)

// Measure the full resident update at identical camera positions as unrelated
// districts grow. Include world queries, packing, dispatch and readback.
func TestRenderedScale(t *testing.T) {
	if os.Getenv("KAIJU_GI30_REFERENCE") != "1" {
		t.Skip("opt-in Vulkan traversal")
	}
	const w, h = 96, 60
	err := trace.Session(w, h, cityTotal, func(draw trace.Render) error {
		opt := trace.Options{TwoSided: true, Range: 6}
		frame := func(city *City, d, phase matrix.Float, movers int, reset bool) []uint32 {
			tris, l, cam := city.Frame(d, phase, movers)
			pix, err := draw(cam, tris, l, 0, reset, opt)
			if err != nil {
				t.Fatal(err)
			}
			return pix
		}
		var refs [152][]uint32
		for trial := 0; trial < 3; trial++ {
			for i := 0; i < 3; i++ {
				side := [...]int{8, 32, 64}[(i+trial)%3]
				c := NewCity(side)
				var times []int64
				var sum int64
				for k := 0; k < 152; k++ {
					start := time.Now()
					pix := frame(c, 2.35, matrix.Float(k)*.04, 1, k == 0)
					ns := time.Since(start).Nanoseconds()
					if k >= 32 {
						times = append(times, ns)
						sum += ns
					}
					if refs[k] == nil {
						refs[k] = slices.Clone(pix)
					} else if !slices.Equal(refs[k], pix) {
						t.Fatalf("side %d, step %d: distant growth changed pixels", side, k)
					}
				}
				slices.Sort(times)
				t.Logf("side=%d trial=%d full_local_us=%.2f p95_us=%.2f", side, trial+1, float64(sum)/120000, float64(times[113])/1000)
			}
		}
		// Render the entire connected route, including the outer streets, all
		// evictions, and the teleport back. Check the restored first and held poses.
		c := NewCity(32)
		first := slices.Clone(frame(c, 0, 0, 32, true))
		for k := 1; k <= int(c.End()); k++ {
			frame(c, matrix.Float(k), matrix.Float(k)*.05, 32, false)
		}
		t.Logf("rendered %d route views %+v", int(c.End())+1, c.Stats())
		if c.Stats().Loads != 1024 || !slices.Equal(first, frame(c, 0, 0, 32, false)) {
			t.Fatal("streaming or return failed")
		}
		for _, d := range []matrix.Float{0, .5, 2.35} {
			var images [][]uint32
			for k := 1; k <= 65; k++ {
				pix := frame(c, d, 0, 32, k == 1)
				if k == 1 || k == 4 || k == 32 || k == 64 || k == 65 {
					images = append(images, slices.Clone(pix))
				}
			}
			if !slices.Equal(images[3], images[4]) {
				t.Fatal("unstable held image")
			}
			var errorCodes [3]float64
			for i, img := range images[:3] {
				for j, v := range img {
					for _, shift := range []int{0, 8, 16} {
						errorCodes[i] += math.Abs(float64(byte(v>>shift)) - float64(byte(images[3][j]>>shift)))
					}
				}
				errorCodes[i] /= 3 * w * h
			}
			t.Logf("city distance %.2f combined display MAE vs 64 at 1/4/32 = %.3f", d, errorCodes)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
