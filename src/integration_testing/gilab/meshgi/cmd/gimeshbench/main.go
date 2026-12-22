// Command gimeshbench measures the CPU transport paths from experiments 21–26.
// It does not create a renderer, upload buffers, or measure GPU frame time.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"time"

	"kaijuengine.com/integration_testing/gilab/meshgi"
	"kaijuengine.com/matrix"
)

func ms(t time.Duration) float64 { return float64(t) / float64(time.Millisecond) }

func main() {
	defaults := meshgi.DefaultConfig()
	input := flag.String("scene", "docs/examples/velvet/Content/models/Nocturne.glb", "path to Nocturne.glb")
	frames := flag.Int("frames", 120, "timed updates per phase")
	warm := flag.Int("warm", 32, "untimed stationary updates before each phase")
	repeats := flag.Int("repeat", 1, "repetitions of the three phases")
	workers := flag.Int("workers", 0, "GOMAXPROCS (0 uses runtime default)")
	spacing := flag.Float64("spacing", float64(defaults.Spacing), "surface sample spacing in metres")
	flag.IntVar(&defaults.Pages, "pages", defaults.Pages, "resident page budget")
	flag.IntVar(&defaults.Width, "width", defaults.Width, "discovery sample columns")
	flag.IntVar(&defaults.Height, "height", defaults.Height, "discovery sample rows")
	flag.IntVar(&defaults.Rays, "rays", defaults.Rays, "maximum hemisphere rays per active patch (1-16)")
	flag.BoolVar(&defaults.DisableHierarchy, "flat", false, "disable regional transport")
	flag.BoolVar(&defaults.Persistent, "persistent", false, "use Experiment 22 persistent transport")
	flag.BoolVar(&defaults.Energy, "energy", false, "use Experiment 23 energy-preserving transport")
	flag.BoolVar(&defaults.Differential, "differential", false, "use Experiment 24 persistent differential transport")
	flag.BoolVar(&defaults.Selective, "selective", false, "use Experiment 25 selective invalidation and sparse propagation")
	flag.BoolVar(&defaults.Indexed, "indexed", false, "use Experiment 26 spatially indexed ray dependencies and incremental visibility")
	flag.Parse()
	selected := 0
	for _, enabled := range []bool{defaults.DisableHierarchy, defaults.Persistent, defaults.Energy, defaults.Differential, defaults.Selective, defaults.Indexed} {
		if enabled {
			selected++
		}
	}
	if selected > 1 ||
		*frames < 1 || *frames > 1_000_000 || *warm < 0 || *repeats < 1 || *workers < 0 || defaults.Pages <= 0 ||
		defaults.Rays < 1 || defaults.Rays > 16 || defaults.Width <= 0 || defaults.Height <= 0 || !(matrix.Float(*spacing) > 0 && *spacing <= float64(matrix.FloatMax)) || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if *workers > 0 {
		runtime.GOMAXPROCS(*workers)
	}
	start := time.Now()
	scene, cam, light, _, err := meshgi.Demo(*input)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	build := time.Since(start)
	defaults.Spacing = matrix.Float(*spacing)
	fmt.Println("os,arch,go,workers,run,phase,triangles,instances,geometry_bytes,load_build_ms,solver_init_ms,lighting_bytes,page_limit,rays,spacing,width,height,hierarchy,warmup,updates,mean_ms,p50_ms,p95_ms,p99_ms,max_ms,discovery_ms,trace_ms,light_ms,peak_pages,peak_resident,peak_active,fresh,replayed,direct,evicted,dropped,persistent,warmup_light_discovery,light_discovery,camera_discovery,energy,differential,mean_transfer_regions,total_changed_sources,total_transfer_edges,total_corrected,total_rebuilt,selective,total_retained_links,total_invalidated_links,total_pruned,total_scanned_links,total_affected_jobs,indexed,total_ray_checks,total_ray_slots,total_camera_checks,index_bytes,total_index_fallbacks")
	times := make([]time.Duration, *frames)
	for run := 1; run <= *repeats; run++ {
		for _, phase := range []string{"stationary", "orbit", "relight"} {
			start = time.Now()
			s := meshgi.NewSolver(scene, defaults)
			initTime := time.Since(start)
			warmLightDiscovery := 0
			for range *warm {
				warmLightDiscovery += s.Update(cam, light).LightDiscovery
			}
			var totals meshgi.Stats
			for i := range *frames {
				angle := matrix.Float(2*math.Pi) * matrix.Float(i+1) / matrix.Float(*frames)
				view, lamp := cam, light
				switch phase {
				case "orbit":
					view.Eye[0] += 4.5 * matrix.Sin(angle)
					view.Eye[2] = 4.5 * matrix.Cos(angle)
				case "relight":
					lamp.Position[0] += 2 * matrix.Sin(angle)
				}
				st := s.Update(view, lamp)
				times[i] = st.Total
				totals.Total += st.Total
				totals.DiscoverTime += st.DiscoverTime
				totals.TraceTime += st.TraceTime
				totals.LightingTime += st.LightingTime
				totals.Bytes = max(totals.Bytes, st.Bytes)
				totals.Pages = max(totals.Pages, st.Pages)
				totals.Resident = max(totals.Resident, st.Resident)
				totals.Active = max(totals.Active, st.Active)
				totals.Fresh += st.Fresh
				totals.Replayed += st.Replayed
				totals.Direct += st.Direct
				totals.Evicted += st.Evicted
				totals.Dropped += st.Dropped
				totals.LightDiscovery += st.LightDiscovery
				totals.Discovery += st.Discovery
				totals.TransferRegions += st.TransferRegions
				totals.ChangedSources += st.ChangedSources
				totals.TransferEdges += st.TransferEdges
				totals.Corrected += st.Corrected
				totals.Rebuilt += st.Rebuilt
				totals.RetainedLinks += st.RetainedLinks
				totals.InvalidatedLinks += st.InvalidatedLinks
				totals.Pruned += st.Pruned
				totals.ScannedLinks += st.ScannedLinks
				totals.AffectedJobs += st.AffectedJobs
				totals.RayChecks += st.RayChecks
				totals.RaySlots += st.RaySlots
				totals.CameraChecks += st.CameraChecks
				totals.IndexBytes = max(totals.IndexBytes, st.IndexBytes)
				totals.IndexFallbacks += st.IndexFallbacks
			}
			slices.Sort(times)
			percentile := func(p int) float64 { return ms(times[(p*len(times)+99)/100-1]) }
			avg := func(d time.Duration) float64 { return ms(d) / float64(*frames) }
			fmt.Printf("%s,%s,%s,%d,%d,%s,%d,%d,%d,%.6f,%.6f,%d,%d,%d,%.6f,%d,%d,%t,%d,%d,%.6f,%.6f,%.6f,%.6f,%.6f,%.6f,%.6f,%.6f,%d,%d,%d,%d,%d,%d,%d,%d,%t,%d,%d,%d,%t,%t,%.6f,%d,%d,%d,%d,%t,%d,%d,%d,%d,%d,%t,%d,%d,%d,%d,%d\n",
				runtime.GOOS, runtime.GOARCH, runtime.Version(), runtime.GOMAXPROCS(0), run, phase, scene.Triangles, len(scene.Instances), scene.Bytes, ms(build), ms(initTime), totals.Bytes, defaults.Pages, defaults.Rays, defaults.Spacing, defaults.Width, defaults.Height, !defaults.DisableHierarchy, *warm, *frames,
				avg(totals.Total), percentile(50), percentile(95), percentile(99), percentile(100), avg(totals.DiscoverTime), avg(totals.TraceTime), avg(totals.LightingTime),
				totals.Pages, totals.Resident, totals.Active, totals.Fresh, totals.Replayed, totals.Direct, totals.Evicted, totals.Dropped, defaults.Persistent,
				warmLightDiscovery, totals.LightDiscovery, totals.Discovery, defaults.Energy, defaults.Differential,
				float64(totals.TransferRegions)/float64(*frames), totals.ChangedSources, totals.TransferEdges, totals.Corrected, totals.Rebuilt,
				defaults.Selective, totals.RetainedLinks, totals.InvalidatedLinks, totals.Pruned, totals.ScannedLinks, totals.AffectedJobs,
				defaults.Indexed, totals.RayChecks, totals.RaySlots, totals.CameraChecks, totals.IndexBytes, totals.IndexFallbacks)
		}
	}
}
