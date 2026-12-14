package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"kaijuengine.com/tools/jungle"
)

// Each executable reads its own raw editor assets from the working directory.
// Snapshot both trees so a run never rewrites either checkout or accidentally
// pairs the baseline binary with the candidate's compute shaders.
func prepareSpatial(src, root, candidate, baseline string) error {
	for _, build := range []struct{ probe, src, exe string }{
		{"base", filepath.Join(baseline, "src"), filepath.Join(baseline, "kaijuengine.com.exe")},
		{"spatial", src, candidate},
	} {
		if err := requireRawSource(build.exe); err != nil {
			return err
		}
		if err := copySpatialContent(build.src, filepath.Join(root, build.probe)); err != nil {
			return err
		}
	}
	return nil
}

func copySpatialContent(src, cwd string) error {
	source := filepath.Join(src, content)
	for _, shader := range []string{"scene_cells_ids.comp.spv", "scene_cells_ids_hiz.comp.spv"} {
		if _, err := os.Stat(filepath.Join(source, "renderer", "spv", shader)); err != nil {
			return err
		}
	}
	return os.CopyFS(filepath.Join(cwd, "src", content), os.DirFS(source))
}

// Splitting sections can change placement lists and dispatch counts, even
// when every pose stages the same scene and submits the same shadow geometry.
// Check the physical workload within each build and the common inputs across
// builds. checkCounters compares the solid camera and shadow primitive counts.
func sameSpatialInputs(a, b *report) bool {
	if a.configuration != b.configuration || a.CameraSHA256 != b.CameraSHA256 ||
		!slices.Equal(a.Legs, b.Legs) || !slices.Equal(a.Checks, b.Checks) {
		return false
	}
	return slices.EqualFunc(a.Frames, b.Frames, func(x, y frame) bool {
		p, q := x.Placements, y.Placements
		p.ListBytes, p.ArenaBytes = q.ListBytes, q.ArenaBytes
		p.VisibilityDispatches, p.SharedDispatches = q.VisibilityDispatches, q.SharedDispatches
		return x.Staged == y.Staged && x.Streaming == y.Streaming &&
			p == q && x.GPU.FullCascades == y.GPU.FullCascades && x.GPU.Pages == y.GPU.Pages &&
			x.GPU.ShadowDispatches == y.GPU.ShadowDispatches
	})
}

// spatialTables compares ordinary 4K builds. Each build has three timed
// traversals and a separate counter capture. Never include instrumented
// timings in the per-leg means or medians.
func spatialTables(root string) (map[string]*table, error) {
	runs := newTable("Probe,Trial,Leg,Frames,MeanGPUMS,MeanOpaqueMS,MeanShadowMS,MeanWallMS")
	summary := newTable("Probe,Leg,Frames,MedianMeanGPUMS,MedianMeanOpaqueMS,MedianMeanShadowMS,MedianMeanWallMS,MeanMaskedInputPrimitives,MeanMaskedVertex,MeanMaskedClipping,MeanMaskedFragment")
	counters := newTable("Probe,Pose,MaskedInputPrimitives,MaskedVertex,MaskedClipping,MaskedFragment")
	var base *report
	for _, probe := range []string{"base", "spatial"} {
		var exeHash string
		var stats *report
		var timed []*report
		for _, trial := range []string{"stats", "r1", "r2", "r3"} {
			j := job{uhd, probe, trial}
			dir := filepath.Join(root, j.name())
			r, err := readReport(dir, j)
			if err != nil {
				return nil, err
			}
			// Standalone traversal reports can be summarized without launch
			// manifests. If present, require one executable for all four runs.
			var info launchInfo
			if err := readJSON(filepath.Join(dir, "launch.json"), &info); err != nil {
				if !os.IsNotExist(err) {
					return nil, err
				}
			} else if info.ExeSHA256 == "" {
				return nil, fmt.Errorf("%s: missing executable digest", dir)
			}
			if stats != nil && info.ExeSHA256 != exeHash {
				return nil, fmt.Errorf("%s: mixed executables or missing launch manifest", dir)
			}
			exeHash = info.ExeSHA256
			if base != nil && !sameSpatialInputs(base, r) {
				return nil, fmt.Errorf("%s: mixed configuration, camera or workload", dir)
			}
			if !j.stats() {
				if !sameWorkload(stats, r, true) {
					return nil, fmt.Errorf("%s: workload differs from %s-stats", dir, probe)
				}
				timed = append(timed, r)
				continue
			}
			if err := checkCounters(probe, r, base); err != nil {
				return nil, err
			}
			stats = r
			if base == nil {
				base = r
			}
			for _, f := range r.Frames {
				c := maskedCamera(f.GPU.Statistics)
				counters.add(probe, f.Pose, c.InputPrimitives, c.Vertex, c.Clipping, c.Fragment)
			}
		}
		legs := append([]jungle.TraversalLeg{{Name: "all", End: len(base.Frames)}}, base.Legs...)
		for _, leg := range legs {
			var gpu, opaque, shadow, wall []float64
			n := float64(leg.End - leg.Start)
			for i, r := range timed {
				var g, o, s, w float64
				for _, f := range r.Frames[leg.Start:leg.End] {
					g += f.GPU.GPUMS
					o += f.GPU.OpaqueMS
					s += f.GPU.shadows()
					w += f.WallMS
				}
				gpu, opaque = append(gpu, g/n), append(opaque, o/n)
				shadow, wall = append(shadow, s/n), append(wall, w/n)
				runs.add(probe, fmt.Sprintf("r%d", i+1), leg.Name, n, g/n, o/n, s/n, w/n)
			}
			var total counts
			for _, f := range stats.Frames[leg.Start:leg.End] {
				total = total.Add(maskedCamera(f.GPU.Statistics))
			}
			summary.add(probe, leg.Name, n, median(gpu), median(opaque), median(shadow), median(wall),
				float64(total.InputPrimitives)/n, float64(total.Vertex)/n, float64(total.Clipping)/n, float64(total.Fragment)/n)
		}
	}
	return map[string]*table{"runs": runs, "summary": summary, "counters": counters}, nil
}
