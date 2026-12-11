package style

import (
	"math"
	"testing"
)

func TestMotionLonghandListsAndEasing(t *testing.T) {
	rules := ComputeLonghands(Inline("animation: pulse 2s cubic-bezier(.42,0,.58,1) -200ms 2.5 alternate both paused, blink 1s steps(4,jump-both) infinite; animation-duration: 3s; transition: opacity 140ms ease-out,color 1s steps(2,jump-none)"))
	a := MotionList(rules, false)
	if len(a) != 2 || a[0].Duration != 3 || a[1].Duration != 3 || a[0].Iterations != 2.5 || !math.IsInf(a[1].Iterations, 1) || a[0].Delay != -.2 || !a[0].Paused {
		t.Fatal(a)
	}
	if math.Abs(a[0].Ease.At(.5, false)-.5) > 1e-5 || a[1].Ease.At(0, false) != .2 || a[1].Ease.At(.25, true) != .2 {
		t.Fatal("wrong curve or step boundary")
	}
	tr := MotionList(rules, true)
	if len(tr) != 2 || tr[0].Name != "opacity" || tr[0].Duration != .14 || tr[1].Ease.At(.5, false) != 1 {
		t.Fatal(tr)
	}
	for _, s := range []string{"fade -1s", "fade 1s steps(1,jump-none)", "fade 1s cubic-bezier(-.1,0,0,1)", "fade 1s 2s 3s"} {
		if ValidateMotion("animation", ParseValues(s)) == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestMotionMismatchedTransformSuffix(t *testing.T) {
	c := LengthContext{FontSize: 16}
	box := [2]float32{100, 50}
	a, _ := ParseValues("translateX(50%) rotate(0deg)").TransformList()
	b, _ := ParseValues("translateX(100%) scale(2)").TransformList()
	m := a.Interpolate(b, .5, c, box)
	if m != (Affine{1.5, 0, 0, 1.5, 75, 0}) {
		t.Fatal(m)
	}
	a, _ = ParseValues("rotate(350deg)").TransformList()
	b, _ = ParseValues("matrix(1,0,0,1,0,0)").TransformList()
	m = a.Interpolate(b, .5, c, box)
	if math.Abs(m[1]-math.Sin(-5*math.Pi/180)) > 1e-8 {
		t.Fatal(m)
	}
	frac, px, err := ParseValues("calc(20% + 4px) top").TransformOriginComponents(c)
	if err != nil || frac != ([2]float32{.2, 0}) || px != ([2]float32{4, 0}) {
		t.Fatal(frac, px, err)
	}
}
