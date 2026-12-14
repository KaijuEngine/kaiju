package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type table struct {
	columns []string
	rows    [][]string
}

func newTable(header string) *table { return &table{columns: strings.Split(header, ",")} }
func (t *table) add(values ...any) {
	row := make([]string, len(values))
	for i, v := range values {
		row[i] = fmt.Sprint(v)
	}
	t.rows = append(t.rows, row)
}

func (t *table) write(path string) error {
	for i, row := range t.rows {
		if len(row) != len(t.columns) {
			return fmt.Errorf("%s: invalid column count in row %d", path, i)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	err = w.WriteAll(append([][]string{t.columns}, t.rows...))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func mean(values []float64) float64 {
	var sum float64
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func median(values []float64) float64 {
	a := slices.Sorted(slices.Values(values))
	return (a[len(a)/2] + a[(len(a)-1)/2]) / 2
}

func percentile(sorted []float64, p int) float64 { return sorted[(p*len(sorted)-1)/100] }

const metrics = "ThroughputFPS,IdleWallMedianMS,GPUP50MS,GPUP95MS,GPUP99MS,GPUMaxMS,GPUOver16_67MS,WallP50MS,WallP95MS,WallP99MS,WallMaxMS,WallOver16_67MS,RecordP99MS,MeanGPUMS,MeanOpaqueMS,MeanShadowMS,MeanCascade0MS,MeanCascade1MS,MeanCascade2MS"

func measure(r *report, mode string) []any {
	var gpu, wall, record, opaque, shadow []float64
	var cascades [3]float64
	for _, f := range r.Frames {
		g := f.GPU
		gpu = append(gpu, g.GPUMS)
		wall = append(wall, f.WallMS)
		record = append(record, g.RecordMS)
		opaque = append(opaque, g.OpaqueMS)
		shadow = append(shadow, g.shadows())
		for i, v := range g.ShadowMS {
			cascades[i] += v
		}
	}
	row := []any{1000 / mean(wall), r.Idle.MedianMS}
	for _, v := range [][]float64{gpu, wall} {
		slices.Sort(v)
		over := 0
		for _, t := range v {
			if t > 16.67 {
				over++
			}
		}
		row = append(row, percentile(v, 50), percentile(v, 95), percentile(v, 99), v[len(v)-1], over)
	}
	slices.Sort(record)
	row = append(row, percentile(record, 99), mean(gpu), mean(opaque), mean(shadow))
	for _, v := range cascades {
		row = append(row, v/float64(len(gpu)))
	}
	switch mode {
	case "foliage":
		for _, leg := range r.Legs {
			row = append(row, mean(opaque[leg.Start:leg.End]))
		}
	case "geometry":
		start := r.Legs[len(r.Legs)-1].Start
		var ret []float64
		for _, f := range r.Frames[start:] {
			ret = append(ret, f.GPU.GPUMS)
		}
		row = append(row, mean(opaque[start:]), mean(ret))
	}
	return row
}

type sweep map[job]*report

func loadSweep(mode, src, root string) (sweep, error) {
	// Verify the compiled artifacts as well as the per-run manifests.
	hashes := map[string]string{}
	var probes []string
	if mode == "geometry" {
		probes = geometryBuilds
	}
	if mode == "foliage" {
		probes = foliageProbes
	}
	seen := map[string]bool{}
	for _, name := range probes {
		path := filepath.Join(root, "build", name+".exe")
		if mode == "foliage" {
			path = filepath.Join(root, "probe-check", name+".spv")
		}
		h, err := digest(path)
		if err != nil {
			return nil, err
		}
		if seen[h] {
			return nil, fmt.Errorf("%s: duplicate probe artifact", path)
		}
		hashes[name], seen[h] = h, true
	}
	if mode == "foliage" {
		h, err := digest(filepath.Join(src, content, maskedSPV))
		if err != nil {
			return nil, err
		}
		if hashes["control"] != h {
			return nil, fmt.Errorf("stale foliage control")
		}
	}
	data := make(sweep)
	builds := map[bool]string{}
	reference := map[string]*report{}
	var setup *configuration
	for _, j := range jobs(mode) {
		dir := filepath.Join(root, j.name())
		var info launchInfo
		if err := readJSON(filepath.Join(dir, "launch.json"), &info); err != nil {
			return nil, err
		}
		r, err := readReport(dir, j)
		if err != nil {
			return nil, err
		}
		if setup != nil && r.configuration != *setup {
			return nil, fmt.Errorf("%s: mixed configuration", dir)
		}
		setup = &r.configuration
		if ref := reference[j.size]; ref != nil {
			if ref.CameraSHA256 != r.CameraSHA256 || mode != "resolutions" && !sameWorkload(ref, r, mode == "geometry") {
				return nil, fmt.Errorf("%s: mixed camera or workload", dir)
			}
		} else {
			reference[j.size] = r
		}
		if mode == "geometry" {
			if info.ExeSHA256 != hashes[j.probe] {
				return nil, fmt.Errorf("%s: wrong executable", dir)
			}
			if j.stats() {
				if err := checkCounters(j.probe, r, data[job{uhd, "control", "stats"}]); err != nil {
					return nil, err
				}
				if attributionBuild(j.probe) {
					name := "control"
					if j.probe == "cutattrib" {
						name = "cut"
					}
					ref := data[job{uhd, name, "stats"}]
					for i, f := range r.Frames {
						for _, camera := range []func(*statistics) counts{solidCamera, maskedCamera} {
							a, b := camera(f.GPU.Statistics), camera(ref.Frames[i].GPU.Statistics)
							if a.InputPrimitives != b.InputPrimitives || a.Clipping != b.Clipping {
								return nil, fmt.Errorf("%s: attribution changed geometry at pose %d", dir, i)
							}
						}
					}
				}
			}
		} else {
			// 8C archived timing and counter captures can use distinct binaries.
			key := mode == "foliage" && j.stats()
			if old := builds[key]; info.ExeSHA256 == "" || old != "" && old != info.ExeSHA256 {
				return nil, fmt.Errorf("%s: mixed executables", dir)
			}
			builds[key] = info.ExeSHA256
			if mode == "foliage" && info.ShaderSHA256 != hashes[j.probe] {
				return nil, fmt.Errorf("%s: incorrect shader", dir)
			}
		}
		data[j] = r
	}
	return data, nil
}

func resolutionTables(data sweep) (map[string]*table, error) {
	runs := newTable("Size,Trial," + metrics)
	poses := newTable("Size,Pose,GPUMS,WallMS,RecordMS,FenceMS,OpaqueMS,ShadowMS,Cascade0MS,Cascade1MS,Cascade2MS")
	poses.columns = append(poses.columns, invocationColumns()...)
	for _, size := range sizes {
		var timed []*report
		for _, trial := range []string{"r1", "r2", "r3"} {
			r := data[job{size, "", trial}]
			timed = append(timed, r)
			runs.add(append([]any{size, trial}, measure(r, "resolutions")...)...)
		}
		j := job{size, "", "stats"}
		counters, err := counterRows(data[j], j)
		if err != nil {
			return nil, err
		}
		for i, counts := range counters {
			var samples [9][]float64
			for _, r := range timed {
				g := r.Frames[i].GPU
				for k, v := range [...]float64{g.GPUMS, g.WallMS, g.RecordMS, g.FenceMS, g.OpaqueMS, g.shadows(), g.ShadowMS[0], g.ShadowMS[1], g.ShadowMS[2]} {
					samples[k] = append(samples[k], v)
				}
			}
			row := []any{size, i}
			for _, s := range samples {
				row = append(row, median(s))
			}
			poses.add(append(row, counts...)...)
		}
	}
	return map[string]*table{"runs": runs, "poses": poses}, nil
}

func probeTables(mode, root string, data sweep) (map[string]*table, error) {
	runs := newTable("Probe,Trial," + metrics)
	counters := newTable("Size,Probe,Pose")
	names := foliageProbes
	tables := map[string]*table{"runs": runs}
	if mode == "geometry" {
		names = geometryProbes
		runs.columns = append(runs.columns, "ReturnOpaqueMS", "ReturnGPUMS")
		counters = newTable("Probe,Pose,InputPrimitives,Vertex,Clipping,Fragment,SolidInputPrimitives,SolidVertex,SolidClipping,SolidFragment,PrepareMS,VirtualMS,EarlyMS,DepthMS,CullMS,LateMS")
		tables["bands"] = newTable("Probe,Prototype,Name,Section,Band,MinPixels,MaxPixels,InputPrimitives,Vertex,Clipping,Fragment,EstClippedAway,EstUnderQuarterPixel,EstUnderPixel,EstNoCenter,Sampled,Placements,Vertices")
		tables["nonpaged"] = newTable("Probe,Pose,InputPrimitives,Vertex,Clipping,Fragment")
	} else {
		for _, leg := range data[job{uhd, "control", "r1"}].Legs {
			runs.columns = append(runs.columns, leg.Name+"OpaqueMS")
		}
		counters.columns = append(counters.columns, invocationColumns()...)
	}
	tables["counters"] = counters
	times := map[string][][]float64{}
	for _, j := range jobs(mode) {
		r := data[j]
		if !j.stats() {
			runs.add(append([]any{j.probe, j.trial}, measure(r, mode)...)...)
			opaque := make([]float64, len(r.Frames))
			for i, f := range r.Frames {
				opaque[i] = f.GPU.OpaqueMS
			}
			times[j.probe] = append(times[j.probe], opaque)
			continue
		}
		if mode == "foliage" {
			rows, err := counterRows(r, j)
			if err != nil {
				return nil, err
			}
			for i, row := range rows {
				counters.add(append([]any{j.size, j.probe, i}, row...)...)
			}
			continue
		}
		if attributionBuild(j.probe) {
			var rows []drawSample
			if err := readJSON(filepath.Join(root, j.name(), "camera-geometry.json"), &rows); err != nil {
				return nil, err
			}
			if err := appendAttribution(j.probe, rows, r.Frames, tables["bands"], tables["nonpaged"]); err != nil {
				return nil, err
			}
		}
		for i, f := range r.Frames {
			g := f.GPU
			s := g.OpaqueStages
			if s == nil || s.EarlyMS <= 0 || s.VirtualMS <= 0 {
				return nil, fmt.Errorf("%s: missing opaque checkpoints at pose %d", j.name(), i)
			}
			a, b := maskedCamera(g.Statistics), solidCamera(g.Statistics)
			counters.add(j.probe, i, a.InputPrimitives, a.Vertex, a.Clipping, a.Fragment, b.InputPrimitives, b.Vertex, b.Clipping, b.Fragment,
				s.PrepareMS, s.VirtualMS, s.EarlyMS, s.DepthMS, s.CullMS, s.LateMS)
		}
	}
	poses := newTable("Pose," + strings.Join(names, ","))
	for i := range times["control"][0] {
		row := []any{i}
		for _, name := range names {
			var v []float64
			for _, trial := range times[name] {
				v = append(v, trial[i])
			}
			row = append(row, median(v))
		}
		poses.add(row...)
	}
	tables["opaque_ms"] = poses
	for _, name := range names {
		var savings []float64
		fmt.Printf("%s opaque ms", name)
		for i, t := range times[name] {
			fmt.Printf(" %.3f", mean(t))
			savings = append(savings, mean(times["control"][i])-mean(t))
		}
		if mode == "foliage" {
			fmt.Printf(" median paired saving %.3f", median(savings))
		}
		fmt.Println()
	}
	return tables, nil
}

func summarize(mode, src, root, out string) error {
	var tables map[string]*table
	var err error
	if mode == "spatial" {
		tables, err = spatialTables(root)
	} else if data, loadErr := loadSweep(mode, src, root); loadErr != nil {
		return loadErr
	} else if mode == "resolutions" {
		tables, err = resolutionTables(data)
	} else {
		tables, err = probeTables(mode, root, data)
	}
	if err != nil {
		return err
	}
	if err = os.MkdirAll(out, 0755); err != nil {
		return err
	}
	for name, t := range tables {
		if err = t.write(filepath.Join(out, name+".csv")); err != nil {
			return err
		}
	}
	return nil
}
