package meshgi

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"testing"
)

// Offline visualization. A separate ray grid, without any presentation
// filtering. Same exposure, surface albedo and lamp for all four panels.
func TestPathPanels(t *testing.T) {
	path := os.Getenv("KAIJU_GI_PANELS")
	if path == "" {
		t.Skip("set KAIJU_GI_PANELS for diagnostic image")
	}
	_, w, c, l, _ := experiment27(t)
	_, l = moved27(c, l, "relight", 29)
	const cols, rows = 320, 180
	s := Solver{scene: w, cfg: Config{Width: cols, Height: rows}, view: make([]Hit, cols*rows)}
	s.discover(c)
	p := newPathSolver(w, "knothq")
	p.Update(c, l, Screen{})
	halves := ceilingWalks(w, p.hits, l, 4096)
	smooth := make([]pathValue, len(p.hits))
	for i := range smooth {
		a, b := halves[0][i], halves[1][i]
		smooth[i].first = a.first.Add(b.first).Scale(.5)
		smooth[i].tail = a.tail.Add(b.tail).Scale(.5)
	}
	const gap = 4
	im := image.NewRGBA(image.Rect(0, 0, cols*2+gap, rows*2+gap))
	channel := func(x scalar) uint8 { return uint8(255*math.Pow(1-math.Exp(-6*float64(x)), 1/2.2) + .5) }
	parallel(len(s.view), func(i int) {
		h := s.view[i]
		var panels [4]vec
		if h.Instance >= 0 {
			rng := rand.New(rand.NewPCG(uint64(i), 0x25183a))
			for range 1024 {
				panels[0].AddAssign(walk(&s, h, l, rng))
			}
			panels[0].ScaleAssign(1. / 1024)
			query := func(values []pathValue, guard *Scene) vec {
				x, _ := stencilAt(p.hits, values, p.slots[:], pathWidth, pathHeight, h, (scalar(i%cols)+.5)/cols, (scalar(i/cols)+.5)/rows, guard)
				return x
			}
			panels[1] = query(p.values, nil)
			panels[2] = query(smooth, nil)
			panels[3] = query(smooth, w)
		}
		for k, v := range panels {
			im.SetRGBA(i%cols+(cols+gap)*(k%2), i/cols+(rows+gap)*(k/2), color.RGBA{channel(v[0]), channel(v[1]), channel(v[2]), 255})
		}
	})
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
}
