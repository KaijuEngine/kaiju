package meshgi

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// The material change is entirely behind the camera. Use common random
// numbers in the reference pair so the difference isolates that reflector.
func TestAreaHidden(t *testing.T) {
	modes, _, _, _, _ := experiment27(t)
	on, views := adversaryScene(t, false)
	off, _ := adversaryScene(t, true)
	v := views[0]
	hits := areaPack(on, v.c, true)
	if !slices.Equal(hits, areaPack(off, v.c, true)) || len(hits) != 144 {
		t.Fatal("changed visible geometry")
	}
	for _, h := range hits {
		if h.Instance <= 0 {
			t.Fatal("invalid hidden control")
		}
	}
	reference := func(w *Scene) []areaTruth {
		return areaReference(newAreaField(w, Screen{}, v.l), hits, 16384, 0x134278a, nil)
	}
	a, b := reference(on), reference(off)
	for _, m := range modes {
		run := func(w *Scene) []vec {
			out := make([]vec, len(hits))
			compileLayout(m, w, Screen{}, hits).Relight(v.l, out)
			return out
		}
		x, y := run(on), run(off)
		var ref, total, err, mae scalar
		for i := range hits {
			p, q := a[i].value.Subtract(b[i].value), x[i].Subtract(y[i])
			ref += luminance(p)
			total += luminance(q)
			err += matrix.Abs(luminance(p) - luminance(q))
			mae += difference(p, q)
		}
		if !(ref > 0 && total >= 0 && err >= 0) {
			t.Fatal("invalid hidden intervention")
		}
		t.Logf("AREAHIDDEN,%s,%d,%.9g,%.9g,%.9g,%.9g", m, len(hits), ref, total/ref, err/ref, mae/scalar(len(hits)))
	}
}
