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
func TestAreaImages(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_GPU")
	if dir == "" {
		t.Skip("provide output directory")
	}
	_, w, c, l, _ := experiment27(t)
	_, l = moved27(c, l, "relight", 29)
	const cols, rows, gap = 256, 144, 4
	s := Solver{scene: w, cfg: Config{Width: cols, Height: rows}, view: make([]Hit, cols*rows)}
	s.discover(c)
	field := newAreaField(w, Screen{}, l)
	field.Illuminate(16)
	field.Exact = true
	sparse, mixed := newAreaQuery("dir4", field), newAreaQuery("mix256", field)
	var indices []int
	var hits []Hit
	for i, h := range s.view {
		if h.Instance >= 0 {
			indices = append(indices, i)
			hits = append(hits, h)
		}
	}
	oracle := areaReference(field, hits, 2048, 0x83f0aa, nil)
	result := make([]vec, len(hits))
	// Pool nearby hits in scan order in bounded batches, for illustration.
	for start := 0; start < len(hits); start += 474 {
		end := min(len(hits), start+474)
		compileLayout("guard", w, Screen{}, hits[start:end]).Relight(l, result[start:end])
	}
	im := image.NewRGBA(image.Rect(0, 0, 2*cols+gap, 2*rows+gap))
	for i := 3; i < len(im.Pix); i += 4 {
		im.Pix[i] = 255
	}
	channel := func(x scalar) uint8 { return uint8(255*math.Pow(1-math.Exp(-6*float64(x)), 1/2.2) + .5) }
	parallel(len(hits), func(i int) {
		k := indices[i]
		low, _ := sparse.Query(hits[i])
		high, _ := mixed.Query(hits[i])
		for j, v := range [4]vec{oracle[i].value, low, high, result[i]} {
			im.SetRGBA(k%cols+(cols+gap)*(j%2), k/cols+(rows+gap)*(j/2), color.RGBA{channel(v[0]), channel(v[1]), channel(v[2]), 255})
		}
	})
	f, err := os.Create(filepath.Join(dir, "area.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
}
