package meshgi

import (
	"testing"
	"time"
)

// BenchmarkSelectiveRefit separates geometry preparation, tracing plus
// differential work, and the fine gather. Reverse direction every 64
// updates, moving the same instance through the same 2.5 m as TestMeshGallery.
// Run with -benchtime=256x (two full cycles) or longer for a CPU profile.
func BenchmarkSelectiveRefit(b *testing.B) {
	for _, mode := range []string{"e24", "bypass25", "e25"} {
		b.Run(mode, func(b *testing.B) {
			scene, c, l, cfg, err := Demo(benchmarkGallery())
			if err != nil {
				b.Fatal(err)
			}
			mover := -1
			for i, p := range scene.Instances {
				if p.Mesh.Name == "Sentry" {
					mover = i
					break
				}
			}
			if mover < 0 {
				b.Fatal("missing Sentry")
			}
			original := scene.Instances[mover].Transform
			cfg.Differential = mode == "e24"
			cfg.Selective = mode != "e24"
			cfg.DisableDifferentialCorrection = mode == "bypass25"
			s := NewSolver(scene, cfg)
			for range 64 {
				s.Update(c, l)
			}
			var prepare, trace, gather time.Duration
			var kept, removed, edges, fresh, replay, direct int
			n := 0
			b.ReportAllocs()
			for b.Loop() {
				n++
				tr := original
				x := n % 128
				tr.Translate(vec{-2.5 * scalar(min(x, 128-x)) / 64, 0, 0})
				if err := scene.SetTransform(mover, tr); err != nil {
					b.Fatal(err)
				}
				r := s.Update(c, l)
				prepare += r.DiscoverTime
				trace += r.TraceTime
				gather += r.LightingTime
				kept += r.RetainedLinks
				removed += r.InvalidatedLinks
				edges += r.TransferEdges
				fresh += r.Fresh
				replay += r.Replayed
				direct += r.Direct
			}
			count := float64(n)
			b.ReportMetric(float64(prepare.Microseconds())/count, "prepare-us/op")
			b.ReportMetric(float64(trace.Microseconds())/count, "trace-us/op")
			b.ReportMetric(float64(gather.Microseconds())/count, "gather-us/op")
			if kept+removed > 0 {
				b.ReportMetric(100*float64(kept)/float64(kept+removed), "retained-%")
			}
			b.ReportMetric(float64(edges)/count, "edges/op")
			b.ReportMetric(float64(fresh)/count, "fresh/op")
			b.ReportMetric(float64(replay)/count, "replay/op")
			b.ReportMetric(float64(direct)/count, "direct/op")
		})
	}
}
