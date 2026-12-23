package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func TestCameraToneMapModes(t *testing.T) {
	var cache gradeCache
	p, _ := lighting.Preset("2d")
	for name, mode := range map[string]matrix.Float{"aces": 1, "neutral": 2, "reinhard": 3, "none": 4} {
		p.Post.ToneMap = name
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
		var u GlobalShaderData
		cache.apply(&u, p)
		if u.Post.Grade != (matrix.Vec4{1, 1, 1, mode}) {
			t.Errorf("%s: got camera grade %v", name, u.Post.Grade)
		}
	}
	p.Post.Enabled = false
	p.Post.ToneMap = "none"
	var u GlobalShaderData
	cache.apply(&u, p)
	if u.Post.Grade[3] != 0 {
		t.Fatal("disabled camera must retain the default display path")
	}
}
