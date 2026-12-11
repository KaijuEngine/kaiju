package style

import "testing"

func TestFilterOpacityList(t *testing.T) {
	for source, want := range map[string]float32{
		"opacity()": 1, "opacity(0)": 0, "OPACITY(200%)": 1,
		"opacity(.5) opacity(25%) opacity(4)": .125,
	} {
		value, active, err := ParseValues(source).FilterOpacity()
		if err != nil || !active || value != want {
			t.Errorf("%s = %g, %t, %v; want %g, true", source, value, active, err, want)
		}
	}
	if value, active, err := ParseValues("none").FilterOpacity(); err != nil || active || value != 1 {
		t.Errorf("none = %g, %t, %v", value, active, err)
	}
	for _, invalid := range []string{"opacity(-.1)", "opacity(-1%)", "opacity(4px)", "opacity(1,1)", "opacity(.5) none", "blur(2px) opacity(.2)"} {
		rules := Cascade(Inline("filter:opacity(.75);filter:" + invalid))
		if len(rules) != 1 || rules[0].Values.CSS() != "opacity(.75)" {
			t.Errorf("invalid or unsupported %q replaced the earlier declaration", invalid)
		}
	}
	rules := Inline("filter:opacity(var(--amount, 25%))")
	factor, _, err := rules[0].Resolve(nil).Values.FilterOpacity()
	if err != nil || factor != .25 {
		t.Errorf("filter variable fallback = %g, %v", factor, err)
	}
}
