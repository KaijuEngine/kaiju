package gilab

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"time"
)

func decimal(x scalar) string             { return strconv.FormatFloat(float64(x), 'f', 8, 64) }
func milliseconds(t time.Duration) string { return strconv.FormatFloat(float64(t)/1e6, 'f', 4, 64) }

// Measure runs the same frame-indexed experiments used by the interactive
// lab. Blank fields mean the metric does not apply or has not yet crossed.
func Measure(out io.Writer, suite string) error {
	return MeasureCache(out, suite, false)
}

// MeasureCache applies the same stimuli, seeds and reference to either policy.
func MeasureCache(out io.Writer, suite string, adaptive bool) error {
	return MeasureTraversal(out, suite, adaptive, false, "auto")
}

// MeasureTraversal can hold intersection code constant across solver modes.
func MeasureTraversal(out io.Writer, suite string, adaptive, spatial bool, traversal string) error {
	return MeasureWithOptions(out, suite, MeasureOptions{Adaptive: adaptive, Spatial: spatial, Traversal: traversal})
}

// MeasurePredictive runs Experiment 6 against the same study stimuli.
func MeasurePredictive(out io.Writer, suite, traversal string) error {
	return MeasureWithOptions(out, suite, MeasureOptions{Predictive: true, Traversal: traversal})
}

// MeasureOptions selects a policy and independent controls for the lab.
// The selected policy enables its dependencies. Empty controls mean auto.
type MeasureOptions struct {
	Speed, Temporal, Confidence, Localized, Guided             bool
	Visibility, Correction, Recovery, Simplified               bool
	Ranked, Uniform                                            bool
	Hold, Events                                               bool
	Adaptive, Spatial, Predictive, Selective, Direct, Pipeline bool
	Traversal, Bounds                                          string
}

func MeasureWithOptions(out io.Writer, suite string, opts MeasureOptions) error {
	direct := opts.Direct || opts.Pipeline || opts.Hold || opts.Events || opts.Ranked || opts.Uniform || opts.Speed || opts.Temporal || opts.Confidence || opts.Localized || opts.Guided || opts.Visibility || opts.Correction || opts.Recovery || opts.Simplified
	selective := opts.Selective || direct
	predictive := opts.Predictive || selective
	spatial := opts.Spatial || predictive
	bounds := boundsMode(opts.Bounds)
	if bounds == "auto" {
		bounds = boundsAuto
	}
	if bounds != boundsAuto && bounds != boundsOn && bounds != boundsOff {
		return fmt.Errorf("unknown brightness bounds %q", bounds)
	}
	if bounds != boundsAuto && !spatial {
		return fmt.Errorf("brightness overrides require spatial sampling or a later policy")
	}
	traversal := opts.Traversal
	if traversal == "" {
		traversal = "auto"
	}
	switch traversal {
	case "auto", "scalar":
	case "packed":
		if !packedSlabs {
			return fmt.Errorf("packed traversal unavailable for this build")
		}
	default:
		return fmt.Errorf("unknown traversal %q", traversal)
	}
	var configs []studyConfig
	if suite == "all" || suite == "convergence" {
		for scene := range scenes {
			for rays := 1; rays <= maxGather; rays *= 2 {
				configs = append(configs, studyConfig{kind: convergence, scene: scene, rays: rays})
			}
		}
	}
	if suite == "all" || suite == "response" {
		configs = append(configs, studyConfig{kind: response, rays: 4})
	}
	if suite == "all" || suite == "replay" {
		configs = append(configs, studyConfig{kind: replay, rays: 4})
	}
	if suite == "all" || suite == "scaling" {
		for _, cols := range columnCounts {
			configs = append(configs, studyConfig{kind: scaling, rays: 4, columns: cols})
		}
	}
	if len(configs) == 0 {
		return fmt.Errorf("unknown measurement suite %q", suite)
	}
	w := csv.NewWriter(out)
	if err := w.Write([]string{
		"experiment", "event", "columns", "rays_per_tile", "frame", "event_frame", "probe_count",
		"indirect_mae", "indirect_luminance", "progress", "t50", "t90", "t99",
		"tiles", "visible_requests", "resident", "evicted", "skipped_requests",
		"hemisphere_rays", "history_queries", "history_misses", "escapes", "positive_rays",
		"solver_bytes", "instrument_bytes", "cache_ms", "build_ms", "discovery_ms",
		"graph_mae", "graph_build_ms", "graph_relight_ms",
		"faint_positive_rays", "mean_tile_stddev", "peak_donor_share",
		"adaptive", "sampled_tiles", "rejected_histories",
		"spatial", "reused_tiles", "merged_addresses", "packed_traversal",
		"predictive", "predicted_intersections", "transport_samples", "direct_evaluations",
		"selective", "fallback_tiles", "brightness_bounds",
		"selective_direct", "geometry_skips", "blocker_skips",
		"pipeline", "residency_ms", "direct_ms", "gather_ms", "history_ms", "requests_ms", "resolve_ms",
		"hold", "events", "held", "event_sources", "event_woken",
		"uniform", "ranked", "fresh_budget", "schedule_ms", "speed", "temporal", "confidence", "localized", "guided", "visibility", "correction", "recovery", "simplified",
	}); err != nil {
		return err
	}
	n := strconv.Itoa
	for _, o := range configs {
		o.adaptive = opts.Adaptive || spatial
		o.selective = selective
		o.direct = direct
		switch {
		case opts.Simplified:
			o.simplified = true
		case opts.Recovery:
			o.recovery = true
		case opts.Correction:
			o.correction = true
		case opts.Visibility:
			o.visibility = true
		case opts.Guided:
			o.guided = true
		case opts.Localized:
			o.localized = true
		case opts.Confidence:
			o.confidence = true
		case opts.Temporal:
			o.temporal = true
		case opts.Speed:
			o.speed = true
		case opts.Ranked:
			o.ranked = true
		case opts.Uniform:
			o.uniform = true
		case opts.Events:
			o.events = true
		case opts.Hold:
			o.hold = true
		case opts.Pipeline:
			o.pipeline = true
		}
		o.bounds = bounds
		o.spatial = spatial
		o.predictive = predictive
		o.traversal = traversal
		m := newStudy(o)
		var graph *Lab
		var graphError scalar
		for {
			r := m.series[len(m.series)-1]
			row := []string{
				studyNames[o.kind], o.event(r.phase), n(o.columns * o.columns), n(o.rays), n(r.frame), n(r.update), n(len(m.points)),
				decimal(r.mae), decimal(r.brightness), "", "", "", "",
				n(r.slots), n(r.visible), n(r.active), n(r.evictions), n(r.dropped),
				n(r.traced), n(r.lookups), n(r.misses), n(r.escapes), n(r.positive),
				n(r.bytes), n(r.scratch), milliseconds(r.elapsed), milliseconds(r.build), milliseconds(r.discovery),
				"", "", "", n(r.faint), decimal(r.deviation), decimal(r.donorShare),
				strconv.FormatBool(o.adaptive), n(r.gathered), n(r.rejected),
				strconv.FormatBool(spatial), n(r.reused), n(r.merged), strconv.FormatBool(m.s.transport.accel.packets != nil),
				strconv.FormatBool(predictive), n(r.predicted), n(r.traced + r.predicted), n(r.directSamples),
				strconv.FormatBool(o.selective), n(r.fallbacks), strconv.FormatBool(m.c.clamp),
				strconv.FormatBool(o.direct), n(m.c.diagnostics.geometrySkips), n(m.c.diagnostics.blockerSkips),
				strconv.FormatBool(o.pipeline),
			}
			for _, duration := range r.stages {
				row = append(row, milliseconds(duration))
			}
			held, sent, woken := 0, 0, 0
			if h := m.c.hold; h != nil {
				held = h.held
			}
			if e := m.c.events; e != nil {
				sent, woken = e.sent, e.woken
			}
			row = append(row, strconv.FormatBool(o.hold), strconv.FormatBool(o.events), n(held), n(sent), n(woken))
			budget, cost := "", ""
			if q := m.c.schedule; q != nil && q.active {
				budget, cost = n(q.budget), milliseconds(q.elapsed)
			}
			row = append(row, strconv.FormatBool(o.uniform), strconv.FormatBool(o.ranked), budget, cost, strconv.FormatBool(o.speed), strconv.FormatBool(o.temporal), strconv.FormatBool(o.confidence), strconv.FormatBool(o.localized), strconv.FormatBool(o.guided), strconv.FormatBool(o.visibility), strconv.FormatBool(o.correction), strconv.FormatBool(o.recovery), strconv.FormatBool(o.simplified))
			if o.kind == response && r.phase > 0 && m.target > 0 {
				row[9] = decimal(r.progress)
				for i, t := range m.crossings[r.phase-1] {
					if t > 0 {
						row[10+i] = n(t)
					}
				}
			}
			if o.kind == replay {
				if r.update == 1 {
					opt, cam := o.pose(r.phase)
					if graph == nil || graph.opts.closed != opt.closed {
						graph = &Lab{solution: solve(opt), bounce: bounces, directLight: []vec{{}}}
						row[29] = milliseconds(graph.buildTime)
						row[30] = milliseconds(graph.solveTime)
					} else if graph.opts != opt {
						graph.opts = opt
						graph.relight(fixture(opt))
						row[30] = milliseconds(graph.solveTime)
					}
					graph.camera = cam
					graphError, _ = probeError(m.points, false, func(h hit) vec { return graph.estimate(0, h) })
				}
				row[28] = decimal(graphError)
			}
			if err := w.Write(row); err != nil {
				return err
			}
			if !m.next() {
				break
			}
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return err
		}
	}
	return nil
}

var columnCounts = []int{1, 4, 8, 12, 16}
