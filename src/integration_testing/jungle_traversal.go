//go:build debug && editor

package integration_testing

import (
	"encoding/json"
	"fmt"
	"image"
	"math/bits"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"kaijuengine.com/automation/renderdiag"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/platform/concurrent"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/tools/jungle"
)

// Register a prototype's immutable placements once. Camera cuts change only
// which pages the camera and shadow passes can draw from each detail band.
const junglePlacementPageSize = 128

// Split large full-detail cutouts for the camera only. Each child costs a
// dispatch and a draw, so leave the smaller sections on the shared stream.
const jungleCellTriangles = 16 * 1024

// Opaque shadow proxies must save at least 10% of the original triangles.
func cookJungleBands(s *jungle.Scene, id int) []junglePart {
	const tolerance = .002 // local units before placement scale
	m := s.Meshes[id]
	tiers := jungle.InstanceTiers(m)
	parts := cookJunglePrototype(s, id, tiers[:])
	for i := range parts {
		p := &parts[i]
		if s.Materials[m.Sections[p.section].Material].AlphaLinked {
			if p.tier.MaxPixels == 0 && p.tier.MinPixels >= 128 && len(p.indices) >= 3*8*jungleCellTriangles {
				indices, cells := jungle.SpatialSections(p.vertices, p.indices, jungleCellTriangles)
				if len(cells) > 1 {
					// Keep vertex fetches local to the reordered triangles. Adjacent
					// cells share seams and the complete mesh remains the caster.
					p.vertices, p.indices = jungle.CompactSection(p.vertices, indices)
					p.spatial = cells
				}
			}
			continue
		}
		if len(p.indices) < 3*96 {
			continue
		}
		v, idx := jungle.ShadowStems(p.vertices, p.indices, tolerance)
		if len(idx) != 0 && len(idx)*10 <= len(p.indices)*9 {
			p.shadowVertices, p.shadowIndices = v, idx
		}
	}
	return parts
}

type jungleFieldPart struct {
	drawing  rendering.Drawing
	section  rendering.StaticSection
	masked   bool
	shadow   *rendering.Mesh
	children []jungle.SpatialSection
}

type jungleField struct {
	parts []jungleFieldPart
	tier  jungle.InstanceTier
	band  *rendering.StaticInstances
}

type junglePrototype struct {
	detail matrix.Float
	grass  bool
	bounds geometry.AABB
	fields []jungleField
	blocks []jungle.PlacementBounds
	count  int
}

type jungleWalk struct {
	lighting       lighting.Profile
	casterDistance matrix.Float
	profile        jungleProfile
	grassShadows   bool
	scene          *jungleSceneReport
	output         string
	legs           []jungle.TraversalLeg
	custom         bool
	pool, upload   int
	index          *jungle.ResidencyIndex
	prototypes     []junglePrototype
	selection      jungleSelection
	window         jungle.ResidencyWindow
	staged         int
	opening        *image.RGBA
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
	w := &jungleWalk{scene: r, output: output, casterDistance: 192}
	if name := os.Getenv("KAIJU_LIGHTING"); name != "" {
		p, err := lighting.Preset(name)
		if err != nil {
			data, e := os.ReadFile(name)
			if e != nil {
				panic(e)
			}
			cfg, e := lighting.Decode(data)
			if e != nil {
				panic(e)
			}
			p = cfg.Default
		}
		if mode := os.Getenv("KAIJU_SKYLIGHT"); mode != "" {
			p.Skylight.Mode = mode
		}
		w.lighting = p
		w.casterDistance = p.CasterDistance()
	}
	// A failed startup or missing GPU timing must not leave an older pass.
	w.write(&jungleWalkReport{SourceSHA256: r.SourceSHA256, SceneSHA256: r.SceneSHA256})
	switch os.Getenv("KAIJU_JUNGLE_SHADOW_LOD") {
	case "", "1":
		w.grassShadows = true
	case "0":
	default:
		panic("KAIJU_JUNGLE_SHADOW_LOD must be 0 or 1")
	}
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
		p.detail = w.lighting.DetailScale()
		p.grass = w.grassShadows && len(m.Sections) == 1 &&
			(strings.HasPrefix(m.Name, "Grass_A_") || strings.HasPrefix(m.Name, "Grass_B_"))
		p.bounds = geometry.AABBFromMinMax(m.Low, m.High)
		for _, t := range jungle.InstanceTiers(m) {
			t.CastsShadow = true // each band tracks eligible caster pages separately
			p.fields = append(p.fields, jungleField{tier: t})
		}
	}
}

func (w *jungleWalk) addPart(id int, t jungle.InstanceTier, d rendering.Drawing, masked bool, shadow *rendering.Mesh, children []jungle.SpatialSection) {
	p := &w.prototypes[id]
	part := jungleFieldPart{d, rendering.PrepareStaticSection(d.Mesh, false), masked, shadow, children}
	for i := range p.fields {
		if p.fields[i].tier.MinPixels == t.MinPixels {
			p.fields[i].parts = append(p.fields[i].parts, part)
			return
		}
	}
	panic("missing jungle detail band")
}

// Only grass can select a different placement band. A tree's shadow
// simplification stays tied to the same material and camera band.
func (p *junglePrototype) shadowScale() matrix.Float {
	if p.grass {
		if p.detail > 0 {
			return p.detail
		}
		return rendering.ShadowDetailScale
	}
	return 0
}

// The GPU still picks one exclusive band per placement. On the coarser
// light grids, draw the same material with the adjacent grass card mesh.
func (p *junglePrototype) shadowTier(band, cascade int, masked bool) int {
	if p.grass && masked && band > 0 &&
		(cascade == 2 || cascade == 1 && p.fields[band].tier.MinPixels >= 40) {
		return band - 1
	}
	return band
}

func (w *jungleWalk) buildBands(id int, mesh *rendering.Mesh) error {
	p := &w.prototypes[id]
	ordered, blocks := w.index.PlacementBlocks(id, junglePlacementPageSize)
	field, err := rendering.NewSpatiallyOrderedLOD(mesh, ordered, p.bounds, 0, 0)
	if err != nil {
		return err
	}
	// The field owns a copy. Retain only the block bounds for selection.
	p.blocks, p.count = make([]jungle.PlacementBounds, len(blocks)), len(ordered)
	for i := range blocks {
		p.blocks[i] = blocks[i].PlacementBounds
	}
	for i := range p.fields {
		f := &p.fields[i]
		f.band, err = field.NewPagedBand(f.tier.MinPixels, f.tier.MaxPixels)
		if err != nil {
			return err
		}
		if scale := p.shadowScale(); scale != 0 {
			f.band.SetShadowDetailScale(scale)
		}
	}
	return nil
}

// Build one spatial index per prototype on workers, then publish all sections
// in a deterministic order on the host before the first capture.
func (w *jungleWalk) buildFields(host *engine.Host) {
	jobs := make(chan int, len(w.prototypes))
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), 8) {
		wg.Go(func() {
			for id := range jobs {
				mesh := w.prototypes[id].fields[0].parts[0].drawing.Mesh
				if err := w.buildBands(id, mesh); err != nil {
					panic(err)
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
	w.index.RetainVisibilityOnly()
	w.selection.init(host.Threads(), w.prototypes)
	for id := range w.prototypes {
		p := &w.prototypes[id]
		for i := range p.fields {
			f := &p.fields[i]
			for _, part := range f.parts {
				if len(part.children) != 0 {
					for k := range part.children {
						host.Drawings.AddDrawing(part.cameraChild(f, k))
					}
					continue
				}
				d := part.drawing
				d.Static = part.section.Place(f.band)
				shadow := rendering.PrepareStaticSection(part.shadow, false)
				for cascade := range rendering.MaxCascades {
					if tier := p.shadowTier(i, cascade, part.masked); tier != i {
						d.Static.SetShadowSection(cascade, p.fields[tier].parts[0].section)
					} else if part.shadow != nil && cascade > 0 {
						d.Static.SetShadowSection(cascade, shadow)
					}
				}
				configureJungleField(&d, f.tier, part.masked)
				host.Drawings.AddDrawing(d)
			}
		}
		for i := range p.fields {
			p.fields[i].parts = nil
		}
	}
}

// Only the first child registers the original unsplit caster. A camera
// frustum miss must never drop an offscreen leaf from a shadow cascade.
func (part *jungleFieldPart) cameraChild(f *jungleField, index int) rendering.Drawing {
	d := part.drawing
	cell := part.children[index]
	d.Static = d.Mesh.PlaceSpatial(f.band, cell.First, cell.Count, geometry.AABBFromMinMax(cell.Low, cell.High))
	configureJungleField(&d, f.tier, part.masked)
	if index == 0 {
		for cascade := range rendering.MaxCascades {
			d.Static.SetShadowSection(cascade, part.section)
		}
	} else {
		// Each draw group owns its shader-data capture journal.
		src := d.ShaderData.(*shader_data_registry.ShaderDataPBR)
		dst := shader_data_registry.Create("pbr").(*shader_data_registry.ShaderDataPBR)
		dst.VertColors, dst.MeRoEmAo, dst.Flags, dst.LightIds = src.VertColors, src.MeRoEmAo, src.Flags, src.LightIds
		d.ShaderData = dst
		d.SkipShadows = true
	}
	return d
}

// Called before the first capture or after draining the render thread. Views
// share the band selection, so no material section sees a partial change.
func (w *jungleWalk) restage(c jungle.Camera, eye matrix.Vec3) {
	distance := w.casterDistance
	if distance == 0 {
		distance = 192
	}
	w.window = c.Residency(eye, 8, distance)
	w.staged = w.scene.StagedPlacements + w.selection.run(w.window)
}

// Each prototype owns its page lists. Keep the original block order within
// them, including the per-band version increments, and join before capture.
type jungleSelection struct {
	threads *concurrent.Threads
	job     concurrent.RangeJob
	visit   func(start, end, chunk int)
	window  jungle.ResidencyWindow
	batches []jungleSelectionBatch
}

type jungleSelectionBatch struct {
	prototypes []*junglePrototype
	staged     int
}

func (s *jungleSelection) init(threads *concurrent.Threads, prototypes []junglePrototype) {
	s.threads, s.visit = threads, s.selectBatches
	var work []*junglePrototype
	for i := range prototypes {
		if len(prototypes[i].blocks) > 0 {
			work = append(work, &prototypes[i])
		}
	}
	// The largest trees have thousands of blocks each. Distribute them
	// first, then fill the lightest batch with each smaller prototype.
	slices.SortFunc(work, func(a, b *junglePrototype) int { return len(b.blocks) - len(a.blocks) })
	s.batches = make([]jungleSelectionBatch, min(len(work), max(1, threads.ThreadCount())))
	load := make([]int, len(s.batches))
	for _, p := range work {
		lightest := 0
		for i, n := range load {
			if n < load[lightest] {
				lightest = i
			}
		}
		b := &s.batches[lightest]
		b.prototypes = append(b.prototypes, p)
		load[lightest] += len(p.blocks)
	}
}

func (s *jungleSelection) run(window jungle.ResidencyWindow) int {
	s.window = window
	s.job.Run(s.threads, len(s.batches), 1, s.visit)
	total := 0
	for i := range s.batches {
		total += s.batches[i].staged
	}
	return total
}

func (s *jungleSelection) selectBatches(start, end, _ int) {
	for i := start; i < end; i++ {
		b := &s.batches[i]
		total := 0
		for _, p := range b.prototypes {
			total += p.selectPages(s.window)
		}
		b.staged = total
	}
}

func (p *junglePrototype) selectPages(window jungle.ResidencyWindow) int {
	for i := range p.fields {
		p.fields[i].band.ResetPages()
	}
	scale := p.shadowScale()
	staged := 0
	for i := range p.blocks {
		camera, shadow := p.blocks[i].DetailMasks(window, scale)
		mask := camera | shadow
		if mask == 0 {
			continue
		}
		first := i * junglePlacementPageSize
		count := min(junglePlacementPageSize, p.count-first)
		staged += count
		for ; mask != 0; mask &= mask - 1 {
			j := bits.TrailingZeros8(mask)
			if camera&(1<<j) != 0 {
				p.fields[j].band.IncludePages(first, count, shadow&(1<<j) != 0)
			} else {
				p.fields[j].band.IncludeShadowPages(first, count)
			}
		}
	}
	for i := range p.fields {
		p.fields[i].band.PrepareShadowPages()
	}
	return staged
}

type jungleWalkReport struct {
	Lighting                                                    lighting.Profile
	PacingBudgetMS                                              float64
	GrassShadowLOD                                              bool
	ReceiverCulling                                             bool
	Idle                                                        *jungle.Measurement `json:",omitempty"`
	PageSize, PlacementUploadBudgetBytes                        int
	SourceSHA256, SceneSHA256, CameraSHA256, GPUName, GoVersion string
	DriverVersion                                               uint32
	Width, Height, PoolMiB, UploadMiB, Warmup, GOMAXPROCS       int
	SurfacePlacements, VirtualSections                          int
	Validation, RenderThread, TemporalAA, ClusteredLighting     bool
	Ranges, SplitInstances                                      bool
	OcclusionMode, ShadowMode, PipelineStatistics               string
	Legs                                                        []jungleTraversalSummary
	Frames                                                      []jungleTraversalFrame
	Checks                                                      []jungleTraversalCheck
	MovingPoses                                                 []int             `json:",omitempty"`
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
	var pacing time.Duration
	if raw := os.Getenv("KAIJU_JUNGLE_PACING"); raw != "" {
		var err error
		pacing, err = time.ParseDuration(raw)
		if err != nil || pacing < 0 {
			panic("KAIJU_JUNGLE_PACING must be a nonnegative duration")
		}
	}
	device.SetFramePacingBudget(pacing)
	view, _ := host.RenderViews.Default()
	view.SetStaticShadowCache(true)
	r := w.scene
	r.ShadowMode = configureJungleShadows(view, os.Getenv("KAIJU_JUNGLE_SHADOWS"))
	receivers := os.Getenv("KAIJU_SHADOW_RECEIVERS") != "0"
	view.SetShadowReceiverCulling(receivers)
	if w.lighting.MemoryMiB != 0 {
		if err := view.SetLighting(w.lighting); err != nil {
			panic(err)
		}
	}
	report := jungleWalkReport{ReceiverCulling: receivers, SourceSHA256: r.SourceSHA256, SceneSHA256: r.SceneSHA256, CameraSHA256: r.CameraSHA256, GPUName: r.GPUName, GoVersion: r.GoVersion,
		Lighting: w.lighting, GrassShadowLOD: w.grassShadows,
		PacingBudgetMS: float64(pacing) / 1e6,
		Width:          c.Width, Height: c.Height, PoolMiB: w.pool, UploadMiB: w.upload, Validation: r.Validation, TemporalAA: r.TemporalAA,
		DriverVersion: r.DriverVersion, Warmup: r.Warmup, GOMAXPROCS: r.GOMAXPROCS, RenderThread: r.RenderThread,
		SurfacePlacements: r.SurfacePlacements, VirtualSections: r.VirtualSections, ClusteredLighting: r.ClusteredLighting,
		PageSize: junglePlacementPageSize, PlacementUploadBudgetBytes: rendering.StaticPageUploadBudget,
		Ranges: false, SplitInstances: r.SplitInstances,
		OcclusionMode: r.OcclusionMode, ShadowMode: r.ShadowMode, PipelineStatistics: r.PipelineStatistics}
	n := len(c.Path)
	// A readback drains GPU work and changes the timing of subsequent
	// poses. Keep these diagnostic captures separate from measured runs.
	if !w.custom {
		report.MovingPoses = jungle.TraversalCapturePoses(os.Getenv("KAIJU_TRAVERSAL_CAPTURE"))
	}
	report.Frames = make([]jungleTraversalFrame, n)
	gpu := make([]rendering.GPUFrameTiming, n)
	wall := make([]time.Duration, n)
	setPose := func(i int) {
		p := c.Path[i]
		cam.SetPositionAndLookAtWithUp(p.Eye, p.Eye.Add(p.Forward), p.Up)
	}
	w.buildFields(host)
	w.restage(c, c.Path[0].Eye)
	setPose(0)
	fmt.Printf("Traversal staged %d/%d placements, %d poses\n", w.staged, r.SurfacePlacements, n)
	normal := host.MeshCache().GeometrySettings()
	pressure := normal
	pressure.MemoryBudgetMiB, pressure.UploadBudgetMiB = w.pool, w.upload
	frame, leg := -r.Warmup, 0
	var idle []time.Duration
	profileIdle := os.Getenv("KAIJU_JUNGLE_PROFILE") == "1"
	if profileIdle {
		// Longer diagnostic sample for intermittent allocations. Keep GC
		// and profile serialization outside the measured interval.
		idle = make([]time.Duration, 3600)
	} else if os.Getenv("KAIJU_JUNGLE_REQUIRE_ZERO") == "1" {
		idle = make([]time.Duration, 360)
	}
	var before, after runtime.MemStats
	idleFrame := 0
	var start time.Time
	var poseClock chrono.HighResolutionTimer
	var check func()
	host.AddAnimationUpdate(func(_ float64) {
		if host.Window.Width() != report.Width || host.Window.Height() != report.Height {
			panic("window resized during Jungle traversal")
		}
		if check != nil {
			check()
			return
		}
		if frame < 0 {
			if frame == 20-r.Warmup {
				debug.FreeOSMemory()
				if profileIdle {
					runtime.MemProfileRate = 1
				}
			}
			if !w.custom {
				switch frame {
				case -80:
					view.SetTemporalAA(false)
					if device.RayTracingStats().Denoised {
						view.ResetTemporalHistory()
					}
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
		// Keep idle allocation checks independent of cold-start work and
		// pose barriers. Drain both ends just as the controlled dolly does.
		if idle != nil {
			if idleFrame == 0 {
				if profileIdle {
					writeJungleHeap(w.output, "traversal-before")
				}
				readSettledMemStats(host, &before)
			} else {
				idle[idleFrame-1] = time.Since(start)
			}
			if idleFrame < len(idle) {
				idleFrame++
				start = time.Now()
				return
			}
			readSettledMemStats(host, &after)
			if profileIdle {
				writeJungleHeap(w.output, "traversal-idle")
			}
			summary := jungle.Summarize(idle, before, after)
			report.Idle = &summary
			idle = nil
			fmt.Printf("Traversal idle %+v\n", summary)
			if summary.TotalMallocs != 0 || summary.TotalBytes != 0 {
				w.write(&report)
				panic("traversal idle allocated")
			}
			if profileIdle {
				os.Exit(0)
			}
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
				w.profile.begin(g, n)
			})
		} else if frame <= n {
			wall[frame-1] = poseClock.Elapsed()
			f := &report.Frames[frame-1]
			f.WallMS = float64(wall[frame-1]) / 1e6
			f.Streaming = device.GeometryStreamingStats()
			f.Placements = device.StaticPageStats()
			if device.LogicalDevice.RayQueriesEnabled() {
				rays := device.RayTracingStats()
				f.RayTracing = &rays
			}
			// The drained frame is the preceding pose. Capture it before
			// changing the camera, history, residency window or budgets.
			if slices.Contains(report.MovingPoses, f.Pose) {
				img, err := captureScreenshotImage(host)
				if err != nil {
					panic(err)
				}
				name := fmt.Sprintf("traversal-moving-%03d.png", f.Pose)
				if err := writeScreenshotImage(img, filepath.Join(w.output, name)); err != nil {
					panic(err)
				}
			}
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
				if report.PipelineStatistics == "enabled" {
					if err := checkCascadeStatistics(t.Statistics); err != nil {
						panic(fmt.Errorf("traversal pose %d: %w", i, err))
					}
				}
				report.Frames[i].GPU = t
			}
			w.profile.finish(w.output, c.Width, c.Height, gpu)
			// Exercise the same report as MCP after the final sample has retired.
			// No additional capture, storage or instrumentation during traversal.
			if os.Getenv("KAIJU_JUNGLE_DIAGNOSTICS") == "1" {
				rays := make([]rendering.RayTracingStats, len(report.Frames))
				for i, f := range report.Frames {
					if f.RayTracing != nil {
						rays[i] = *f.RayTracing
					}
				}
				data, err := renderdiag.Report(gpu, rays, nil)
				if err != nil {
					panic(err)
				}
				encoded, err := json.Marshal(data)
				if err != nil {
					panic(err)
				}
				if err = os.WriteFile(filepath.Join(w.output, "render-diagnostics.json"), encoded, 0644); err != nil {
					panic(err)
				}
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
		poseClock.Start()
		setPose(frame)
		f := &report.Frames[frame]
		f.Pose = frame
		eye := c.Path[frame].Eye
		if !w.window.Contains(eye) {
			w.restage(c, eye)
			f.Restaged = true
			f.RestageMS = float64(poseClock.Elapsed()) / 1e6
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
				w.restage(c, eye)
			}
			setPose(id)
			if i > 0 {
				v.InvalidateStaticShadows()
			}
			v.ResetTemporalHistory()
		}
		hold++
		// The opening readback follows exactly 32 non-jittered frames.
		// Give the returning denoiser the same number of samples and the
		// same disk-sampling phase. Keep this out of the timed path.
		if hold < 24 || (i == 0 && hold <= 32 && host.Window.GpuInstance.PrimaryDevice().RayTracingStats().Denoised) {
			return
		}
		stats := v.GeometryStats()
		expectedCache := rendering.MaxCascades
		if w.lighting.MemoryMiB != 0 {
			expectedCache = w.lighting.Cascades()
			if !w.lighting.Cache {
				expectedCache = 0
			}
		}
		if stats.PendingPages != 0 || stats.UploadedBytes != 0 || stats.CachedCascades != expectedCache {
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
