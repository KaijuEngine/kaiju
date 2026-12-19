package component_schema

import (
	"encoding/json"
	"math"
	"testing"
)

func TestAnimationChannels(t *testing.T) {
	for _, tc := range []struct {
		kind      Kind
		axes      string
		bits      int
		good, bad float64
	}{
		{Float, "", 32, 1.25, math.MaxFloat64},
		{Int, "", 8, -128, -129},
		{Uint, "", 16, 65535, 65536},
		{Int, "", 64, 1<<53 - 1, 1 << 53},
		{Bool, "", 0, 1, 0.5},
		{Vec2, "xy", 32, 1, math.Inf(1)},
		{Vec3, "xyz", 32, 1, math.NaN()},
		{Vec4, "xyzw", 32, 1, math.Inf(-1)},
		{Color, "rgba", 32, 1, math.MaxFloat64},
	} {
		f := Field{Name: "value", Kind: tc.kind, Animate: true, Bits: tc.bits}
		if err := f.ValidateAnimationValue(tc.good); err != nil || f.ValidateAnimationValue(tc.bad) == nil {
			t.Errorf("%s: %g / %g, %v", tc.kind, tc.good, tc.bad, err)
		}
		for i, axis := range tc.axes {
			if j, err := f.AnimationAxis(string(axis)); err != nil || i != j {
				t.Errorf("%s axis %c: %d, %v", tc.kind, axis, j, err)
			}
		}
		if _, err := f.AnimationAxis(""); (err == nil) != (tc.axes == "") {
			t.Errorf("%s empty axis: %v", tc.kind, err)
		}
		for _, axis := range []string{"X", "xy", "?"} {
			if _, err := f.AnimationAxis(axis); err == nil {
				t.Errorf("%s accepted %q", tc.kind, axis)
			}
		}
	}
}

func TestCueArgumentSchema(t *testing.T) {
	cue := Cue{Name: "launch", Args: []Field{
		{Name: "enabled", Kind: Bool},
		{Name: "count", Kind: Uint, Bits: 8},
		{Name: "id", Kind: Uint, Bits: 64},
		{Name: "direction", Kind: Vec3, Bits: 32},
		{Name: "weight", Kind: Float, Bits: 32},
	}}
	args := []json.RawMessage{[]byte("true"), []byte("255"), []byte("18446744073709551615"), []byte("[1,2,3]"), []byte("0.5")}
	if err := cue.ValidateArgs(args); err != nil {
		t.Fatal(err)
	}
	if err := cue.ValidateArgs(args[:3]); err == nil {
		t.Fatal("missing arguments")
	}
	for i, bad := range [][]string{{"1", "null"}, {"256", "-1", "0.3"}, {"18446744073709551616"}, {"[1,2]", "[1,2,3,4]", "[1,null,3]", "[1,2,1e60]"}, {"null", "1e60"}} {
		for _, v := range bad {
			old := args[i]
			args[i] = []byte(v)
			if err := cue.ValidateArgs(args); err == nil {
				t.Errorf("argument %d accepted %s", i, v)
			}
			args[i] = old
		}
	}
}
