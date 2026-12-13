//go:build debug && editor

package integration_testing

import (
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
)

// The sum of per-cascade timestamp durations is a workload indicator. GPU
// passes may overlap, so use PathGPU for elapsed frame time. Include zero
// work for fully cached frames and use the same sample window as PathGPU.
type jungleShadowTimings struct {
	Samples, ActiveSamples, Passes int
	MeanMS, P95MS, MaxMS           float64
}

func summarizeShadowGPU(samples []rendering.GPUFrameTiming) jungleShadowTimings {
	var r jungleShadowTimings
	var total time.Duration
	var sequence uint64
	durations := make([]time.Duration, 0, len(samples))
	for i := range samples {
		s := &samples[i]
		if s.Sequence <= sequence {
			continue
		}
		sequence = s.Sequence
		var sum time.Duration
		before := r.Passes
		for _, p := range s.Passes[:s.Count] {
			switch p.Name {
			case "light_offscreen", "light_offscreen_csm1", "light_offscreen_csm2":
				sum += p.Duration
				r.Passes++
			}
		}
		if r.Passes > before {
			r.ActiveSamples++
		}
		total += sum
		durations = append(durations, sum)
	}
	r.Samples = len(durations)
	if r.Samples > 0 {
		slices.Sort(durations)
		r.MeanMS = float64(total) / float64(r.Samples) / 1e6
		r.P95MS = float64(durations[(95*r.Samples-1)/100]) / 1e6
		r.MaxMS = float64(durations[r.Samples-1]) / 1e6
	}
	return r
}

func configureJungleShadows(view *rendering.RenderView, mode string) string {
	switch mode {
	case "", "incremental":
		mode = "incremental"
	case "legacy", "full":
	default:
		panic("KAIJU_JUNGLE_SHADOWS must be incremental, full or legacy")
	}
	view.SetIncrementalShadows(mode != "legacy")
	view.SetShadowScrollEnabled(mode != "full")
	return mode
}

func validateJungleShadows(r *jungleSceneReport) {
	// The three Jungle CSM attachments are 4096 square with 128 square pages.
	const pages = (4096 / 128) * (4096 / 128)
	for _, s := range [...]rendering.ShadowTotals{r.IdleShadows, r.PathShadows} {
		if s.Frames == 0 || s.CachedCascades+s.FullCascades+s.ScrolledCascades != 3*s.Frames ||
			s.ShadowPagesReused+s.ShadowPagesUpdated != 3*s.Frames*pages ||
			s.ShadowPagesUpdated < s.FullCascades*pages+s.ScrolledCascades ||
			s.ShadowPagesReused < s.CachedCascades*pages+s.ScrolledCascades ||
			s.ShadowStripVisible > s.ShadowStripCandidates || s.ShadowFullVisible > s.ShadowFullCandidates {
			panic(fmt.Sprintf("invalid Jungle shadow accounting %+v", s))
		}
	}
	if r.IdleShadows.CachedCascades != 3*r.IdleShadows.Frames || r.IdleShadows.ShadowStaticDispatches != 0 {
		panic("settled Jungle shadows were redrawn")
	}
	p := r.PathShadows
	if p.ShadowStaticDispatches == 0 || p.ShadowPagesUpdated == 0 {
		panic("moving Jungle camera did not update shadows")
	}
	if r.ShadowMode == "incremental" {
		if p.ScrolledCascades == 0 || p.ShadowPagesReused == 0 || p.ShadowStripCandidates == 0 ||
			p.ShadowStripVisible >= p.ShadowStripCandidates {
			panic("missing incremental shadow reuse or strip caster rejection")
		}
	} else if p.ScrolledCascades != 0 || p.ShadowStripCandidates != 0 {
		panic("control unexpectedly scrolled shadow pages")
	}
}

type jungleShadowComparison struct {
	Step, Pose, ScrolledCascades, UpdatedPages int
	Pixels, LargeErrors, MaxError              int
	RMSE                                       float64
}

// Include silhouettes and sky. Even a narrow broken strip can have a low
// full-image RMS error, so count individual high-contrast mismatches too.
func (c *jungleShadowComparison) compare(scroll, full *image.RGBA) {
	if scroll.Bounds() != full.Bounds() || full.Bounds().Empty() {
		panic("invalid Jungle shadow screenshot dimensions")
	}
	var squared uint64
	for y := full.Rect.Min.Y; y < full.Rect.Max.Y; y++ {
		for x := full.Rect.Min.X; x < full.Rect.Max.X; x++ {
			a, b := scroll.RGBAAt(x, y), full.RGBAAt(x, y)
			dr, dg, db := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
			squared += uint64(dr*dr + dg*dg + db*db)
			err := max(dr, -dr, dg, -dg, db, -db)
			c.MaxError = max(c.MaxError, err)
			c.Pixels++
			if err > 8 {
				c.LargeErrors++
			}
		}
	}
	c.RMSE = math.Sqrt(float64(squared) / float64(3*c.Pixels))
}

// Exercise both scroll directions outside the timing run. On a real strip
// update, hold the pose, invalidate all three cascades and force a full draw
// with the same stabilized projection, detail selection and unjittered camera.
func checkJungleShadows(host *engine.Host, view *rendering.RenderView, pose func(int), poses int, output string, warmup int) {
	capture := func(step int, kind string) *image.RGBA {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		path := filepath.Join(output, fmt.Sprintf("shadow-%03d-%s.png", step, kind))
		if err := writeScreenshotImage(img, path); err != nil {
			panic(err)
		}
		return img
	}
	var comparisons []jungleShadowComparison
	var scroll *image.RGBA
	var lastFrame uint64
	frame, step, nextCheck, stalled := -warmup, -1, 0, 0
	host.AddAnimationUpdate(func(float64) {
		if frame < 0 {
			if frame == -warmup+20 {
				debug.FreeOSMemory()
			}
			frame++
			return
		}
		host.RunOnRenderThread(func(*rendering.GPUDevice) {})
		stats := view.GeometryStats()
		if stats.ShadowFrame == lastFrame {
			stalled++
			if stalled > 32 {
				panic("missing Jungle shadow verification frame")
			}
			return
		}
		lastFrame, stalled = stats.ShadowFrame, 0
		i := min(step, 2*(poses-1)-step)
		if scroll != nil {
			if stats.FullCascades != 3 {
				panic("shadow reference did not redraw all cascades")
			}
			ref := capture(step, "full")
			c := &comparisons[len(comparisons)-1]
			c.compare(scroll, ref)
			fmt.Printf("Jungle shadow comparison %+v\n", *c)
			if c.RMSE > 1 || c.LargeErrors*1000 > c.Pixels {
				panic("incremental shadows differ from full redraw")
			}
			scroll = nil
			view.SetShadowScrollEnabled(true)
		} else if step >= nextCheck && stats.ScrolledCascades > 0 {
			scroll = capture(step, "scroll")
			comparisons = append(comparisons, jungleShadowComparison{Step: step, Pose: i, ScrolledCascades: stats.ScrolledCascades, UpdatedPages: stats.ShadowPagesUpdated})
			view.SetShadowScrollEnabled(false)
			view.InvalidateStaticShadows()
			nextCheck = step + 30
			return
		}
		step++
		if step > 2*(poses-1) {
			if len(comparisons) == 0 {
				panic("no real shadow scroll observed")
			}
			data, err := json.MarshalIndent(comparisons, "", "  ")
			if err != nil {
				panic(err)
			}
			if err := os.WriteFile(filepath.Join(output, "shadow-check.json"), data, 0644); err != nil {
				panic(err)
			}
			os.Exit(0)
		}
		pose(min(step, 2*(poses-1)-step))
	})
}
