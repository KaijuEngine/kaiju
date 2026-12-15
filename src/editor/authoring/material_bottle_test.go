package authoring

import (
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
	"testing"
)

func TestStudioBottleUV(t *testing.T) {
	v, i := bottleGeometry()
	uv := make([]matrix.Vec2, len(v))
	for n, p := range v {
		if matrix.Abs(p.Normal.Length()-1) > 1e-5 {
			t.Fatal("invalid normal", n)
		}
		uv[n] = p.UV0
	}
	for k := 0; k < len(i); k += 3 {
		a, b, c := v[i[k]], v[i[k+1]], v[i[k+2]]
		if b.Position.Subtract(a.Position).Cross(c.Position.Subtract(a.Position)).Dot(a.Normal) <= 0 {
			t.Fatal("invalid winding", k)
		}
	}
	if available, w := ms.InspectUV(uv, i); !available || len(w) != 0 {
		t.Fatal("unpaintable bottle", w)
	}
}
