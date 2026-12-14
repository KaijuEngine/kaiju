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
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/tools/jungle"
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
	case "legacy", "full", "ring", "persistent":
	default:
		panic("KAIJU_JUNGLE_SHADOWS must be incremental, persistent, ring, full or legacy")
	}
	view.SetIncrementalShadows(mode != "legacy")
	view.SetShadowRing(mode == "ring")
	view.SetPersistentShadowPages(mode == "persistent")
	view.SetShadowScrollEnabled(mode != "full")
	return mode
}

func jungleShadowCheckEnabled() bool {
	mode := os.Getenv("KAIJU_JUNGLE_SHADOW_CHECK")
	return mode == "1" || mode == "refine"
}

func validateJungleShadows(r *jungleSceneReport) {
	// The three Jungle CSM attachments are 4096 square with 128 square pages.
	const pages = (4096 / 128) * (4096 / 128)
	for _, s := range [...]rendering.ShadowTotals{r.IdleShadows, r.PathShadows} {
		partial := s.ScrolledCascades + s.LocalCascades
		if s.Frames == 0 || s.CachedCascades+s.FullCascades+partial != 3*s.Frames ||
			s.DiagonalCascades > s.ScrolledCascades ||
			s.ShadowPagesReused+s.ShadowPagesUpdated != 3*s.Frames*pages ||
			s.ShadowPagesUpdated < s.FullCascades*pages+partial ||
			s.ShadowPagesReused < s.CachedCascades*pages+partial ||
			s.ShadowStripVisible > s.ShadowStripCandidates || s.ShadowFullVisible > s.ShadowFullCandidates {
			panic(fmt.Sprintf("invalid Jungle shadow accounting %+v", s))
		}
	}
	if r.IdleShadows.CachedCascades != 3*r.IdleShadows.Frames || r.IdleShadows.ShadowStaticDispatches != 0 {
		panic("settled Jungle shadows were redrawn")
	}
	p := r.PathShadows
	if r.ShadowMode == "ring" && (p.RingCascades != p.ScrolledCascades+p.LocalCascades || p.ShadowPatches < p.RingCascades+p.DiagonalCascades) {
		panic("missing copy-free shadow patches")
	}
	if p.ShadowStaticDispatches == 0 || p.ShadowPagesUpdated == 0 {
		panic("moving Jungle camera did not update shadows")
	}
	if r.ShadowMode == "persistent" {
		if p.ShadowPagesReused == 0 || p.ScrolledCascades+p.LocalCascades == 0 {
			panic("missing persistent shadow page reuse")
		}
	} else if r.ShadowMode == "incremental" || r.ShadowMode == "ring" {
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
	DiagonalCascades, LocalCascades            int
	RingCascades, ShadowPatches                int
	Eye                                        matrix.Vec3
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

// Move parallel to the light plane. At the Jungle lens a near-cascade page
// spans about 4.2% of the first split. Crossing both axes by 6% each leaves
// the diagonal length below the 12.5% anchor reset threshold.
func jungleShadowDiagonal(sun matrix.Vec3, firstSplit matrix.Float) matrix.Vec3 {
	right := sun.Cross(matrix.Vec3Up()).Normal()
	up := right.Cross(sun).Normal()
	return right.Add(up).Scale(.06 * firstSplit)
}

// Before the forward/backward dolly, invalidate a stationary region, then
// cross a page corner and return. For each comparison hold the camera fixed
// and force all cascades to redraw with the same projection and LOD anchor.
func checkJungleShadows(host *engine.Host, view *rendering.RenderView, path []jungle.Pose, sun matrix.Vec3, output string, warmup int) {
	cam := host.PrimaryCamera().(*cameras.StandardCamera)
	opening := path[0]
	diagonal := jungleShadowDiagonal(sun, cam.CSMCascadeDistances()[0])
	dirty := geometry.AABBFromWidth(opening.Eye.Add(opening.Forward.Scale(8)), 1)
	const pathStart = 3
	var current jungle.Pose
	var pose int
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
	checkRetained := func(step int, kind string) {
		cached := capture(step, kind)
		var comparison jungleShadowComparison
		comparison.compare(scroll, cached)
		if comparison.RMSE > 1 || comparison.LargeErrors*1000 > comparison.Pixels {
			panic(fmt.Sprintf("ring %s differed from scroll: %+v", kind, comparison))
		}
	}
	var lastFrame uint64
	frame, step, nextCheck := -warmup, -1, pathStart
	// Follow the unmodified dolly through the first delayed repair. Forcing
	// a full reference earlier would prefetch the pages under test.
	refine := os.Getenv("KAIJU_JUNGLE_SHADOW_CHECK") == "refine"
	if refine {
		step = pathStart - 1
	}
	var stalled, settling, hold int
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
		if hold > 0 {
			// The first diagonal shift changed all physical origins. Cycle
			// through every frame slot, then redraw a bounded caster region
			// without resetting the ring. Both must leave the image intact.
			hold--
			if hold > 0 {
				if stats.CachedCascades != 3 {
					panic("ring did not retain the diagonal shadow update")
				}
				if hold == 1 {
					checkRetained(step, "cached")
					view.InvalidateShadowBounds(dirty)
				}
				return
			}
			if stats.LocalCascades == 0 || stats.RingCascades != stats.LocalCascades {
				panic("missing local update after ring scroll")
			}
			checkRetained(step, "retained")
			view.SetShadowScrollEnabled(false)
			view.InvalidateStaticShadows()
			return
		} else if settling > 0 {
			// A full invalidation must warm all frame slots before reuse.
			if stats.CachedCascades != 3 {
				settling++
				if settling > 120 {
					panic("Jungle shadow probe did not settle")
				}
				return
			}
			settling = 0
		} else if scroll != nil {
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
			if step < pathStart {
				settling = 1
				return
			}
		} else if (refine && step >= pathStart && stats.LocalCascades > 0) ||
			(!refine && step >= 0 && (step < pathStart || step >= nextCheck && stats.ScrolledCascades > 0)) {
			if refine && (stats.FullCascades != 0 || stats.ShadowPagesUpdated >= 1024) {
				panic("refinement redrew a whole cascade")
			}
			if (step == 0 && stats.LocalCascades == 0) || (step > 0 && step < pathStart && stats.DiagonalCascades == 0) {
				panic(fmt.Sprintf("missing Jungle shadow update on probe %d: local=%d diagonal=%d scrolled=%d full=%d cached=%d",
					step, stats.LocalCascades, stats.DiagonalCascades, stats.ScrolledCascades, stats.FullCascades, stats.CachedCascades))
			}
			scroll = capture(step, "scroll")
			comparisons = append(comparisons, jungleShadowComparison{
				Step: step, Pose: pose, Eye: current.Eye, UpdatedPages: stats.ShadowPagesUpdated,
				ScrolledCascades: stats.ScrolledCascades, DiagonalCascades: stats.DiagonalCascades, LocalCascades: stats.LocalCascades,
				RingCascades: stats.RingCascades, ShadowPatches: stats.ShadowPatches,
			})
			if step == 1 && stats.RingCascades > 0 {
				hold = 12
				return
			}
			view.SetShadowScrollEnabled(false)
			view.InvalidateStaticShadows()
			if step >= pathStart {
				nextCheck = step + 30
			}
			return
		}
		step++
		i := max(0, step-pathStart)
		if i > 2*(len(path)-1) || (refine && (len(comparisons) > 0 || i >= len(path))) {
			if refine && len(comparisons) == 0 {
				panic("no delayed strip repair observed on Jungle camera path")
			}
			if !refine && len(comparisons) == pathStart {
				panic("no shadow scroll observed on Jungle camera path")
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
		pose = min(i, 2*(len(path)-1)-i)
		current = path[pose]
		switch step {
		case 0:
			view.InvalidateShadowBounds(dirty)
		case 1:
			current.Eye = opening.Eye.Add(diagonal)
		}
		cam.SetPositionAndLookAtWithUp(current.Eye, current.Eye.Add(current.Forward), current.Up)
	})
}
