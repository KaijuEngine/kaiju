package style

import (
	"math"
	"testing"
)

func TestLinearStops(t *testing.T) {
	v := ParseValues("linear(0 20%, 0.3, 0.9 60% 80%, 0.5 70%, 1 90%)")
	e, ok := timing(v[0])
	if !ok {
		t.Fatal("invalid curve")
	}
	for _, s := range []struct {
		x      float64
		before bool
		want   float64
	}{
		{0, false, -.3}, {.4, false, .3}, {.5, false, .6}, {.7, false, .9}, {.8, true, .9}, {.8, false, .5}, {1, false, 1.5},
	} {
		if got := e.At(s.x, s.before); math.Abs(got-s.want) > 1e-6 {
			t.Errorf("linear at %v before=%v: got %v want %v", s.x, s.before, got, s.want)
		}
	}
	for _, bad := range []string{"linear(1)", "linear(0,,1)", "linear(0,1px)", "linear(0,50% 1 70%)", "linear(0,1 2)"} {
		if _, ok := timing(ParseValues(bad)[0]); ok {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestAnimationCompositionAndBehaviorLists(t *testing.T) {
	rules := ComputeLonghands(Inline("animation-composition:add,accumulate;animation: alpha 1s,beta 2s,gamma 3s;transition:opacity 1s,display 2s allow-discrete"))
	list := MotionList(rules, false)
	if len(list) != 3 || list[0].Composition != Add || list[1].Composition != Accumulate || list[2].Composition != Add {
		t.Fatalf("animation list %+v", list)
	}
	tr := MotionList(rules, true)
	if len(tr) != 2 || tr[0].AllowDiscrete || !tr[1].AllowDiscrete {
		t.Fatalf("transition list %+v", tr)
	}
	if ValidateMotion("animation", ParseValues("alpha 1s add")) == nil {
		t.Fatal("shorthand took an extra animation name")
	}
	var sheet StyleSheet
	sheet.Add("@keyframes test { from { opacity:.2 } from { animation-composition:add } to {opacity:.8; animation-composition: replace} }", OriginAuthor, "")
	keys := sheet.Keyframes[0].Tracks[0].Points
	if len(keys) != 2 || !keys[0].HasComposite || keys[0].Composite != Add || !keys[1].HasComposite || keys[1].Composite != Replace {
		t.Fatal(keys)
	}
}

func TestSkewInterpolationAndComposition(t *testing.T) {
	funcs := func(s string) TransformList {
		l, err := ParseValues(s).TransformList()
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	c := LengthContext{}
	size := [2]float32{100, 200}
	m := funcs("skew(0deg, 0deg)").Interpolate(funcs("skew(90deg, 45deg)"), .5, c, size)
	if math.Abs(m[2]-1) > 1e-8 || math.Abs(m[1]-math.Tan(math.Pi/8)) > 1e-8 {
		t.Fatalf("skew matrix %v", m)
	}
	for _, name := range []string{"skewX", "skewY"} {
		m := funcs(name+"(0deg)").Interpolate(funcs(name+"(90deg)"), .5, c, size)
		if math.Abs(m[1]+m[2]-1) > 1e-8 {
			t.Fatal(m)
		}
	}
	for _, s := range []string{"skew(2px)", "skewX(1deg,2deg)", "skewY()"} {
		if _, err := ParseValues(s).TransformList(); err == nil {
			t.Fatal(s)
		}
	}
	a, b := funcs("scale(2)"), funcs("scale(3)")
	for _, tc := range []struct {
		op   Composite
		want float64
	}{{Add, 6}, {Accumulate, 4}} {
		m := a.Compose(nil, b, tc.op, false, c, size).Matrix(c, size)
		if m[0] != tc.want {
			t.Fatal(m)
		}
	}
}
