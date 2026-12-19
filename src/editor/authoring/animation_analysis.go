package authoring

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/matrix"
)

type AnimationAnalysisOptions struct {
	Target  string            `json:"target"`
	Point   matrix.Vec3       `json:"point"`
	Samples int               `json:"samples"`
	Checks  []animation.Check `json:"checks,omitempty"`
}
type AnimationCheckResult struct {
	Name      string  `json:"name"`
	Kind      string  `json:"kind"`
	Passed    bool    `json:"passed"`
	Actual    float64 `json:"actual"`
	Expected  float64 `json:"expected"`
	Tolerance float64 `json:"tolerance"`
	Time      float64 `json:"time"`
	Message   string  `json:"message"`
}
type AnimationTrackReport struct {
	Index         int     `json:"index"`
	Target        string  `json:"target"`
	Component     string  `json:"component"`
	Property      string  `json:"property"`
	Axis          string  `json:"axis"`
	Min           float64 `json:"min"`
	Max           float64 `json:"max"`
	Start         float64 `json:"start"`
	End           float64 `json:"end"`
	StartVelocity float64 `json:"startVelocity"`
	EndVelocity   float64 `json:"endVelocity"`
	LoopGap       float64 `json:"loopGap"`
	VelocityGap   float64 `json:"velocityGap"`
}
type AnimationPathPoint struct {
	Time     float64     `json:"time"`
	Position matrix.Vec3 `json:"position"`
	Speed    float64     `json:"speed"`
}
type AnimationReport struct {
	Passed    bool                   `json:"passed"`
	Checks    []AnimationCheckResult `json:"checks"`
	Tracks    []AnimationTrackReport `json:"tracks"`
	Path      []AnimationPathPoint   `json:"path"`
	Target    string                 `json:"target"`
	Point     matrix.Vec3            `json:"point"`
	Cues      []animation.Cue        `json:"cues"`
	Duration  float64                `json:"duration"`
	Distance  float64                `json:"distance"`
	PeakSpeed float64                `json:"peakSpeed"`
}
type AnimationComparison struct {
	Revision          string          `json:"revision"`
	CandidateRevision string          `json:"candidateRevision"`
	Base              AnimationReport `json:"base"`
	Candidate         AnimationReport `json:"candidate"`
	DistanceDelta     float64         `json:"distanceDelta"`
	PeakSpeedDelta    float64         `json:"peakSpeedDelta"`
	DurationDelta     float64         `json:"durationDelta"`
	MaxSeparation     float64         `json:"maxSeparation"`
	Phase             float64         `json:"phase"`
	Regressions       []string        `json:"regressions"`
	Improvements      []string        `json:"improvements"`
}

func (r AnimationReport) Summary() string {
	failed := 0
	for _, c := range r.Checks {
		if !c.Passed {
			failed++
		}
	}
	s := fmt.Sprintf("Tracks %d · Cues %d · Checks passed %d/%d", len(r.Tracks), len(r.Cues), len(r.Checks)-failed, len(r.Checks))
	if len(r.Path) > 0 {
		s += fmt.Sprintf(" · travel %.4g · peak %.4g/s", r.Distance, r.PeakSpeed)
	}
	return s
}
func (r AnimationReport) Details() string {
	var b strings.Builder
	b.WriteString(r.Summary())
	for _, c := range r.Checks {
		status := "PASS"
		if !c.Passed {
			status = "FAIL"
		}
		fmt.Fprintf(&b, "\n%s  %s · %s", status, c.Name, c.Message)
	}
	for _, t := range r.Tracks {
		name := strings.Trim(strings.Join([]string{t.Target, t.Component, t.Property, t.Axis}, "."), ".")
		fmt.Fprintf(&b, "\n%s  [%.4g, %.4g] · start %.4g → end %.4g · loop gap %.4g\nVelocity %.4g → %.4g · gap %.4g/s", strings.ReplaceAll(name, "..", "."), t.Min, t.Max, t.Start, t.End, t.LoopGap, t.StartVelocity, t.EndVelocity, t.VelocityGap)
	}
	for _, q := range r.Cues {
		fmt.Fprintf(&b, "\n%.5g s · %s.%s", q.Time, strings.TrimPrefix(q.Target+" / "+q.Component, " / "), q.Event)
	}
	return b.String()
}
func (r AnimationComparison) Summary() string {
	s := fmt.Sprintf("%d improved · %d regressed · duration %+.4g s", len(r.Improvements), len(r.Regressions), r.DurationDelta)
	if len(r.Base.Path) > 0 {
		s += fmt.Sprintf(" · max separation %.4g at %.1f%%", r.MaxSeparation, 100*r.Phase)
	}
	return s
}
func (r AnimationComparison) Details() string {
	return r.Summary() + "\nBase · " + r.Base.Details() + "\nCandidate · " + r.Candidate.Details()
}

type analysisChannel struct{ target, component, property, axis string }
type analysisProbe struct {
	target string
	point  matrix.Vec3
}
type animationAnalysis struct {
	doc     *Document
	model   *animationdoc.Document
	links   map[string]string
	samples int
	tracks  map[analysisChannel]int
	markers map[string]float64
	report  AnimationReport
	fitter  boundsFitter
}

func pointDistance(a, b matrix.Vec3) float64 {
	return math.Hypot(math.Hypot(float64(a[0])-float64(b[0]), float64(a[1])-float64(b[1])), float64(a[2])-float64(b[2]))
}

func (a *animationAnalysis) path(ctx context.Context, k analysisProbe) ([]AnimationPathPoint, error) {
	f, err := a.doc.AnimationProbe(a.model, a.links, k.target, k.point)
	if err != nil {
		return nil, err
	}
	points := make([]AnimationPathPoint, a.samples)
	for i := range points {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		t := float64(i) / float64(a.samples-1) * a.report.Duration
		p := f(t)
		if p.IsNaN() || p.IsInf(0) {
			return nil, fmt.Errorf("non-finite world point at %.5g s", t)
		}
		points[i] = AnimationPathPoint{Time: t, Position: p}
		if i != 0 {
			prev := points[i-1]
			v := pointDistance(p, prev.Position) / (t - prev.Time)
			if !(v <= math.MaxFloat64) {
				return nil, fmt.Errorf("invalid sample interval at %.5g s", t)
			}
			points[i].Speed = v
		}
	}
	return points, nil
}

func (d *Document) AnalyzeAnimation(ctx context.Context, m *animationdoc.Document, links map[string]string, opts AnimationAnalysisOptions) (AnimationReport, error) {
	var empty AnimationReport
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if opts.Samples == 0 {
		opts.Samples = 61
	}
	if opts.Samples < 2 || opts.Samples > 4097 {
		return empty, fmt.Errorf("samples must be between 2 and 4097")
	}
	if opts.Point.IsNaN() || opts.Point.IsInf(0) {
		return empty, fmt.Errorf("point must be finite")
	}
	clip := m.Clip()
	checks := clip.Checks
	if opts.Checks != nil {
		// Reuse asset validation without recompiling the clip curves.
		// Out-of-clip times fail the check itself. This keeps a shortened
		// variation comparable against its baseline's timed requirements.
		plan, err := animation.Compile(animation.Clip{Name: "Review", Duration: animation.MaxDuration, Checks: opts.Checks})
		if err != nil {
			return empty, err
		}
		checks = plan.Clip().Checks
	}
	a := animationAnalysis{doc: d, model: m, links: links, samples: opts.Samples, tracks: make(map[analysisChannel]int), markers: make(map[string]float64), fitter: newBoundsFitter(d)}
	r := &a.report
	r.Passed, r.Duration, r.Point, r.Target = true, clip.Duration, opts.Point, animation.NormalizeTarget(opts.Target)
	r.Cues = slices.Clone(clip.Cues)
	slices.SortStableFunc(r.Cues, func(x, y animation.Cue) int { return cmp.Compare(x.Time, y.Time) })
	for _, v := range clip.Markers {
		a.markers[v.Name] = v.Time
	}
	p := m.Plan()
	for i, t := range clip.Tracks {
		if !m.Enabled(i) {
			continue
		}
		tr := AnimationTrackReport{Index: i, Target: t.Target, Component: t.Component, Property: t.Property, Axis: t.Axis}
		tr.Min, tr.Max = p.Range(i)
		tr.Start, tr.End = p.Sample(i, 0), p.Sample(i, r.Duration)
		tr.StartVelocity, tr.EndVelocity = p.Velocity(i, 0), p.Velocity(i, r.Duration)
		tr.LoopGap = math.Abs(tr.End - tr.Start)
		if n := len(t.Keys); n > 1 && t.Keys[n-1].Time == r.Duration && t.Keys[n-2].Interpolation == "step" {
			tr.LoopGap = max(tr.LoopGap, math.Abs(t.Keys[n-2].Value-tr.Start))
		}
		tr.VelocityGap = math.Abs(tr.EndVelocity - tr.StartVelocity)
		if !(tr.VelocityGap <= math.MaxFloat64 && tr.LoopGap <= math.MaxFloat64) {
			return empty, fmt.Errorf("track %d overflows at its endpoints", i)
		}
		a.tracks[analysisChannel{t.Target, t.Component, t.Property, t.Axis}] = len(r.Tracks)
		r.Tracks = append(r.Tracks, tr)
	}
	if links[r.Target] != "" {
		path, err := a.path(ctx, analysisProbe{r.Target, r.Point})
		if err != nil {
			return empty, err
		}
		r.Path = path
		for i, pt := range path {
			if i > 0 {
				r.Distance += pointDistance(pt.Position, path[i-1].Position)
				r.PeakSpeed = max(r.PeakSpeed, pt.Speed)
			}
		}
	} else if r.Target != "" || opts.Point != (matrix.Vec3{}) {
		return empty, fmt.Errorf("select a bound animation target to measure a path")
	}
	for _, q := range checks {
		if err := ctx.Err(); err != nil {
			return empty, err
		}
		result := a.evaluate(ctx, q)
		r.Checks = append(r.Checks, result)
		r.Passed = r.Passed && result.Passed
	}
	return *r, ctx.Err()
}

// Compare at equal normalized phases, with one common set of criteria.
// A candidate cannot improve its score by deleting the baseline's checks.
func (d *Document) CompareAnimations(ctx context.Context, base, candidate *animationdoc.Document, links map[string]string, opts AnimationAnalysisOptions) (AnimationComparison, error) {
	var out AnimationComparison
	if opts.Checks == nil {
		opts.Checks = append([]animation.Check{}, base.Clip().Checks...)
	}
	a, err := d.AnalyzeAnimation(ctx, base, links, opts)
	if err != nil {
		return out, err
	}
	b, err := d.AnalyzeAnimation(ctx, candidate, links, opts)
	if err != nil {
		return out, err
	}
	out.Base, out.Candidate = a, b
	out.Revision, out.CandidateRevision = base.Revision(), candidate.Revision()
	out.DistanceDelta = b.Distance - a.Distance
	out.DurationDelta = b.Duration - a.Duration
	out.PeakSpeedDelta = b.PeakSpeed - a.PeakSpeed
	for i, p := range a.Path {
		if v := pointDistance(p.Position, b.Path[i].Position); v > out.MaxSeparation {
			out.MaxSeparation = v
			out.Phase = float64(i) / float64(len(a.Path)-1)
		}
	}
	for i, check := range a.Checks {
		if check.Passed && !b.Checks[i].Passed {
			out.Regressions = append(out.Regressions, check.Name)
		}
		if !check.Passed && b.Checks[i].Passed {
			out.Improvements = append(out.Improvements, check.Name)
		}
	}
	return out, nil
}
