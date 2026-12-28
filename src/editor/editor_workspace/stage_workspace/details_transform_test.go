package stage_workspace

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestTransformNumbers(t *testing.T) {
	for _, text := range []string{"", "-", "1e", "2px", "NaN", "Inf", "-Infinity", "1e40"} {
		if _, ok := parseTransform(text); ok {
			t.Errorf("accepted %q", text)
		}
	}
	for text, want := range map[string]matrix.Float{"0": 0, " -2.5 ": -2.5, "1e-3": 0.001} {
		if got, ok := parseTransform(text); !ok || got != want {
			t.Errorf("%q parsed as %v %v", text, got, ok)
		}
	}
}
