package rendering

import "testing"

func TestScaleOverride(t *testing.T) {
	for _, raw := range []string{"", "-1", "0", "NaN", "-Inf", "+Inf", "invalid", "1e-90"} {
		if s, ok := parseUIScale(raw); ok || s != 1 {
			t.Errorf("%q gave %v, %v", raw, s, ok)
		}
	}
	for raw, want := range map[string]float32{"1": 1, "1.75": 1.75, "2": 2} {
		if s, ok := parseUIScale(raw); !ok || s != want {
			t.Errorf("%q gave %v, %v", raw, s, ok)
		}
	}
}
