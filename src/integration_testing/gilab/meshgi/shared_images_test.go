package meshgi

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// Independent primary grid. First reflected term only. All panels use
// the same exposure and no spatial filtering or temporal history.
func TestSharedImages(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_GPU")
	if dir == "" {
		t.Skip("provide output directory")
	}
	_, w, c, l, _ := experiment27(t)
	for _, x := range areaSuite(t, w, c, l) {
		if x.scene != "gallery" || x.v.name != "jump" && x.v.name != "side" {
			continue
		}
		renderSharedGrid(t, dir, x.v.name, w, x.v.c, x.v.l)
	}
}
func renderSharedGrid(t *testing.T, dir, name string, w *Scene, c Camera, l Light) {
	const cols, rows, gap = 256, 144, 4
	s := Solver{scene: w, cfg: Config{Width: cols, Height: rows}, view: make([]Hit, cols*rows)}
	s.discover(c)
	field := newAreaField(w, Screen{}, l)
	var indices []int
	var hits []Hit
	for i, h := range s.view {
		if h.Instance >= 0 {
			indices = append(indices, i)
			hits = append(hits, h)
		}
	}
	oracle := areaReference(field, hits, 2048, 0x83f0aa, nil)
	var panels [6][]vec
	panels[0] = make([]vec, len(hits))
	for i, h := range oracle {
		panels[0][i] = h.value
	}
	for j, m := range []string{"sweep32", "flux8", "open64", "safe64", "tier16"} {
		q := newSharedWorld(m, w, Screen{})
		q.Relight(l)
		panels[j+1] = make([]vec, len(hits))
		sharedGather(q, hits, panels[j+1], nil)
		sharedScore(t, m, "dense", name, 2048, oracle, panels[j+1])
	}
	im := image.NewRGBA(image.Rect(0, 0, 3*cols+2*gap, 2*rows+gap))
	for i := 3; i < len(im.Pix); i += 4 {
		im.Pix[i] = 255
	}
	channel := func(x scalar) uint8 { return uint8(255*math.Pow(1-math.Exp(-6*float64(x)), 1/2.2) + .5) }
	parallel(len(hits), func(i int) {
		k := indices[i]
		for j, values := range panels {
			v := values[i]
			im.SetRGBA(k%cols+(cols+gap)*(j%3), k/cols+(rows+gap)*(j/3), color.RGBA{channel(v[0]), channel(v[1]), channel(v[2]), 255})
		}
	})
	f, err := os.Create(filepath.Join(dir, "shared-"+name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
}
func TestSharedDense(t *testing.T) {
	names, w, c, l, _ := experiment27(t)
	for _, x := range areaSuite(t, w, c, l) {
		if x.scene != "gallery" || x.v.name != "side" {
			continue
		}
		s := Solver{scene: w, cfg: Config{Width: 256, Height: 144}, view: make([]Hit, 256*144)}
		s.discover(x.v.c)
		var hits []Hit
		for _, h := range s.view {
			if h.Instance >= 0 {
				hits = append(hits, h)
			}
		}
		ref := areaReference(newAreaField(w, Screen{}, x.v.l), hits, 8192, 0xa5d4c5, nil)
		for _, name := range names {
			q := newSharedWorld(name, w, Screen{})
			q.Relight(x.v.l)
			out := make([]vec, len(hits))
			sharedGather(q, hits, out, nil)
			sharedScore(t, name, "dense", x.v.name, 8192, ref, out)
		}
	}
}
