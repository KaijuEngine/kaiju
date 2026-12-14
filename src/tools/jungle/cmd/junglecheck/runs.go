package main

import (
	"fmt"
	"slices"
)

type checkedRun struct {
	BaselinePath, CandidatePath string
	result
}

type comparison struct {
	MovingPoses []int `json:",omitempty"`
	Total       repeatedPair
	Legs        []repeatedPair
	Runs        []checkedRun
	Failures    []string
}

type repeatedPair struct {
	Name                string
	Baseline, Candidate repeatedTiming
}

// All times through MaxMS are medians of per-run statistics. WorstMS
// captures the slowest frame across all runs, including isolated stalls.
type repeatedTiming struct {
	// Exceedances are counts across all launches. CPU times are medians
	// of each launch's statistic, including the two separate wait totals.
	WallOver16_67MS, GPUOver16_67MS                            int
	RecordP99MS, SetupMaxMS, FenceTotalMS, PacingTotalMS       float64
	WallTotalMS, WallMedianMS, WallP95MS, WallP99MS, WallMaxMS float64
	GPUMedianMS, GPUP95MS, GPUP99MS, GPUMaxMS                  float64
	WallWorstMS, GPUWorstMS                                    float64
	WallDeltaP95MS, GPUDeltaP95MS                              float64
	WallPoseRange, GPUPoseRange                                poseRange
}

// Measure run-to-run variation at identical poses, without treating a
// predictable transition to a more expensive view as inconsistent timing.
type poseRange struct {
	MedianMS, P95MS, MaxMS float64
	WorstPose              int
}

func ranges(runs []capture, l leg, value func(frame) float64) poseRange {
	var r poseRange
	spread := make([]float64, 0, l.End-l.Start)
	for i := l.Start; i < l.End; i++ {
		lo := value(runs[0].Frames[i])
		hi := lo
		for _, run := range runs[1:] {
			v := value(run.Frames[i])
			lo, hi = min(lo, v), max(hi, v)
		}
		if i == l.Start || hi-lo > r.MaxMS {
			r.MaxMS, r.WorstPose = hi-lo, i
		}
		spread = append(spread, hi-lo)
	}
	slices.Sort(spread)
	r.MedianMS = spread[(len(spread)-1)/2]
	r.P95MS = spread[(95*len(spread)-1)/100]
	return r
}

func repeated(runs []capture, l leg) repeatedTiming {
	var t repeatedTiming
	stats := make([]timing, len(runs))
	for i, run := range runs {
		s := summarize(run.Frames[l.Start:l.End])
		t.WallWorstMS = max(t.WallWorstMS, s.WallMaxMS)
		t.GPUWorstMS = max(t.GPUWorstMS, s.GPUMaxMS)
		t.WallOver16_67MS += s.WallOver16_67MS
		t.GPUOver16_67MS += s.GPUOver16_67MS
		stats[i] = s
	}
	values := make([]float64, len(runs))
	median := func(get func(timing) float64) float64 {
		for i, s := range stats {
			values[i] = get(s)
		}
		slices.Sort(values)
		return values[(len(values)-1)/2]
	}
	t.WallTotalMS = median(func(s timing) float64 { return s.WallTotalMS })
	t.RecordP99MS = median(func(s timing) float64 { return s.RecordP99MS })
	t.SetupMaxMS = median(func(s timing) float64 { return s.SetupMaxMS })
	t.FenceTotalMS = median(func(s timing) float64 { return s.FenceTotalMS })
	t.PacingTotalMS = median(func(s timing) float64 { return s.PacingTotalMS })
	t.WallMedianMS = median(func(s timing) float64 { return s.WallMedianMS })
	t.WallP95MS = median(func(s timing) float64 { return s.WallP95MS })
	t.WallP99MS = median(func(s timing) float64 { return s.WallP99MS })
	t.WallMaxMS = median(func(s timing) float64 { return s.WallMaxMS })
	t.GPUMedianMS = median(func(s timing) float64 { return s.GPUMedianMS })
	t.GPUP95MS = median(func(s timing) float64 { return s.GPUP95MS })
	t.GPUP99MS = median(func(s timing) float64 { return s.GPUP99MS })
	t.GPUMaxMS = median(func(s timing) float64 { return s.GPUMaxMS })
	t.WallDeltaP95MS = median(func(s timing) float64 { return s.WallDeltaP95MS })
	t.GPUDeltaP95MS = median(func(s timing) float64 { return s.GPUDeltaP95MS })
	t.WallPoseRange = ranges(runs, l, func(f frame) float64 { return f.WallMS })
	t.GPUPoseRange = ranges(runs, l, func(f frame) float64 { return f.GPU.GPUMS })
	return t
}

func compareRuns(bases, candidates []string, requireZero bool) (comparison, error) {
	return compareShadowRuns(bases, candidates, requireZero, false)
}

func compareShadowRuns(bases, candidates []string, requireZero, pages bool) (comparison, error) {
	return compareModes(bases, candidates, requireZero, pages, false)
}

func compareModes(bases, candidates []string, requireZero, pages, temporal bool) (comparison, error) {
	var r comparison
	a, b := make([]capture, len(bases)), make([]capture, len(bases))
	for i, path := range bases {
		var err error
		if a[i], err = read(path); err != nil {
			return r, err
		}
		if b[i], err = read(candidates[i]); err != nil {
			return r, err
		}
		if err := compatible(a[0], a[i]); err != nil {
			return r, fmt.Errorf("baseline %s differs from %s: %w", path, bases[0], err)
		}
		candidate := b[i]
		if temporal && (candidate.RasterScale != b[0].RasterScale || candidate.DetailScale != b[0].DetailScale) {
			return r, fmt.Errorf("pair %d: inconsistent candidate scales", i+1)
		}
		if pages {
			if a[i].ShadowMode != "incremental" || candidate.ShadowMode != "persistent" {
				return r, fmt.Errorf("pair %d: expected incremental and persistent shadow modes", i+1)
			}
			candidate.ShadowMode = a[i].ShadowMode
		}
		check, err := comparePair(a[i], candidate, requireZero, temporal)
		if err != nil {
			return r, fmt.Errorf("pair %d: %w", i+1, err)
		}
		if pages && check.Total.Candidate.PageActivity == nil {
			return r, fmt.Errorf("pair %d: persistent mode recorded no page requests", i+1)
		}
		r.Runs = append(r.Runs, checkedRun{path, candidates[i], check})
		for _, failure := range check.Failures {
			r.Failures = append(r.Failures, fmt.Sprintf("%s: %s", candidates[i], failure))
		}
	}
	if len(bases) > 1 {
		r.MovingPoses = a[0].MovingPoses
		combine := func(l leg) repeatedPair {
			return repeatedPair{l.Name, repeated(a, l), repeated(b, l)}
		}
		r.Total = combine(leg{"all", 0, len(a[0].Frames)})
		for _, l := range a[0].Legs {
			r.Legs = append(r.Legs, combine(l))
		}
	}
	return r, nil
}
