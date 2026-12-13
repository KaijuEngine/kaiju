//go:build debug && editor

package integration_testing

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/tools/jungle"
)

// Keep prototype topology and materials across camera cuts. Only the current
// placement sets are registered. No future pose participates in selection.
type jungleFieldPart struct {
	drawing rendering.Drawing
	section rendering.StaticSection
	masked  bool
}

type jungleField struct {
	parts   []jungleFieldPart
	active  []rendering.Drawing
	next    *rendering.StaticInstances
	changed bool
}

type junglePrototype struct {
	bounds geometry.AABB
	fields []jungleField
	tiers  []jungle.InstanceTier
	count  int
}

type jungleWalk struct {
	scene        *jungleSceneReport
	output       string
	legs         []jungle.TraversalLeg
	custom       bool
	pool, upload int
	index        *jungle.ResidencyIndex
	prototypes   []junglePrototype
	window       jungle.ResidencyWindow
	staged       int
	opening      *image.RGBA
}

func traversalBudget(key string, fallback, limit int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > limit {
		panic(fmt.Sprintf("%s must be 1..%d MiB", key, limit))
	}
	return n
}

func newJungleWalk(c *jungle.Camera, r *jungleSceneReport, output string) *jungleWalk {
	w := &jungleWalk{scene: r, output: output}
	// A failed startup or missing GPU timing must not leave an older pass.
	w.write(&jungleWalkReport{SourceSHA256: r.SourceSHA256, SceneSHA256: r.SceneSHA256})
	w.pool = traversalBudget("KAIJU_TRAVERSAL_POOL_MIB", 32, 1024)
	w.upload = traversalBudget("KAIJU_TRAVERSAL_UPLOAD_MIB", min(4, w.pool), w.pool)
	if path := os.Getenv("KAIJU_TRAVERSAL_PATH"); path != "" {
		src, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		*c, err = c.ParseTraversal(src)
		if err != nil {
			panic(err)
		}
		w.legs = []jungle.TraversalLeg{{Name: "custom", End: len(c.Path)}}
		w.custom = true
	} else {
		*c, w.legs = c.Traversal()
	}
	return w
}

func (w *jungleWalk) initScene(meshes []jungle.Mesh, models [][]matrix.Mat4) {
	w.index = jungle.NewResidencyIndex(meshes, models)
	w.prototypes = make([]junglePrototype, len(meshes))
	for id, m := range meshes {
		if m.Placements <= 1 || m.Triangles == 0 {
			continue
		}
		p := &w.prototypes[id]
		p.bounds = geometry.AABBFromMinMax(m.Low, m.High)
		for _, t := range jungle.InstanceTiers(m) {
			p.tiers = append(p.tiers, t, t)
		}
		p.fields = make([]jungleField, len(p.tiers))
	}
}

func (w *jungleWalk) addPart(id int, t jungle.InstanceTier, d rendering.Drawing, masked bool) {
	p := &w.prototypes[id]
	part := jungleFieldPart{d, rendering.PrepareStaticSection(d.Mesh, w.scene.Ranges), masked}
	for i, tier := range p.tiers {
		if tier.MinPixels == t.MinPixels {
			p.fields[i].parts = append(p.fields[i].parts, part)
		}
	}
}

// Populate new immutable indices in parallel. Publication and retirement happen
// together on the host before capture so no view sees half of the transition.
func (w *jungleWalk) restage(host *engine.Host, c jungle.Camera, eye matrix.Vec3) {
	w.window = c.Residency(eye, 8, 192)
	jobs := make(chan int, len(w.prototypes))
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), 8) {
		wg.Go(func() {
			for id := range jobs {
				p := &w.prototypes[id]
				p.tiers, p.count = w.index.SplitTiers(id, w.window, p.tiers)
				for i, t := range p.tiers {
					f := &p.fields[i]
					if len(f.active) == 0 && len(t.Models) == 0 || len(f.active) > 0 && f.active[0].Static.MatchesModels(t.Models) {
						continue
					}
					f.changed = true
					if len(t.Models) == 0 {
						continue
					}
					var err error
					f.next, err = rendering.NewSpatiallyOrderedLOD(f.parts[0].drawing.Mesh, t.Models, p.bounds, t.MinPixels, t.MaxPixels)
					if err != nil {
						panic(err)
					}
				}
			}
		})
	}
	for id, p := range w.prototypes {
		if len(p.fields) > 0 {
			jobs <- id
		}
	}
	close(jobs)
	wg.Wait()
	w.staged = w.scene.StagedPlacements
	for id := range w.prototypes {
		p := &w.prototypes[id]
		w.staged += p.count
		for i := range p.fields {
			f := &p.fields[i]
			if !f.changed {
				continue
			}
			f.changed = false
			for _, d := range f.active {
				d.ShaderData.Destroy()
			}
			clear(f.active)
			f.active = f.active[:0]
			if f.next == nil {
				continue
			}
			for _, part := range f.parts {
				d := part.drawing
				sd := shader_data_registry.Create("pbr").(*shader_data_registry.ShaderDataPBR)
				base := d.ShaderData.(*shader_data_registry.ShaderDataPBR)
				sd.VertColors, sd.MeRoEmAo, sd.Flags = base.VertColors, base.MeRoEmAo, base.Flags
				d.ShaderData = sd
				d.Static = part.section.Place(f.next)
				configureJungleField(&d, w.scene, p.tiers[i], part.masked)
				host.Drawings.AddDrawing(d)
				f.active = append(f.active, d)
			}
			f.next = nil
		}
	}
}

type jungleWalkReport struct {
	SourceSHA256, SceneSHA256, CameraSHA256, GPUName, GoVersion string
	DriverVersion                                               uint32
	Width, Height, PoolMiB, UploadMiB, Warmup, GOMAXPROCS       int
	SurfacePlacements, VirtualSections                          int
	Validation, RenderThread, TemporalAA, ClusteredLighting     bool
	Ranges, SplitInstances, MaskedShading, VegetationOrdering   bool
	MaskedPrepass                                               string
	OcclusionMode, ShadowMode, PipelineStatistics               string
	Legs                                                        []jungleTraversalSummary
	Frames                                                      []jungleTraversalFrame
	Checks                                                      []jungleTraversalCheck
	ReturnImage                                                 *jungleOpaqueDiff `json:",omitempty"`
	Complete                                                    bool
}

type jungleTraversalCheck struct {
	Pose, Expected, Visible, Occluded, ResidentPages, HoldFrames int
	Image                                                        string
}

func (w *jungleWalk) run(host *engine.Host, c jungle.Camera) {
	cam := host.PrimaryCamera().(*cameras.StandardCamera)
	device := host.Window.GpuInstance.PrimaryDevice()
	device.SetGPUTimingEnabled(true)
	view, _ := host.RenderViews.Default()
	view.SetStaticShadowCache(true)
	r := w.scene
	r.ShadowMode = configureJungleShadows(view, os.Getenv("KAIJU_JUNGLE_SHADOWS"))
	report := jungleWalkReport{SourceSHA256: r.SourceSHA256, SceneSHA256: r.SceneSHA256, CameraSHA256: r.CameraSHA256, GPUName: r.GPUName, GoVersion: r.GoVersion,
		Width: c.Width, Height: c.Height, PoolMiB: w.pool, UploadMiB: w.upload, Validation: r.Validation, TemporalAA: r.TemporalAA,
		DriverVersion: r.DriverVersion, Warmup: r.Warmup, GOMAXPROCS: r.GOMAXPROCS, RenderThread: r.RenderThread,
		SurfacePlacements: r.SurfacePlacements, VirtualSections: r.VirtualSections, ClusteredLighting: r.ClusteredLighting,
		Ranges: r.Ranges, SplitInstances: r.SplitInstances, MaskedPrepass: r.MaskedPrepass, MaskedShading: r.MaskedShading, VegetationOrdering: r.VegetationOrdering,
		OcclusionMode: r.OcclusionMode, ShadowMode: r.ShadowMode, PipelineStatistics: r.PipelineStatistics}
	n := len(c.Path)
	report.Frames = make([]jungleTraversalFrame, n)
	gpu := make([]rendering.GPUFrameTiming, n)
	wall := make([]time.Duration, n)
	setPose := func(i int) {
		p := c.Path[i]
		cam.SetPositionAndLookAtWithUp(p.Eye, p.Eye.Add(p.Forward), p.Up)
	}
	w.restage(host, c, c.Path[0].Eye)
	setPose(0)
	fmt.Printf("Traversal staged %d/%d placements, %d poses\n", w.staged, r.SurfacePlacements, n)
	normal := host.MeshCache().GeometrySettings()
	pressure := normal
	pressure.MemoryBudgetMiB, pressure.UploadBudgetMiB = w.pool, w.upload
	frame, leg := -r.Warmup, 0
	var start time.Time
	var check func()
	host.AddAnimationUpdate(func(_ float64) {
		if check != nil {
			check()
			return
		}
		if frame < 0 {
			if frame == 20-r.Warmup {
				debug.FreeOSMemory()
			}
			if !w.custom {
				switch frame {
				case -80:
					view.SetTemporalAA(false)
				case -48:
					var err error
					w.opening, err = captureScreenshotImage(host)
					if err != nil {
						panic(err)
					}
					if err = writeScreenshotImage(w.opening, filepath.Join(w.output, "traversal-opening.png")); err != nil {
						panic(err)
					}
					view.SetTemporalAA(r.TemporalAA)
				}
			}
			frame++
			return
		}
		// A FIFO barrier associates pool counters with exactly one pose.
		// GPU timestamps are read asynchronously after each slot's fence.
		if err := host.WaitForRenderThread(); err != nil {
			panic(err)
		}
		if frame == 0 {
			host.MeshCache().SetGeometrySettings(pressure)
			host.RunOnRenderThread(func(g *rendering.GPUDevice) {
				g.RequestGeometryFlush()
				g.CaptureGPUTimings(gpu)
			})
		} else if frame <= n {
			wall[frame-1] = time.Since(start)
			f := &report.Frames[frame-1]
			f.WallMS = float64(wall[frame-1]) / 1e6
			f.Streaming = device.GeometryStreamingStats()
		}
		if frame >= n {
			if frame == n {
				host.MeshCache().SetGeometrySettings(normal)
			}
			if gpu[n-1].Sequence == 0 {
				if frame > n+32 {
					panic("missing traversal GPU timing")
				}
				frame++
				return
			}
			for i, t := range junglePoseTimings(wall, gpu) {
				report.Frames[i].GPU = t
			}
			var err error
			report.Legs, err = summarizeTraversal(report.Frames, w.legs, w.pool, w.upload, !w.custom && w.pool <= 32)
			w.write(&report)
			if err != nil {
				panic(err)
			}
			check = w.checkpoints(host, view, c, setPose, &report)
			return
		}
		if frame == w.legs[leg].Start {
			fmt.Println("Traversal", w.legs[leg].Name, frame)
			view.ResetTemporalHistory()
		}
		start = time.Now()
		setPose(frame)
		f := &report.Frames[frame]
		f.Pose = frame
		eye := c.Path[frame].Eye
		if !w.window.Contains(eye) {
			w.restage(host, c, eye)
			f.Restaged = true
			f.RestageMS = float64(time.Since(start)) / 1e6
		}
		f.Staged = w.staged
		frame++
		if frame == w.legs[leg].End {
			leg++
		}
	})
}

func (w *jungleWalk) write(r *jungleWalkReport) {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		panic(err)
	}
	if err = os.WriteFile(filepath.Join(w.output, "traversal-report.json"), b, 0644); err != nil {
		panic(err)
	}
}

// Revisit representative views outside timing. Hold until uploads and
// readbacks settle. Check all source placements, including those never staged.
func (w *jungleWalk) checkpoints(host *engine.Host, v *rendering.RenderView, c jungle.Camera, setPose func(int), report *jungleWalkReport) func() {
	v.SetTemporalAA(false)
	// First check the actual final camera and resident set, before any
	// other checkpoint can reload vegetation or change the cache contents.
	poses := []int{len(c.Path) - 1}
	for _, leg := range w.legs[:len(w.legs)-1] {
		poses = append(poses, (leg.Start+leg.End)/2)
	}
	if w.custom {
		if len(c.Path) > 1 {
			poses = append(poses, 0)
		}
		if len(c.Path) > 2 {
			poses = append(poses, len(c.Path)/2)
		}
	}
	i, hold := 0, 0
	return func() {
		if err := host.WaitForRenderThread(); err != nil {
			panic(err)
		}
		id := poses[i]
		if hold == 0 {
			eye := c.Path[id].Eye
			if !w.window.Contains(eye) {
				w.restage(host, c, eye)
			}
			setPose(id)
			if i > 0 {
				v.InvalidateStaticShadows()
			}
			v.ResetTemporalHistory()
		}
		hold++
		if hold < 24 {
			return
		}
		stats := v.GeometryStats()
		if stats.PendingPages != 0 || stats.UploadedBytes != 0 || stats.CachedCascades != 3 {
			if hold > 360 {
				panic(fmt.Sprintf("pose %d failed to settle: %+v", id, stats))
			}
			return
		}
		s := stats.Static
		check := jungleTraversalCheck{Pose: id, Expected: w.index.VisibleSections(c.Frustum(id)), Visible: s.Visible, Occluded: s.Occluded, ResidentPages: stats.ResidentPages, HoldFrames: hold - 1, Image: fmt.Sprintf("traversal-%03d.png", id)}
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err = writeScreenshotImage(img, filepath.Join(w.output, check.Image)); err != nil {
			panic(err)
		}
		fmt.Printf("Traversal check %+v\n", check)
		report.Checks = append(report.Checks, check)
		if i == 0 && w.opening != nil {
			diff := compareJungleOpaque(id, w.opening, img)
			report.ReturnImage = &diff
			fmt.Printf("Traversal return %+v\n", diff)
		}
		w.write(report)
		if check.Expected != check.Visible+check.Occluded {
			panic(fmt.Sprintf("traversal visibility mismatch at %d", id))
		}
		i++
		if i == len(poses) {
			if report.ReturnImage != nil && report.ReturnImage.failed() {
				panic("traversal opening image did not recover")
			}
			report.Complete = true
			w.write(report)
			os.Exit(0)
		}
		hold = 0
	}
}
