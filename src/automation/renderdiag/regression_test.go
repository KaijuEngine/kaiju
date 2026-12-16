package renderdiag

import (
	"slices"
	"strings"
	"testing"
	"time"

	"kaijuengine.com/rendering"
)

func TestRegressionUsesMeasuredFramesAndStricterCap(t *testing.T) {
	args := Args{
		"baseline": Args{"recordP95MS": 10, "gpuP50MS": 8, "builds": 0, "refits": 0},
		"noise":    Args{"gpuP50MS": 2, "builds": 1}, "maxIncreasePercent": 10,
		"budgets": Args{"gpuP50MS": 9, "missedDispatches": 0},
		"frames":  1, "settle": 0,
	}
	measure := func(name string, o Args) (any, error) {
		if name != "render.profile" || len(o) != 3 || o["settle"] != 0 || o["frames"] != 1 {
			t.Fatalf("%s %v", name, o)
		}
		s := rendering.GPUFrameTiming{Supported: true, Sequence: 1, Duration: 10 * time.Millisecond}
		s.CPU.Record = 11 * time.Millisecond
		return Report([]rendering.GPUFrameTiming{s}, []rendering.RayTracingStats{{BLASBuilds: 1}}, o["budgets"].(Args))
	}
	result, err := Regression(args, measure)
	if err != nil {
		t.Fatal(err)
	}
	if result["passed"] != false || result["frames"] != 1 || !slices.Equal(result["violations"].([]string), []string{"gpuP50MS", "missedDispatches"}) {
		t.Fatal(result)
	}
	check := result["checks"].(Args)["gpuP50MS"].(Args)
	if check["limit"] != 9. || check["delta"] != 2. || check["actual"] != 10. {
		t.Fatal(check)
	}
	args["requirePass"] = true
	if _, err = Regression(args, measure); err == nil || !strings.Contains(err.Error(), "gpuP50MS 10 exceeds 9, missedDispatches 1 exceeds 0") {
		t.Fatal(err)
	}
	delete(args, "budgets")
	if result, err = Regression(args, measure); err != nil || result["passed"] != true {
		t.Fatal(result, err)
	}
}

func TestRegressionRejectsMissingEvidence(t *testing.T) {
	for _, opts := range []Args{
		{}, {"baseline": Args{"gpuP95Ms": 4}}, {"baseline": Args{"gpuP95MS": -1}},
		{"baseline": Args{"builds": 0}, "noise": Args{"refits": 1}},
		{"baseline": Args{"builds": 0}, "maxIncreasePercent": -1},
		{"baseline": Args{"builds": 0}, "noise": Args{"builds": "bad"}},
	} {
		if _, err := Regression(opts, func(string, Args) (any, error) { t.Fatal("sampled invalid request", opts); return nil, nil }); err == nil {
			t.Fatal(opts)
		}
	}
	for _, bad := range []Args{{}, {"samples": []any{Args{}}, "metrics": Args{}}} {
		_, err := Regression(Args{"baseline": Args{"gpuP95MS": 1}}, func(_ string, o Args) (any, error) {
			if o["frames"] != 30 {
				t.Fatal(o)
			}
			return bad, nil
		})
		if err == nil {
			t.Fatal("missing evidence passed")
		}
	}
}
