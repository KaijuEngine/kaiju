package renderdiag

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

const RegressionHelp = "kaiju.render.regression{frames=60,settle=8,baseline={gpuP95MS=8},maxIncreasePercent=10,noise={gpuP95MS=.25},budgets={gpuP95MS=16.67},requirePass=true} profiles this view using render.profile options. Limits allow the larger of percentage or absolute noise above each baseline, capped by optional budgets. Defaults to zero allowance and requirePass=false. Returns passed, checks, violations, metrics and frames. Use matching hardware, scene and dimensions."

// Regression delegates sampling and budget validation to the same renderer as
// render.profile. Supplying every watched metric to Report is important: e.g.
// dropped GPU timestamps invalidate ray-specific measurements.
func Regression(args Args, profile func(string, Args) (any, error)) (Args, error) {
	options := maps.Clone(args)
	controls := Args{}
	for _, key := range []string{"baseline", "noise", "maxIncreasePercent", "requirePass", "budgets"} {
		if v, ok := options[key]; ok {
			controls[key] = v
			delete(options, key)
		}
	}
	var cfg struct {
		Baseline, Noise, Budgets Args
		MaxIncreasePercent       float64
		RequirePass              bool
	}
	if err := Decode(controls, &cfg); err != nil {
		return nil, err
	}
	if len(cfg.Baseline) == 0 {
		return nil, errors.New("render.regression requires at least one baseline metric")
	}
	if _, ok := limit(cfg.MaxIncreasePercent); !ok {
		return nil, errors.New("maxIncreasePercent must be nonnegative")
	}
	for _, group := range []Args{cfg.Baseline, cfg.Noise, cfg.Budgets} {
		if err := CheckBudgets(group); err != nil {
			return nil, err
		}
	}
	for key := range cfg.Noise {
		if _, ok := cfg.Baseline[key]; !ok {
			return nil, fmt.Errorf("noise requires baseline for %s", key)
		}
	}
	bounds := Args{}
	maps.Copy(bounds, cfg.Budgets)
	for key, v := range cfg.Baseline {
		base, _ := limit(v)
		noise, _ := limit(cfg.Noise[key])
		threshold := base + max(base*(cfg.MaxIncreasePercent/100), noise)
		if hard, ok := limit(cfg.Budgets[key]); ok {
			threshold = min(hard, threshold)
		}
		bounds[key] = threshold
	}
	if err := CheckBudgets(bounds); err != nil {
		return nil, err
	}
	options["budgets"] = bounds
	if _, ok := options["frames"]; !ok {
		options["frames"] = 30
	}
	data, err := profile("render.profile", options)
	if err != nil {
		return nil, err
	}
	report, _ := data.(Args)
	metrics, _ := report["metrics"].(Args)
	samples, _ := report["samples"].([]any)
	if len(samples) == 0 {
		return nil, errors.New("render profile returned no frame samples")
	}
	checks := Args{}
	violations := []string{}
	var failures []string
	for _, key := range slices.Sorted(maps.Keys(bounds)) {
		actual, ok := limit(metrics[key])
		if !ok {
			return nil, fmt.Errorf("render profile missing valid metric %s", key)
		}
		bound, _ := limit(bounds[key])
		check := Args{"actual": actual, "limit": bound, "passed": actual <= bound}
		if base, ok := limit(cfg.Baseline[key]); ok {
			check["baseline"], check["delta"] = base, actual-base
		}
		checks[key] = check
		if actual > bound {
			violations = append(violations, key)
			failures = append(failures, fmt.Sprintf("%s %g exceeds %g", key, actual, bound))
		}
	}
	if cfg.RequirePass && len(failures) > 0 {
		return nil, fmt.Errorf("performance regression: %s", strings.Join(failures, ", "))
	}
	return Args{"passed": len(violations) == 0, "checks": checks, "violations": violations, "metrics": metrics, "frames": len(samples)}, nil
}
