package style

import (
	"math"
	"testing"
)

func TestLengthContextAndArithmetic(t *testing.T) {
	c := LengthContext{FontSize: 20, RootFontSize: 16, ParentFontSize: 24, XHeight: 9, ZeroAdvance: 11, PercentBasis: 200, ViewportWidth: 1000, ViewportHeight: 500}
	for source, want := range map[string]float32{
		"75%": 150, "12px": 12, "3em": 60, ".5rem": 8, "2ex": 18, "2ch": 22,
		".2vw": 2, "10vh": 50, "20vmin": 100, "20vmax": 200,
		"1in": 96, "2.54cm": 96, "25.4mm": 96, "101.6Q": 96, "72pt": 96, "6pc": 96,
		"calc(50% - 11px)": 89, "calc((1rem + 2px) * 3 / 2)": 27, ".020em": .4, "0": 0,
		"calc(2 * 3px + 4px * 2 - 1em / 2)": 4,
	} {
		v := ParseValues(source)
		if len(v) != 1 {
			t.Fatal(v)
		}
		got, err := v[0].ResolveLength(c)
		if err != nil || math.Abs(float64(got-want)) > 1e-4 {
			t.Errorf("%s=%g (%v), want %g", source, got, err, want)
		}
	}
	for _, source := range []string{"12", "px", "-", "12abc", "50%%", "1o0px", "10 px", "+Infpx", "1e999px", "calc(2px * 3px)", "calc(1px / 0)", "calc(1 + 1px)", "calc(1px + )", "calc(1px+2px)"} {
		v := ParseValues(source)
		if len(v) == 1 {
			if n, err := v[0].ResolveLength(c); err == nil {
				t.Errorf("%q resolved to %f", source, n)
			}
		}
	}
	length := ParseValues("calc(50% + 1rem + 2vw)")[0]
	c.PercentBasis = 100
	c.RootFontSize = 20
	c.ViewportWidth = 500
	if n, err := length.ResolveLength(c); err != nil || n != 80 {
		t.Fatalf("new context = %v, %v", n, err)
	}
}
