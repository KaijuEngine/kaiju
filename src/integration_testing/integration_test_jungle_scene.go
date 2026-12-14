//go:build debug && editor

package integration_testing

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/tools/jungle"
)

func init() {
	tests["jungle-scene"] = func(host *engine.Host) { testJungleScene(host, false) }
	tests["jungle-traversal"] = func(host *engine.Host) { testJungleScene(host, true) }
}

type jungleSceneReport struct {
	SourceSHA256, GoVersion                                                                string
	SceneSHA256, CameraSHA256, GPUName                                                     string
	DriverVersion                                                                          uint32
	GOMAXPROCS                                                                             int
	Validation, RenderThread, Ranges, SplitInstances                                       bool
	IdleDepth, PathDepth                                                                   jungleDepth
	Width, Height, Warmup                                                                  int
	Source                                                                                 jungle.Totals
	Sky                                                                                    rendering.SkyEnvironment
	IndirectLighting                                                                       rendering.IndirectLighting
	ClusteredLighting, TemporalAA                                                          bool
	ShadowMode, OcclusionMode                                                              string
	PipelineStatistics                                                                     string
	MaskedPrepass                                                                          string
	MaskedPrepassSections                                                                  int
	MaskedShading, VegetationOrdering                                                      bool
	IdleShadows, PathShadows                                                               rendering.ShadowTotals
	IdleShadowGPU, PathShadowGPU                                                           jungleShadowTimings
	SurfacePlacements, StagedPlacements, VirtualSections, InstanceSections, MaskedSections int
	OpeningInstances, OpeningSectionInstances                                              int
	Idle, Path                                                                             jungle.Measurement
	IdleGeometry, PathGeometry                                                             rendering.GeometryStats
	IdleGPU, PathGPU                                                                       jungleGPUReport
	IdleCPU, PathCPU                                                                       map[string]jungleCPUStage
	PathFrames                                                                             []junglePoseTiming
}

// WallMS is the host interval for this pose. Because rendering is pipelined,
// a long GPU pass may cause host backpressure several poses later.
type junglePoseTiming struct {
	BetweenMS, AcquireMS, SetupMS, SubmitMS, PresentMS, PacingMS float64
	Pose, FullCascades, Pages, ShadowDispatches                  int
	WallMS, GPUMS, RecordMS, FenceMS, OpaqueMS                   float64
	ShadowMS                                                     [3]float64
	ShadowCache                                                  [rendering.MaxCascades]rendering.ShadowCacheCounters
	Statistics                                                   *rendering.GPUPipelineStatistics `json:",omitempty"`
}

func junglePoseTimings(wall []time.Duration, gpu []rendering.GPUFrameTiming) []junglePoseTiming {
	if len(wall) != len(gpu) {
		panic("Jungle host and GPU captures differ in length")
	}
	out := make([]junglePoseTiming, len(gpu))
	for i := range gpu {
		s, p := &gpu[i], &out[i]
		if s.Sequence == 0 || s.Dropped != 0 || (i > 0 && s.Sequence != gpu[i-1].Sequence+1) {
			panic(fmt.Sprintf("incomplete GPU capture at Jungle pose %d", i))
		}
		p.Pose, p.FullCascades, p.Pages, p.ShadowDispatches = i, s.FullCascades, s.ShadowPagesUpdated, s.ShadowDispatches
		p.ShadowCache = s.ShadowCache
		p.WallMS, p.GPUMS = float64(wall[i])/1e6, float64(s.Duration)/1e6
		p.RecordMS, p.FenceMS = float64(s.CPU.Record)/1e6, float64(s.CPU.Fence)/1e6
		p.BetweenMS, p.AcquireMS = float64(s.CPU.Between)/1e6, float64(s.CPU.Acquire)/1e6
		p.SetupMS, p.SubmitMS, p.PresentMS = float64(s.CPU.Setup)/1e6, float64(s.CPU.Submit)/1e6, float64(s.CPU.Present)/1e6
		p.PacingMS = float64(s.CPU.Pacing) / 1e6
		if s.Statistics.Supported {
			p.Statistics = &s.Statistics
		}
		for _, pass := range s.Passes[:s.Count] {
			ms := float64(pass.Duration) / 1e6
			switch pass.Name {
			case "opaque":
				p.OpaqueMS += ms
			case "light_offscreen":
				p.ShadowMS[0] += ms
			case "light_offscreen_csm1":
				p.ShadowMS[1] += ms
			case "light_offscreen_csm2":
				p.ShadowMS[2] += ms
			}
		}
	}
	return out
}

type jungleCPUStage struct {
	Samples         int
	MedianMS, P95MS float64
}

// Host preparation and rendering overlap. Summarize the two independently.
func summarizeJungleCPU(frames []rendering.GPUFrameTiming, main []engine.FramePreparationTiming) map[string]jungleCPUStage {
	stages := make(map[string][]time.Duration)
	var sequence uint64
	for _, frame := range frames {
		if frame.Sequence <= sequence {
			continue
		}
		sequence = frame.Sequence
		c := frame.CPU
		stages["between"] = append(stages["between"], c.Between)
		stages["fence"] = append(stages["fence"], c.Fence)
		stages["acquire"] = append(stages["acquire"], c.Acquire)
		stages["setup"] = append(stages["setup"], c.Setup)
		stages["record"] = append(stages["record"], c.Record)
		stages["submit"] = append(stages["submit"], c.Submit)
		stages["present"] = append(stages["present"], c.Present)
		stages["pacing"] = append(stages["pacing"], c.Pacing)
	}
	for _, m := range main {
		stages["hostWait"] = append(stages["hostWait"], m.Wait)
		stages["capture"] = append(stages["capture"], m.Capture)
	}
	report := make(map[string]jungleCPUStage)
	for name, samples := range stages {
		slices.Sort(samples)
		n := len(samples)
		report[name] = jungleCPUStage{n, float64(samples[(n-1)/2]) / 1e6, float64(samples[(95*n-1)/100]) / 1e6}
	}
	return report
}

type jungleDepth struct {
	Splits, Bypasses, Probes uint64
}

func depthDecisions(d rendering.OcclusionTotals) jungleDepth {
	return jungleDepth{d.DepthSplits, d.DepthBypasses, d.DepthProbes}
}

func jungleOcclusionMode() string {
	switch os.Getenv("KAIJU_HIZ_CURRENT") {
	case "adaptive":
		return "adaptive"
	case "1":
		return "current"
	}
	if os.Getenv("KAIJU_HIZ") == "1" && os.Getenv("KAIJU_HIZ_STATIC") == "1" {
		return "static"
	}
	return "off"
}

func (r *jungleSceneReport) checkOcclusion() error {
	idle, moving := r.IdleGeometry.Static, r.PathGeometry.Static
	if idle.Visible+idle.Occluded != r.OpeningSectionInstances {
		return fmt.Errorf("opening view drew %d and occluded %d section instances, expected %d", idle.Visible, idle.Occluded, r.OpeningSectionInstances)
	}
	switch r.OcclusionMode {
	case "adaptive":
		// Bypasses can legitimately yield no rejections, and the endpoints
		// reflect older fenced slots. Validate the whole decision window.
		for _, d := range []jungleDepth{r.IdleDepth, r.PathDepth} {
			if d.Splits+d.Bypasses == 0 || d.Probes > d.Splits {
				return fmt.Errorf("missing or inconsistent adaptive decisions: %+v", d)
			}
		}
	case "current":
		if idle.Occluded <= 0 || moving.Occluded <= 0 {
			return fmt.Errorf("expected current-frame occlusion at rest and in motion, got %d and %d rejections (TAA %t)", idle.Occluded, moving.Occluded, r.TemporalAA)
		}
	case "static":
		if idle.Occluded <= 0 || moving.Occluded != 0 {
			return fmt.Errorf("expected instance occlusion only with matching static camera history")
		}
	case "off":
		if idle.Occluded != 0 || moving.Occluded != 0 {
			return fmt.Errorf("occlusion control unexpectedly rejected %d idle and %d moving instances", idle.Occluded, moving.Occluded)
		}
	}
	return nil
}

type junglePart struct {
	vertices  []vg.Vertex
	indices   []uint32
	hierarchy *vg.Hierarchy
	section   int
	tier      jungle.InstanceTier
}

func cookJunglePrototype(s *jungle.Scene, id int, tiers []jungle.InstanceTier) []junglePart {
	m := s.Meshes[id]
	vertices, indices, err := s.Geometry(id)
	if err != nil {
		panic(err)
	}
	var locked map[matrix.Vec3]bool
	if m.Placements == 1 && len(m.Sections) > 1 {
		locked = make(map[matrix.Vec3]bool)
		owner := make(map[matrix.Vec3]int)
		at := 0
		for i, sec := range m.Sections {
			for _, index := range indices[at : at+3*sec.Triangles] {
				p := vertices[index].Position
				if prev, ok := owner[p]; ok && prev != i {
					locked[p] = true
				}
				owner[p] = i
			}
			at += 3 * sec.Triangles
		}
	}
	var parts []junglePart
	at := 0
	for i, sec := range m.Sections {
		if sec.Triangles == 0 {
			continue
		}
		src := indices[at : at+3*sec.Triangles]
		at += len(src)
		masked := s.Materials[sec.Material].AlphaLinked
		if m.Placements == 1 {
			v, idx := vertices, src
			if len(m.Sections) > 1 {
				v, idx = jungle.CompactSection(vertices, src)
			}
			build := vg.Build
			if masked {
				build = vg.BuildFoliage
			}
			h, err := build(v, idx, locked)
			if err != nil {
				panic(err)
			}
			parts = append(parts, junglePart{vertices: v, indices: idx, hierarchy: h, section: i})
			continue
		}
		lod := jungle.NewSectionLOD(vertices, src, masked)
		for _, t := range tiers {
			target := t.Triangles
			if len(m.Sections) > 1 {
				target = max(6, target*sec.Triangles/m.Triangles)
			}
			v, idx := lod.Simplify(target)
			if len(idx) == 0 {
				panic("empty vegetation section " + m.Name)
			}
			parts = append(parts, junglePart{vertices: v, indices: idx, section: i, tier: t})
		}
	}
	return parts
}

// Use already classified LODs. Small cutouts are cheap to shade and the
// unbounded, full-resolution tier can cost millions of vertices to replay.
func jungleMaskedPrepass(mode string, masked bool, t jungle.InstanceTier) bool {
	return masked && (mode == "all" || (mode == "selective" && t.MinPixels >= 128 && t.MaxPixels != 0))
}

// An unavailable shader or a fallback to interleaved instances must never
// pass an image or timing comparison as a successful prepass.
func (r *jungleSceneReport) checkMaskedDraws(s rendering.StaticInstanceStats) {
	enabled := r.MaskedPrepass != "off"
	if (r.MaskedPrepassSections > 0) != enabled || (s.MaskedDepthDraws > 0) != enabled {
		panic(fmt.Sprintf("Jungle masked prepass %s: selected %d sections, issued %d depth draws",
			r.MaskedPrepass, r.MaskedPrepassSections, s.MaskedDepthDraws))
	}
	if err := r.checkVegetation(s); err != nil {
		panic(err)
	}
}

func (r *jungleSceneReport) checkVegetation(s rendering.StaticInstanceStats) error {
	if (s.MaskedReorderedDraws > 0) != r.VegetationOrdering || s.MaskedReorderedDraws > s.MaskedOrderedDraws {
		return fmt.Errorf("Jungle vegetation ordering=%t moved %d of %d draws", r.VegetationOrdering, s.MaskedReorderedDraws, s.MaskedOrderedDraws)
	}
	if (s.MaskedSpecializedDraws > 0) != r.MaskedShading || (s.MaskedOrderedDraws > 0) != r.VegetationOrdering {
		return fmt.Errorf("Jungle vegetation requested shading=%t ordering=%t, recorded %d specialized and %d ordered draws",
			r.MaskedShading, r.VegetationOrdering, s.MaskedSpecializedDraws, s.MaskedOrderedDraws)
	}
	return nil
}

func testJungleScene(host *engine.Host, traversal bool) {
	start := time.Now()
	root := os.Getenv("KAIJU_JUNGLE")
	s, err := jungle.OpenBenchmark(root)
	if err != nil {
		panic(err)
	}
	models, err := s.AllModels()
	if err != nil {
		panic(err)
	}
	r := &jungleSceneReport{SourceSHA256: s.SourceSHA256, Source: s.Totals, GoVersion: runtime.Version(), Width: host.Window.Width(), Height: host.Window.Height(), Warmup: 180}
	r.OcclusionMode = jungleOcclusionMode()
	props := host.Window.GpuInstance.PhysicalDevice().Properties
	r.GPUName, r.DriverVersion = props.DeviceName, props.DriverVersion
	r.Validation = host.Window.GpuInstance.ValidationEnabled()
	r.PipelineStatistics = junglePipelineMode(host.Window.GpuInstance.PrimaryDevice())
	r.RenderThread, r.GOMAXPROCS = host.RenderThreadActive(), runtime.GOMAXPROCS(0)
	r.Ranges = os.Getenv("KAIJU_JUNGLE_RANGES") != "0"
	r.SplitInstances = os.Getenv("KAIJU_STATIC_SPLIT") != "0" && runtime.GOOS != "darwin" && runtime.GOOS != "ios"
	r.MaskedPrepass = rendering.MaskedPrepassMode()
	r.MaskedShading, r.VegetationOrdering = rendering.MaskedShadingEnabled(), rendering.VegetationOrderingEnabled()
	for _, key := range []string{"KAIJU_MASKED_SHADING", "KAIJU_VEGETATION_ORDER"} {
		if v := os.Getenv(key); v != "" && v != "0" && v != "1" {
			panic(key + " must be 0 or 1")
		}
	}
	if mode := os.Getenv("KAIJU_MASKED_PREPASS"); mode != "" && mode != r.MaskedPrepass {
		panic("KAIJU_MASKED_PREPASS must be off, selective or all")
	}
	if r.MaskedPrepass != "off" && !r.SplitInstances {
		panic("Jungle masked depth prepass requires split static instances")
	}
	if (r.MaskedShading || r.VegetationOrdering) && (!r.SplitInstances || r.MaskedPrepass != "off") {
		panic("Jungle vegetation comparison requires split static instances and KAIJU_MASKED_PREPASS=off")
	}
	manifest, err := os.ReadFile(filepath.Join(root, "scene.json"))
	if err != nil {
		panic(err)
	}
	r.SceneSHA256 = fmt.Sprintf("%x", sha256.Sum256(manifest))
	output := jungleOutput(root)
	if err := os.MkdirAll(output, 0755); err != nil {
		panic(err)
	}
	settings := vg.DefaultSettings()
	settings.MemoryBudgetMiB = 512
	settings.UploadBudgetMiB = 16
	settings.PixelError = 2
	host.MeshCache().SetGeometrySettings(settings)
	cam := host.PrimaryCamera().(*cameras.StandardCamera)
	c := s.Camera
	var walk *jungleWalk
	if traversal {
		walk = newJungleWalk(&c, r, output)
	}
	c.Width, c.Height = r.Width, r.Height
	camera, err := json.Marshal(c)
	if err != nil {
		panic(err)
	}
	r.CameraSHA256 = fmt.Sprintf("%x", sha256.Sum256(camera))
	cam.SetProperties(c.VerticalFOV, c.Near, c.Far, float32(c.Width), float32(c.Height))
	cam.SetShadowDistance(128)
	light := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(), host.AssetDatabase(), host.MaterialCache(), rendering.LightTypeDirectional)
	world, err := s.SkyLight()
	if err != nil {
		panic(err)
	}
	light.SetDirection(world.SunDirection)
	if os.Getenv("KAIJU_JUNGLE_SKY") == "0" {
		// Fixed-light control for the same camera, materials and geometry.
		light.SetDiffuse(matrix.Vec3{1, .635, .247})
		light.SetIntensity(7)
		light.SetAmbient(matrix.Vec3{.32, .38, .48})
		host.SetSwapChainClearColor(matrix.Color{.82, .9, 1, 1})
	} else {
		atmosphere := rendering.SkyAtmosphere{
			Altitude: world.Altitude, AirDensity: world.AirDensity, AerosolDensity: world.AerosolDensity,
			OzoneDensity: world.OzoneDensity, GroundAlbedo: world.GroundAlbedo,
		}
		r.Sky = atmosphere.Environment(world.SunDirection.Negative(), world.Strength, world.SunIntensity)
		// Fixed camera exposure and leaf transmission for both benchmark intervals.
		r.Sky.Exposure = 1.4
		r.Sky.Transmission = .30
		view, _ := host.RenderViews.Default()
		view.SetSkyEnvironment(r.Sky)
		if os.Getenv("KAIJU_JUNGLE_INDIRECT") != "0" {
			r.IndirectLighting = rendering.IndirectLighting{Radius: 1.2, Strength: .9, Bounce: .4}
			view.SetIndirectLighting(r.IndirectLighting)
		}
		r.ClusteredLighting = os.Getenv("KAIJU_JUNGLE_CLUSTERED") != "0"
		// Only the history experiment requires unjittered raster samples.
		r.TemporalAA = os.Getenv("KAIJU_JUNGLE_TAA") != "0" && !jungleShadowCheckEnabled() && r.OcclusionMode != "static"
		view.SetClusteredLighting(r.ClusteredLighting)
		view.SetTemporalAA(r.TemporalAA)
		light.SetDiffuse(r.Sky.SunRadiance)
		light.SetIntensity(1)
		light.SetAmbient(matrix.Vec3Zero())
	}
	if r.MaskedShading && !r.ClusteredLighting {
		panic("Jungle masked shading requires sky and clustered lighting")
	}
	addJungleSun(host, light)
	var window jungle.PathWindow
	if walk == nil {
		window = c.Window(192)
	}
	opening := c.Frustum(0)
	fmt.Println("Jungle Ruins loading", r.Source.Instances, "placements at", r.Width, r.Height)
	// Cook pure mesh data concurrently. Register assets and drawings on the
	// host thread in export order to keep the submission order deterministic.
	cooked := make([][]junglePart, len(models))
	staged := make([]int, len(models))
	var wg sync.WaitGroup
	jobs := make(chan int, len(models))
	for range min(runtime.GOMAXPROCS(0), 4) {
		wg.Go(func() {
			for i := range jobs {
				m := s.Meshes[i]
				if m.Placements == 1 {
					staged[i] = 1
					cooked[i] = cookJunglePrototype(s, i, nil)
				} else if walk != nil {
					// Prepare topology once. Placement residency is driven by
					// the live eye, never by the envelope of the recorded path.
					tiers := jungle.InstanceTiers(m)
					cooked[i] = cookJunglePrototype(s, i, tiers[:])
				} else {
					tiers, n := window.Tiers(m, models[i])
					staged[i] = n
					if n > 0 {
						tiers = slices.DeleteFunc(tiers, func(t jungle.InstanceTier) bool { return len(t.Models) == 0 })
						cooked[i] = cookJunglePrototype(s, i, tiers)
					}
				}
			}
		})
	}
	for i, m := range s.Meshes {
		if m.Triangles == 0 {
			continue
		}
		r.SurfacePlacements += m.Placements
		jobs <- i
		if m.Placements > 1 {
			// Independent of the loading volume and of GPU detail selection.
			// Every visible prototype must contribute each section exactly once.
			bounds := geometry.AABBFromMinMax(m.Low, m.High)
			for _, world := range models[i] {
				box := bounds.Transform(world)
				if box.IntersectsFrustum(opening) {
					r.OpeningInstances++
					r.OpeningSectionInstances += len(m.Sections)
				}
			}
		}
	}
	close(jobs)
	wg.Wait()
	fmt.Println("Jungle Ruins cooked", time.Since(start))
	if walk != nil {
		walk.initScene(s.Meshes, models)
	}
	for id, parts := range cooked {
		m := s.Meshes[id]
		r.StagedPlacements += staged[id]
		for j, part := range parts {
			material := s.Materials[m.Sections[part.section].Material]
			mat, sd, err := jungleSceneMaterial(host, root, material, 1024)
			if err != nil {
				panic(err)
			}
			key := fmt.Sprintf("jungle-scene-%d-%d", id, j)
			d := rendering.Drawing{Material: mat, ShaderData: sd}
			if material.AlphaLinked {
				r.MaskedSections++
			}
			if part.hierarchy != nil {
				sd.SetModel(models[id][0])
				d.Mesh = host.MeshCache().MeshWithGeometry(key, part.vertices, part.indices, part.hierarchy)
				d.ViewCuller = &host.Cameras.Primary
				r.VirtualSections++
			} else {
				t := part.tier
				d.Mesh = host.MeshCache().Mesh(key, part.vertices, part.indices)
				if walk != nil {
					walk.addPart(id, t, d, material.AlphaLinked)
					continue
				}
				d.Static, err = rendering.NewStaticInstanceLOD(d.Mesh, t.Models, geometry.AABBFromMinMax(m.Low, m.High), t.MinPixels, t.MaxPixels)
				if err != nil {
					panic(err)
				}
				if r.Ranges {
					d.Static.EnableRangeCulling()
				}
				configureJungleField(&d, r, t, material.AlphaLinked)
				if jungleMaskedPrepass(r.MaskedPrepass, material.AlphaLinked, t) {
					r.MaskedPrepassSections++
				}
				r.InstanceSections++
			}
			host.Drawings.AddDrawing(d)
		}
	}
	if walk != nil {
		walk.run(host, c)
		return
	}
	fmt.Printf("Jungle Ruins staged %d/%d surfaces, %d virtual sections, %d instance sections (%d masked) in %s\n", r.StagedPlacements, r.SurfacePlacements, r.VirtualSections, r.InstanceSections, r.MaskedSections, time.Since(start))
	runJungleScene(host, c, world.SunDirection, output, r)
}

func configureJungleField(d *rendering.Drawing, r *jungleSceneReport, t jungle.InstanceTier, masked bool) {
	d.SkipShadows = !t.CastsShadow
	if r.VegetationOrdering && masked {
		d.Static.SetMaskedFrontToBack(true)
	}
	if jungleMaskedPrepass(r.MaskedPrepass, masked, t) {
		d.Static.SetMaskedDepthPrepass(true)
	}
	// Large projected tiers rarely disappear behind the depth pyramid.
	if t.MinPixels >= 128 {
		d.Static.SetDepthOccluder(true)
		if masked {
			d.Sort = -1
		}
	}
}

func runJungleScene(host *engine.Host, c jungle.Camera, sun matrix.Vec3, output string, r *jungleSceneReport) {
	cam := host.PrimaryCamera().(*cameras.StandardCamera)
	pose := func(i int) {
		p := c.Path[i]
		cam.SetPositionAndLookAtWithUp(p.Eye, p.Eye.Add(p.Forward), p.Up)
	}
	pose(0)
	device := host.Window.GpuInstance.PrimaryDevice()
	device.SetGPUTimingEnabled(true)
	view, _ := host.RenderViews.Default()
	view.SetStaticShadowCache(true)
	r.ShadowMode = configureJungleShadows(view, os.Getenv("KAIJU_JUNGLE_SHADOWS"))
	if mode := os.Getenv("KAIJU_JUNGLE_OPAQUE_CHECK"); mode != "" && mode != "0" {
		checkJungleOpaque(host, view, c, r, output, mode, pose)
		return
	}
	if jungleShadowCheckEnabled() {
		if r.ShadowMode != "incremental" && r.ShadowMode != "ring" {
			panic("shadow verification requires incremental shadows")
		}
		checkJungleShadows(host, view, c.Path, sun, output, r.Warmup)
		return
	}
	// The host and renderer can overlap. Synchronize only outside measurement
	// windows to count every published frame without serializing the benchmark.
	var baseline rendering.ShadowTotals
	var depthBaseline rendering.OcclusionTotals
	const idle = 360
	end := idle + len(c.Path)
	cpu := make([]time.Duration, end)
	gpu := make([]rendering.GPUFrameTiming, end)
	var prep engine.FramePreparationTiming
	var main []engine.FramePreparationTiming
	if host.RenderThreadActive() {
		main = make([]engine.FramePreparationTiming, end)
		host.TrackFramePreparation(&prep)
	}
	var before, after runtime.MemStats
	var last time.Time
	profile := os.Getenv("KAIJU_JUNGLE_PROFILE") == "1"
	profilePath := os.Getenv("KAIJU_JUNGLE_PROFILE") == "path"
	frame := -r.Warmup
	// Drive the camera on the host thread. Registering the benchmark as a
	// gameplay job would turn a single idle updater into a parallel batch.
	host.AddAnimationUpdate(func(_ float64) {
		defer func() { frame++ }()
		if frame < 0 {
			if frame == -r.Warmup+20 {
				fmt.Println("Jungle Ruins warming up", view.GeometryStats())
				// The one-time cook drops gigabytes of corner and placement
				// scratch. Reclaim it here, before the timed steady state, so
				// the background scavenger needn't pace that work over the shot.
				debug.FreeOSMemory()
				if profile || profilePath {
					runtime.MemProfileRate = 1
				}
			}
			if frame == -24 {
				img, err := captureScreenshotImage(host)
				if err != nil {
					panic(err)
				}
				if err = writeScreenshotImage(img, filepath.Join(output, "scene.png")); err != nil {
					panic(err)
				}
			}
			return
		}
		if frame == 0 {
			host.RunOnRenderThread(func(g *rendering.GPUDevice) { g.CaptureGPUTimings(gpu) })
			baseline = view.ShadowTotals()
			depthBaseline = view.OcclusionTotals()
			if profile {
				writeJungleHeap(output, "scene-before")
			}
			readSettledMemStats(host, &before)
			last = time.Now()
			return
		}
		if frame > end {
			if err := host.WaitForRenderThread(); err != nil {
				panic(err)
			}
			supported := device.GPUTiming().Supported
			if view.GeometryStats().ShadowFeedbackFrame < r.PathGeometry.ShadowFrame || (supported && gpu[end-1].Sequence == 0) {
				if frame > end+32 {
					panic("timed out waiting for shadow or GPU timing feedback")
				}
				return
			}
			// No shadow dispatches occur during the preceding settled idle
			// interval. Include only the missing tail of the moving interval.
			feedback := view.ShadowTotals().Since(baseline)
			r.PathShadows.ShadowStripCandidates = feedback.ShadowStripCandidates
			r.PathShadows.ShadowStripVisible = feedback.ShadowStripVisible
			r.PathShadows.ShadowFullCandidates = feedback.ShadowFullCandidates
			r.PathShadows.ShadowFullVisible = feedback.ShadowFullVisible
			if r.PipelineStatistics == "enabled" {
				if err := checkJunglePipeline(gpu, idle, r.MaskedPrepass != "off"); err != nil {
					panic(err)
				}
			}
			if supported {
				r.PathFrames = junglePoseTimings(cpu[idle:], gpu[idle:])
			}
			trim := min(8, (len(c.Path)-1)/2)
			stationary, moving := gpu[8:idle-8], gpu[idle+trim:end-trim]
			r.IdleCPU = summarizeJungleCPU(stationary, main[:min(idle, len(main))])
			r.PathCPU = summarizeJungleCPU(moving, main[min(idle, len(main)):])
			r.IdleGPU = summarizeGPU(stationary)
			r.PathGPU = summarizeGPU(moving)
			r.IdleShadowGPU = summarizeShadowGPU(stationary)
			r.PathShadowGPU = summarizeShadowGPU(moving)
			finishJungleScene(output, r)
			return
		}
		now := time.Now()
		cpu[frame-1] = now.Sub(last)
		if main != nil {
			main[frame-1] = prep
		}
		last = now
		if frame == idle {
			readSettledMemStats(host, &after)
			if profile {
				writeJungleHeap(output, "scene-idle")
				os.Exit(0)
			}
			r.Idle = jungle.Summarize(cpu[:idle], before, after)
			total := view.ShadowTotals()
			r.IdleShadows = total.Since(baseline)
			depth := view.OcclusionTotals()
			r.IdleDepth = depthDecisions(depth.Since(depthBaseline))
			depthBaseline = depth
			baseline = total
			r.IdleGeometry = view.GeometryStats()
			fmt.Println("Idle", r.Idle, r.IdleGeometry)
			if profilePath {
				writeJungleHeap(output, "scene-path-before")
			}
			readSettledMemStats(host, &before)
			last = time.Now()
		}
		if frame >= idle && frame < end {
			pose(frame - idle)
		}
		if frame != end {
			return
		}
		readSettledMemStats(host, &after)
		// Summarize sorts its input. Keep the original host intervals in pose order.
		r.Path = jungle.Summarize(slices.Clone(cpu[idle:]), before, after)
		if profilePath {
			writeJungleHeap(output, "scene-path-after")
			os.Exit(0)
		}
		r.PathShadows = view.ShadowTotals().Since(baseline)
		r.PathDepth = depthDecisions(view.OcclusionTotals().Since(depthBaseline))
		r.PathGeometry = view.GeometryStats()
	})
}

func finishJungleScene(output string, r *jungleSceneReport) {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		panic(err)
	}
	fmt.Println(string(data))
	if err := r.checkOcclusion(); err != nil {
		panic(err)
	}
	validateJungleShadows(r)
	if r.IdleGeometry.CachedCascades != 3 || r.PathGeometry.Static.Dispatches == 0 {
		panic("unexpected shadow or instance cache state")
	}
	for _, stats := range []rendering.GeometryStats{r.IdleGeometry, r.PathGeometry} {
		r.checkMaskedDraws(stats.Static)
		if stats.Triangles == 0 || stats.IndirectPages == 0 || (stats.ShadowGPUPlacements == 0 && stats.CachedCascades == 0) || stats.Static.Visible == 0 || stats.Static.IndirectDraws == 0 || stats.Static.DirectDraws != 0 || r.MaskedSections == 0 {
			panic("incomplete Jungle Ruins draw")
		}
	}
	if r.IdleGPU.Supported && (r.IdleGPU.Samples == 0 || r.PathGPU.Samples == 0) {
		panic("missing scene GPU timing")
	}
	if r.TemporalAA && r.IdleGPU.Supported && (r.IdleGPU.PassMedianMS["temporal"] <= 0 || r.PathGPU.PassMedianMS["temporal"] <= 0) {
		panic("missing temporal resolve")
	}
	if os.Getenv("KAIJU_JUNGLE_REQUIRE_ZERO") == "1" && (r.Idle.TotalMallocs != 0 || r.Idle.TotalBytes != 0) {
		panic(fmt.Sprintf("idle frames allocated %d objects, %d bytes", r.Idle.TotalMallocs, r.Idle.TotalBytes))
	}
	if err = os.WriteFile(filepath.Join(output, "scene-report.json"), data, 0644); err != nil {
		panic(err)
	}
	os.Exit(0)
}
