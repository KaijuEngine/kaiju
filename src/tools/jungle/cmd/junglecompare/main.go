// Command junglecompare compares balanced sets of jungle-scene timing reports.
// Group by the recorded policy, independent of file or launch order.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	"kaijuengine.com/rendering"
	"kaijuengine.com/tools/jungle"
)

// Only the tested policy may vary. Include both the requested settings and
// independent opening counts to catch accidentally changed scene staging.
type setup struct {
	SourceSHA256, SceneSHA256, CameraSHA256, GoVersion, GPUName                            string
	DriverVersion                                                                          uint32
	Width, Height, Warmup, GOMAXPROCS                                                      int
	RenderThread, Validation, Ranges, SplitInstances                                       bool
	Source                                                                                 jungle.Totals
	Sky                                                                                    rendering.SkyEnvironment
	IndirectLighting                                                                       rendering.IndirectLighting
	ClusteredLighting, TemporalAA                                                          bool
	ShadowMode                                                                             string
	SurfacePlacements, StagedPlacements, VirtualSections, InstanceSections, MaskedSections int
	OpeningInstances, OpeningSectionInstances                                              int
}

type gpu struct {
	Supported              bool
	Samples, DroppedPasses int
	MedianMS, P95MS        float64
	PassMedianMS           map[string]float64
}

type decisions struct{ Splits, Bypasses, Probes uint64 }

type report struct {
	setup
	OcclusionMode                     string
	PipelineStatistics                string
	MaskedPrepass                     string
	MaskedPrepassSections             int
	MaskedShading, VegetationOrdering bool
	Idle, Path                        jungle.Measurement
	IdleGPU, PathGPU                  gpu
	IdleDepth, PathDepth              decisions
	IdleGeometry, PathGeometry        struct{ Static rendering.StaticInstanceStats }
}

func readReport(path string) (report, error) {
	var r report
	data, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return r, err
	}
	// Older captures predate the opt-in pipeline queries. Their timings
	// remain comparable to runs with those queries disabled.
	if r.PipelineStatistics != "" && r.PipelineStatistics != "disabled" {
		return r, fmt.Errorf("use timing captures with KAIJU_GPU_STATS=0")
	}
	// A missing boolean in an older capture must not pass as an explicit false.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return r, err
	}
	for _, f := range reflect.VisibleFields(reflect.TypeFor[setup]()) {
		if v := fields[f.Name]; v == nil || string(v) == "null" {
			return r, fmt.Errorf("missing setting %s", f.Name)
		}
	}
	// Older controls have neither toggle. A partial pair could misclassify
	// a combined run as one of the single-feature candidates.
	_, hasShading := fields["MaskedShading"]
	_, hasOrdering := fields["VegetationOrdering"]
	if hasShading != hasOrdering || string(fields["MaskedShading"]) == "null" || string(fields["VegetationOrdering"]) == "null" {
		return r, fmt.Errorf("missing vegetation setting")
	}
	// A partial capture without heap counters cannot demonstrate zero allocations.
	for _, name := range []string{"Idle", "Path"} {
		var counters struct{ TotalMallocs, TotalBytes *uint64 }
		if json.Unmarshal(fields[name], &counters) != nil || counters.TotalMallocs == nil || counters.TotalBytes == nil {
			return r, fmt.Errorf("%s: missing heap counters", name)
		}
		var d struct{ Splits, Bypasses, Probes *uint64 }
		if json.Unmarshal(fields[name+"Depth"], &d) != nil || d.Splits == nil || d.Bypasses == nil || d.Probes == nil {
			return r, fmt.Errorf("%s: missing depth decisions", name)
		}
		if hasShading {
			var geometry struct {
				Static struct{ MaskedOrderedDraws, MaskedReorderedDraws, MaskedSpecializedDraws *int }
			}
			if json.Unmarshal(fields[name+"Geometry"], &geometry) != nil ||
				geometry.Static.MaskedOrderedDraws == nil || geometry.Static.MaskedReorderedDraws == nil ||
				geometry.Static.MaskedSpecializedDraws == nil {
				return r, fmt.Errorf("%s: missing vegetation draw counters", name)
			}
		}
	}
	if r.SourceSHA256 == "" || r.SceneSHA256 == "" || r.CameraSHA256 == "" || r.GPUName == "" ||
		r.Width <= 0 || r.Height <= 0 || r.Warmup <= 0 || r.MaskedSections <= 0 {
		return r, fmt.Errorf("incomplete scene or device settings")
	}
	if r.Idle.TotalMallocs != 0 || r.Idle.TotalBytes != 0 {
		return r, fmt.Errorf("idle allocated %d objects, %d bytes", r.Idle.TotalMallocs, r.Idle.TotalBytes)
	}
	s := r.IdleGeometry.Static
	if s.Visible <= 0 || s.Occluded < 0 || s.Visible+s.Occluded != r.OpeningSectionInstances ||
		(r.OcclusionMode == "off" && s.Occluded != 0) {
		return r, fmt.Errorf("invalid opening visibility")
	}
	if err := r.check("idle", 360, r.Idle, r.IdleGPU, r.IdleDepth); err != nil {
		return r, err
	}
	return r, r.check("path", 120, r.Path, r.PathGPU, r.PathDepth)
}

func (r *report) check(name string, frames int, wall jungle.Measurement, g gpu, d decisions) error {
	if wall.Frames != frames || wall.MedianMS <= 0 || wall.P95MS < wall.MedianMS ||
		wall.P99MS < wall.P95MS || wall.P999MS < wall.P99MS {
		return fmt.Errorf("%s: incomplete wall timings", name)
	}
	// The producer trims eight frames at each end and deduplicates GPU slots.
	// Require at least 90% coverage so sparse feedback cannot dominate a run.
	if !g.Supported || g.Samples*10 < (frames-16)*9 || g.Samples > frames-16 || g.DroppedPasses != 0 ||
		g.MedianMS <= 0 || g.P95MS < g.MedianMS || g.PassMedianMS["opaque"] <= 0 ||
		(r.TemporalAA && g.PassMedianMS["temporal"] <= 0) {
		return fmt.Errorf("%s: incomplete GPU timings", name)
	}
	switch r.OcclusionMode {
	case "off":
		if d == (decisions{}) {
			return nil
		}
	case "current":
		if d.Splits == uint64(frames) && d.Bypasses == 0 && d.Probes == 0 {
			return nil
		}
	case "adaptive":
		if d.Splits <= uint64(frames) && d.Bypasses == uint64(frames)-d.Splits && d.Probes <= d.Splits {
			return nil
		}
	}
	return fmt.Errorf("%s: unexpected depth decisions %+v for mode %q", name, d, r.OcclusionMode)
}

// Each launch contributes one value per statistic. Medians of launch p95s
// describe repeatability, not the p95 of pooled frames. Negative deltas win.
type metric struct{ MinMS, MedianMS, MaxMS, DeltaPercent float64 }

func summarize(values []float64, control metric) metric {
	slices.Sort(values)
	n := len(values)
	m := metric{MinMS: values[0], MedianMS: (values[(n-1)/2] + values[n/2]) / 2, MaxMS: values[n-1]}
	if control.MedianMS > 0 {
		m.DeltaPercent = 100 * (m.MedianMS/control.MedianMS - 1)
	}
	return m
}

type interval struct {
	GPUMedian, GPUP95, OpaqueMedian, WallMedian, WallP95, WallP99, WallP999 metric
	MinGPUSamples, MaxGPUSamples                                            int
	MaxMallocs, MaxBytes                                                    uint64
	DepthTotals                                                             decisions
}

func aggregate(runs []report, moving bool, control interval) interval {
	var out interval
	var gpuMedian, gpuP95, opaque, wallMedian, wallP95, wallP99, wallP999 []float64
	for i, r := range runs {
		w, g, d := r.Idle, r.IdleGPU, r.IdleDepth
		if moving {
			w, g, d = r.Path, r.PathGPU, r.PathDepth
		}
		gpuMedian = append(gpuMedian, g.MedianMS)
		gpuP95 = append(gpuP95, g.P95MS)
		opaque = append(opaque, g.PassMedianMS["opaque"])
		wallMedian = append(wallMedian, w.MedianMS)
		wallP95 = append(wallP95, w.P95MS)
		wallP99 = append(wallP99, w.P99MS)
		wallP999 = append(wallP999, w.P999MS)
		if i == 0 || g.Samples < out.MinGPUSamples {
			out.MinGPUSamples = g.Samples
		}
		out.MaxGPUSamples = max(out.MaxGPUSamples, g.Samples)
		out.MaxMallocs = max(out.MaxMallocs, w.TotalMallocs)
		out.MaxBytes = max(out.MaxBytes, w.TotalBytes)
		out.DepthTotals.Splits += d.Splits
		out.DepthTotals.Bypasses += d.Bypasses
		out.DepthTotals.Probes += d.Probes
	}
	out.GPUMedian = summarize(gpuMedian, control.GPUMedian)
	out.GPUP95 = summarize(gpuP95, control.GPUP95)
	out.OpaqueMedian = summarize(opaque, control.OpaqueMedian)
	out.WallMedian = summarize(wallMedian, control.WallMedian)
	out.WallP95 = summarize(wallP95, control.WallP95)
	out.WallP99 = summarize(wallP99, control.WallP99)
	out.WallP999 = summarize(wallP999, control.WallP999)
	return out
}

type mode struct {
	Runs       []string
	Idle, Path interval
}

type experiment string

const (
	occlusion  experiment = "occlusion"
	masked     experiment = "masked"
	vegetation experiment = "vegetation"
)

func (e experiment) modes() []string {
	switch e {
	case vegetation:
		return []string{"off", "shading", "ordering", "both"}
	case masked:
		return []string{"off", "selective", "all"}
	default:
		return []string{"off", "current", "adaptive"}
	}
}

func (e experiment) mode(r report) (string, error) {
	prepass := r.MaskedPrepass
	if prepass == "" { // Captures from before the prepass.
		prepass = "off"
	}
	on := prepass != "off"
	if (r.MaskedPrepassSections > 0) != on || (r.IdleGeometry.Static.MaskedDepthDraws > 0) != on ||
		(r.PathGeometry.Static.MaskedDepthDraws > 0) != on {
		return "", fmt.Errorf("masked depth draws inconsistent with %q", prepass)
	}
	for _, s := range [...]rendering.StaticInstanceStats{r.IdleGeometry.Static, r.PathGeometry.Static} {
		if s.MaskedReorderedDraws < 0 || s.MaskedReorderedDraws > s.MaskedOrderedDraws ||
			(s.MaskedReorderedDraws > 0) != r.VegetationOrdering {
			return "", fmt.Errorf("ordering %t moved %d of %d vegetation draws", r.VegetationOrdering,
				s.MaskedReorderedDraws, s.MaskedOrderedDraws)
		}
		if s.MaskedOrderedDraws < 0 || s.MaskedSpecializedDraws < 0 ||
			(s.MaskedOrderedDraws > 0) != r.VegetationOrdering || (s.MaskedSpecializedDraws > 0) != r.MaskedShading {
			return "", fmt.Errorf("vegetation draws inconsistent with shading %t and ordering %t", r.MaskedShading, r.VegetationOrdering)
		}
	}
	if e != vegetation && (r.MaskedShading || r.VegetationOrdering) {
		return "", fmt.Errorf("use -vegetation to compare shading and ordering captures")
	}
	if e != masked && on {
		return "", fmt.Errorf("use -masked to compare masked prepass captures")
	}
	if e == occlusion {
		return r.OcclusionMode, nil
	}
	if r.OcclusionMode != "adaptive" {
		return "", fmt.Errorf("expected adaptive occlusion")
	}
	if r.Path.TotalMallocs != 0 || r.Path.TotalBytes != 0 {
		return "", fmt.Errorf("moving path allocated %d objects, %d bytes", r.Path.TotalMallocs, r.Path.TotalBytes)
	}
	s := r.IdleGeometry.Static
	if s.MaskedInstances <= 0 || s.MaskedInstances > s.Visible ||
		s.MaskedTriangles <= 0 || s.MaskedTriangles > s.Triangles {
		return "", fmt.Errorf("missing or inconsistent opening masked geometry")
	}
	if e == masked {
		if !slices.Contains(e.modes(), prepass) {
			return "", fmt.Errorf("expected off, selective or all prepass")
		}
		return prepass, nil
	}
	switch {
	case r.MaskedShading && r.VegetationOrdering:
		return "both", nil
	case r.MaskedShading:
		return "shading", nil
	case r.VegetationOrdering:
		return "ordering", nil
	default:
		return "off", nil
	}
}

type comparison struct {
	Experiment experiment
	Control    string
	Setup      setup
	Modes      map[string]mode
}

func (e experiment) compare(paths []string) (comparison, error) {
	out := comparison{Experiment: e, Control: "off", Modes: make(map[string]mode)}
	groups := make(map[string][]report)
	var inputs []os.FileInfo
	var opening rendering.StaticInstanceStats
	for i, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return out, err
		}
		for _, prev := range inputs {
			if os.SameFile(info, prev) {
				return out, fmt.Errorf("duplicate report %s", path)
			}
		}
		inputs = append(inputs, info)
		r, err := readReport(path)
		if err != nil {
			return out, fmt.Errorf("%s: %w", path, err)
		}
		if i == 0 {
			out.Setup = r.setup
			opening = r.IdleGeometry.Static
		} else {
			a, b := reflect.ValueOf(out.Setup), reflect.ValueOf(r.setup)
			for j := range a.NumField() {
				if !a.Field(j).Equal(b.Field(j)) {
					return out, fmt.Errorf("%s: %s differs from %s", path, a.Type().Field(j).Name, paths[0])
				}
			}
		}
		m, err := e.mode(r)
		if err != nil {
			return out, fmt.Errorf("%s: %w", path, err)
		}
		if s := r.IdleGeometry.Static; e != occlusion && (s.Visible != opening.Visible || s.Triangles != opening.Triangles ||
			s.MaskedTriangles != opening.MaskedTriangles || s.MaskedInstances != opening.MaskedInstances) {
			return out, fmt.Errorf("%s: opening geometry differs from %s", path, paths[0])
		}
		groups[m] = append(groups[m], r)
		out.Modes[m] = mode{Runs: append(out.Modes[m].Runs, path)}
	}
	n := len(groups[out.Control])
	if n == 0 || len(groups) < 2 {
		return out, fmt.Errorf("need an off control and at least one candidate mode")
	}
	for _, name := range e.modes() {
		runs := groups[name]
		if len(runs) == 0 {
			continue
		}
		if len(runs) != n {
			return out, fmt.Errorf("unbalanced launches: %d off vs %d %s", n, len(runs), name)
		}
		m := out.Modes[name]
		m.Idle = aggregate(runs, false, out.Modes[out.Control].Idle)
		m.Path = aggregate(runs, true, out.Modes[out.Control].Path)
		out.Modes[name] = m
	}
	return out, nil
}

func main() {
	output := flag.String("out", "", "optional JSON summary file")
	engine := flag.String("run", "", "launch this Kaiju executable from its own directory for one round per policy")
	dir := flag.String("dir", "", "new run directory for -run (required)")
	pyramid := flag.Bool("pyramid", false, "compare the Kaiju and Godot isolated pyramid output directories")
	prepass := flag.Bool("masked", false, "compare masked depth prepass modes with adaptive occlusion fixed")
	plants := flag.Bool("vegetation", false, "compare masked shading and front-to-back ordering with adaptive occlusion and no prepass")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: junglecompare [-out summary.json] off.json current.json [adaptive.json ...]")
		fmt.Fprintln(os.Stderr, "   or: junglecompare -masked off.json selective.json [all.json ...]")
		fmt.Fprintln(os.Stderr, "   or: junglecompare -vegetation off.json shading.json ordering.json both.json")
		fmt.Fprintln(os.Stderr, "   or: junglecompare -run ../kaijuengine.com.exe -dir ../.cache/jungle-runs")
		fmt.Fprintln(os.Stderr, "   or: junglecompare -pyramid <Kaiju directory> <Godot directory>")
		flag.PrintDefaults()
	}
	flag.Parse()
	paths := flag.Args()
	e := occlusion
	if *prepass && *plants {
		flag.Usage()
		os.Exit(2)
	}
	if *prepass {
		e = masked
	} else if *plants {
		e = vegetation
	}
	if *pyramid {
		if len(paths) != 2 || *dir != "" || *engine != "" || e != occlusion {
			flag.Usage()
			os.Exit(2)
		}
		result, err := comparePyramid(paths[0], paths[1])
		if err != nil {
			log.Fatal(err)
		}
		writeResult(*output, result)
		return
	}
	if *engine != "" && *dir != "" && len(paths) == 0 {
		var err error
		paths, err = e.capture(*engine, *dir, os.Getenv("KAIJU_JUNGLE"))
		if err != nil {
			log.Fatal(err)
		}
		if *output == "" {
			*output = filepath.Join(*dir, "summary.json")
		}
	} else if *engine != "" || *dir != "" || len(paths) < 2 {
		flag.Usage()
		os.Exit(2)
	}
	result, err := e.compare(paths)
	if err != nil {
		log.Fatal(err)
	}
	writeResult(*output, result)
}

func writeResult(output string, result any) {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	data = append(data, '\n')
	if output != "" {
		if err := os.WriteFile(output, data, 0644); err != nil {
			log.Fatal(err)
		}
	}
	if _, err := os.Stdout.Write(data); err != nil {
		log.Fatal(err)
	}
}
