//go:build debug && editor

package integration_testing

import (
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/tools/jungle"
)

func init() { tests["jungle-pyramid"] = testJunglePyramid }

// Deliberately isolate the opaque pyramid. This is a repeatable VG and
// material workload on the current renderer, not a full forest frame time.
func testJunglePyramid(host *engine.Host) {
	root := os.Getenv("KAIJU_JUNGLE")
	s, err := jungle.Open(root)
	if err != nil {
		panic(err)
	}
	id := -1
	for i, m := range s.Meshes {
		if m.Name == "Pyramid_EmitterShell" {
			id = i
			break
		}
	}
	if id < 0 || s.Meshes[id].Triangles != 303580 {
		panic("missing Jungle Ruins pyramid")
	}
	verts, indices, err := s.Geometry(id)
	if err != nil {
		panic(err)
	}
	mesh := s.Meshes[id]
	// Keep shared section borders fixed during independent simplification.
	owner := map[matrix.Vec3]int{}
	locked := map[matrix.Vec3]bool{}
	at := 0
	for i, sec := range mesh.Sections {
		for _, index := range indices[at : at+3*sec.Triangles] {
			p := verts[index].Position
			if prev, ok := owner[p]; ok && prev != i {
				locked[p] = true
			}
			owner[p] = i
		}
		at += 3 * sec.Triangles
	}
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionPBR)
	if err != nil {
		panic(err)
	}
	entity := engine.NewEntity(host.WorkGroup())
	at = 0
	for i, sec := range mesh.Sections {
		material := s.Materials[sec.Material]
		images := junglePyramidTextures(host, root, material)
		// Compact each section before uploading the original or building its hierarchy.
		var vertices []rendering.Vertex
		remap := make(map[uint32]uint32)
		local := make([]uint32, 3*sec.Triangles)
		for j, index := range indices[at : at+len(local)] {
			k, ok := remap[index]
			if !ok {
				k = uint32(len(vertices))
				remap[index] = k
				vertices = append(vertices, verts[index])
			}
			local[j] = k
		}
		at += len(local)
		h, err := vg.Build(vertices, local, locked)
		if err != nil {
			panic(err)
		}
		key := fmt.Sprintf("jungle-pyramid-%d", i)
		part := host.MeshCache().MeshWithGeometry(key, vertices, local, h)
		sd := shader_data_registry.Create("pbr").(*shader_data_registry.ShaderDataPBR)
		sd.MeRoEmAo[0] = 0
		entity.OnDestroy.Add(sd.Destroy)
		host.Drawings.AddDrawing(rendering.Drawing{Material: mat.CreateInstance(images), Mesh: part, ShaderData: sd, Transform: &entity.Transform, ViewCuller: &host.Cameras.Primary})
	}
	light := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(), host.AssetDatabase(), host.MaterialCache(), rendering.LightTypeDirectional)
	light.SetDirection(matrix.Vec3{-.7, -1, -.45}.Normal())
	light.SetIntensity(4)
	light.SetAmbient(matrix.Vec3{.22, .24, .28})
	light.SetCastsShadows(true)
	sun := engine.NewEntity(host.WorkGroup())
	host.Lighting().Lights.Add(&sun.Transform, light)
	host.SetFrameRateLimit(0)
	host.SetSwapChainClearColor(matrix.Color{.24, .34, .44, 1})
	runPyramidFrames(host, root, s.SourceSHA256, mesh)
}

// This fixture uses three PNGs per stone material. PBR already decodes the
// base color in the shader. Pack roughness in G with neutral AO and metal.
func junglePyramidTextures(host *engine.Host, root string, mat jungle.Material) []*rendering.Texture {
	images := make([]*rendering.Texture, 4)
	for _, raw := range mat.Nodes {
		var n struct{ Path string }
		if err := json.Unmarshal(raw, &n); err != nil {
			panic(err)
		}
		if n.Path == "" {
			continue
		}
		if !filepath.IsLocal(n.Path) {
			panic("invalid image path")
		}
		slot := -1
		for i, suffix := range []string{"_BaseColor.png", "_Normal.png", "_Roughness.png"} {
			if strings.HasSuffix(n.Path, suffix) {
				slot = i
			}
		}
		if slot < 0 {
			panic(n.Path)
		}
		file, err := os.Open(filepath.Join(root, n.Path))
		if err != nil {
			panic(err)
		}
		img, err := png.Decode(file)
		file.Close()
		if err != nil {
			panic(err)
		}
		rgba := image.NewNRGBA(img.Bounds())
		draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
		if slot == 2 {
			for i := 0; i < len(rgba.Pix); i += 4 {
				rgba.Pix[i], rgba.Pix[i+1], rgba.Pix[i+2], rgba.Pix[i+3] = 255, rgba.Pix[i], 0, 255
			}
		}
		images[slot], err = host.TextureCache().InsertRawLinearTextureWithPriority(n.Path+".raw", rgba.Pix, rgba.Rect.Dx(), rgba.Rect.Dy(), textures.TextureFilterLinear, rendering.TextureUploadPriorityHigh)
		if err != nil {
			panic(err)
		}
	}
	var err error
	images[3], err = host.TextureCache().Texture(assets.TextureBlankSquare, textures.TextureFilterLinear)
	if err != nil {
		panic(err)
	}
	for _, im := range images {
		if im == nil {
			panic("missing pyramid texture for " + mat.Name)
		}
	}
	return images
}

type pyramidReport struct {
	SourceSHA256, GoVersion         string
	Width, Height, Sections, Warmup int
	GOMAXPROCS                      int
	RenderThread, VerifyGeometry    bool
	Idle, Orbit                     jungle.Measurement
	IdleGeometry, OrbitGeometry     rendering.GeometryStats
	IdleGPU, OrbitGPU               jungleGPUReport
}

type jungleGPUReport struct {
	Supported              bool
	Samples, DroppedPasses int
	MedianMS, P95MS        float64
	PassMedianMS           map[string]float64
}

// GPU results arrive behind the frame loop. Drop a transition window on
// either side of the change in camera motion and deduplicate completed slots.
func summarizeGPU(samples []rendering.GPUFrameTiming) jungleGPUReport {
	r := jungleGPUReport{PassMedianMS: make(map[string]float64)}
	var durations []time.Duration
	passes := make(map[string][]time.Duration)
	var sequence uint64
	for _, s := range samples {
		r.Supported = r.Supported || s.Supported
		if s.Sequence <= sequence {
			continue
		}
		sequence = s.Sequence
		durations = append(durations, s.Duration)
		r.DroppedPasses += s.Dropped
		for _, p := range s.Passes[:s.Count] {
			passes[p.Name] = append(passes[p.Name], p.Duration)
		}
	}
	r.Samples = len(durations)
	if len(durations) > 0 {
		slices.Sort(durations)
		r.MedianMS = float64(durations[(len(durations)-1)/2]) / 1e6
		r.P95MS = float64(durations[(95*len(durations)-1)/100]) / 1e6
	}
	for k, t := range passes {
		slices.Sort(t)
		r.PassMedianMS[k] = float64(t[(len(t)-1)/2]) / 1e6
	}
	return r
}

func runPyramidFrames(host *engine.Host, root, sha string, mesh jungle.Mesh) {
	profile := os.Getenv("KAIJU_JUNGLE_PROFILE") == "1"
	if profile {
		runtime.MemProfileRate = 1
	}
	cam := host.PrimaryCamera()
	cam.SetProperties(43, .1, 180, float32(host.Window.Width()), float32(host.Window.Height()))
	view, _ := host.RenderViews.Default()
	center := mesh.Low.Add(mesh.High).Scale(.5)
	warmup := 120
	if raw := os.Getenv("KAIJU_JUNGLE_WARMUP"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			panic("KAIJU_JUNGLE_WARMUP must be a non-negative frame count")
		}
		warmup = n
	}
	const frames = 360
	device := host.Window.GpuInstance.PrimaryDevice()
	device.SetGPUTimingEnabled(true)
	var timings [frames * 2]rendering.GPUFrameTiming
	pose := func(i int) {
		a := matrix.Deg2Rad(matrix.Float(i) + 30)
		eye := center.Add(matrix.Vec3{matrix.Sin(a) * 64, 17, matrix.Cos(a) * 64})
		cam.SetPositionAndLookAt(eye, center)
	}
	pose(0)
	report := pyramidReport{
		SourceSHA256: sha, GoVersion: runtime.Version(), GOMAXPROCS: runtime.GOMAXPROCS(0),
		Width: host.Window.Width(), Height: host.Window.Height(), Sections: len(mesh.Sections), Warmup: warmup,
		RenderThread: host.RenderThreadActive(), VerifyGeometry: os.Getenv("KAIJU_VERIFY_GEOMETRY") == "1",
	}
	var samples [frames]time.Duration
	var before, after runtime.MemStats
	var last time.Time
	frame := -warmup
	host.Updater.AddUpdate(func(_ float64) {
		if frame < 0 {
			frame++
			return
		}
		if frame == 0 {
			if profile {
				writeJungleProfile(root, "before")
			}
			runtime.ReadMemStats(&before)
			last = time.Now()
		} else if frame <= frames*2 {
			now := time.Now()
			samples[(frame-1)%frames] = now.Sub(last)
			last = now
			timings[frame-1] = device.GPUTiming()
			if frame%frames == 0 {
				runtime.ReadMemStats(&after)
				stats := view.GeometryStats()
				if stats.Triangles == 0 || stats.SourceTriangles != int(mesh.Triangles) || stats.IndirectPages == 0 {
					panic("missing virtualized pyramid geometry")
				}
				if report.VerifyGeometry && stats.VerifiedGPUFrames == 0 {
					panic("indirect command verification did not run")
				}
				if frame == frames {
					if profile {
						writeJungleProfile(root, "idle")
						os.Exit(0)
					}
					report.Idle = jungle.Summarize(samples[:], before, after)
					report.IdleGeometry = stats
					runtime.ReadMemStats(&before)
					last = time.Now()
				} else {
					report.Orbit = jungle.Summarize(samples[:], before, after)
					report.OrbitGeometry = stats
					report.IdleGPU = summarizeGPU(timings[8 : frames-8])
					report.OrbitGPU = summarizeGPU(timings[frames+8 : 2*frames-8])
					pose(0)
					host.RunAfterFrames(8, func() {
						img, err := captureScreenshotImage(host)
						if err != nil {
							panic(err)
						}
						if err = writeScreenshotImage(img, filepath.Join(root, "pyramid.png")); err != nil {
							panic(err)
						}
						data, err := json.MarshalIndent(report, "", "  ")
						if err != nil {
							panic(err)
						}
						if err = os.WriteFile(filepath.Join(root, "pyramid.json"), data, 0644); err != nil {
							panic(err)
						}
						fmt.Println(string(data))
						if report.IdleGPU.Supported && (report.IdleGPU.Samples == 0 || report.OrbitGPU.Samples == 0) {
							panic("missing GPU timing results")
						}
						if os.Getenv("KAIJU_JUNGLE_REQUIRE_ZERO") == "1" && report.Idle.TotalMallocs != 0 {
							panic(fmt.Sprintf("idle benchmark allocated %d objects", report.Idle.TotalMallocs))
						}
						os.Exit(0)
					})
				}
			}
		}
		if frame >= frames && frame < frames*2 {
			pose(frame - frames)
		}
		frame++
	})
}

// Profile in a separate process run so GC and heap sampling do not pollute
// timing data. Compare the two snapshots with go tool pprof -base.
func writeJungleProfile(root, name string) {
	runtime.GC()
	runtime.GC()
	f, err := os.Create(filepath.Join(root, "pyramid-"+name+".pprof"))
	if err != nil {
		panic(err)
	}
	if err = pprof.Lookup("allocs").WriteTo(f, 0); err != nil {
		panic(err)
	}
	if err = f.Close(); err != nil {
		panic(err)
	}
}
