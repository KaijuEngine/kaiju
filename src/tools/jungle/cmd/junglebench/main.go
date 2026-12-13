// Command junglebench verifies the extraction and measures CPU visibility and cooking.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"os"
	"runtime"
	"time"

	"kaijuengine.com/tools/jungle"
)

type result struct {
	SourceSHA256, GoVersion, Platform string
	Totals                            jungle.Totals
	IndexMS                           float64
	Idle, Dolly                       jungle.Measurement
	TreeBuildMS                       float64
	TreeIdle, TreeDolly               jungle.Measurement
	Static                            jungle.StaticReport
	Terrain                           jungle.TerrainReport
	Foliage                           jungle.FoliageReport
	First, Peak                       jungle.Visibility
}

func main() {
	root := flag.String("scene", os.Getenv("KAIJU_JUNGLE"), "extracted dataset directory")
	loops := flag.Int("loops", 1, "repetitions of the 120-pose path")
	verifyAll := flag.Bool("verify-all-ids", false, "compare every pose's batched placement IDs to a brute-force scan (default every 30th pose)")
	output := flag.String("out", "", "optional JSON report file")
	flag.Parse()
	if *root == "" || *loops < 1 {
		flag.Usage()
		os.Exit(2)
	}
	s, err := jungle.Open(*root)
	if err != nil {
		log.Fatal(err)
	}
	// A viewport-only export loses nearly all scatter. Pin this fixture's census
	// independently of the exporter and the manifest.
	want := jungle.Totals{Instances: 8653286, Prototypes: 342, Triangles: 15756794, Expanded: 1105655509989, Cells: 87909}
	if s.Totals != want || len(s.Camera.Path) != 120 || len(s.Materials) != 317 || s.CellSize != 32 {
		log.Fatalf("unexpected Jungle Ruins dataset %+v", s.Totals)
	}
	if err = s.Verify(); err != nil {
		log.Fatal(err)
	}
	start := time.Now()
	idx, err := s.Index()
	if err != nil {
		log.Fatal(err)
	}
	report := result{SourceSHA256: s.SourceSHA256, GoVersion: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH, Totals: s.Totals, IndexMS: float64(time.Since(start)) / 1e6}
	for frame := 0; frame < len(s.Camera.Path); frame += 30 {
		f := s.Camera.Frustum(frame)
		a, b := idx.Cull(s, f, true), idx.Cull(s, f, false)
		if a.Visible == 0 || a.Visible != b.Visible || a.Triangles != b.Triangles {
			log.Fatalf("frame %d cell culling mismatch %+v vs %+v", frame, a, b)
		}
		if frame == 0 {
			report.First = a
		}
	}
	start = time.Now()
	tree := idx.Tree(s)
	report.TreeBuildMS = float64(time.Since(start)) / 1e6
	n := len(s.Camera.Path) * *loops
	expected := make([]jungle.Visibility, len(s.Camera.Path))
	for pass, target := range []*jungle.Measurement{&report.Idle, &report.Dolly, &report.TreeIdle, &report.TreeDolly} {
		samples := make([]time.Duration, n)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for i := range n {
			start := time.Now()
			frame := i * (pass % 2) % len(expected)
			f := s.Camera.Frustum(frame)
			var v jungle.Visibility
			if pass < 2 {
				v = idx.Cull(s, f, true)
				expected[frame] = v
			} else {
				v.Visible, v.Triangles = tree.Count(s, f)
				if v.Visible != expected[frame].Visible || v.Triangles != expected[frame].Triangles {
					log.Fatalf("tree mismatch at %d: %+v vs %+v", frame, v, expected[frame])
				}
			}
			samples[i] = time.Since(start)
			if v.Visible > report.Peak.Visible {
				report.Peak = v
			}
		}
		runtime.ReadMemStats(&after)
		*target = jungle.Summarize(samples, before, after)
	}
	report.Static, err = idx.BenchmarkStatic(s, expected, *loops, *verifyAll)
	if err != nil {
		log.Fatal(err)
	}
	report.Terrain, err = s.TerrainCuts()
	if err != nil {
		log.Fatal(err)
	}
	report.Foliage, err = s.FoliageCuts()
	if err != nil {
		log.Fatal(err)
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	data = append(data, '\n')
	if *output != "" {
		if err = os.WriteFile(*output, data, 0644); err != nil {
			log.Fatal(err)
		}
	}
	if _, err = os.Stdout.Write(data); err != nil {
		log.Fatal(err)
	}
}
