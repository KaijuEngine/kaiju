//go:build debug && editor

package integration_testing

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strconv"
	"time"

	"golang.org/x/image/tiff"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/tools/jungle"
)

func init() {
	tests["jungle-pyramid"] = testJunglePyramid
	tests["jungle-terrain"] = testJungleTerrain
}

func jungleOutput(root string) string {
	if output := os.Getenv("KAIJU_JUNGLE_OUTPUT"); output != "" {
		return output
	}
	return root
}

// Deliberately isolate the opaque pyramid. This is a repeatable VG and
// material workload on the current renderer, not a full forest frame time.
func testJunglePyramid(host *engine.Host) {
	root, sha, mesh := loadJungleMesh(host, "Pyramid_EmitterShell", 303580)
	runPyramidFrames(host, root, sha, mesh)
}

func loadJungleMesh(host *engine.Host, name string, triangles int) (string, string, jungle.Mesh) {
	root := os.Getenv("KAIJU_JUNGLE")
	s, err := jungle.Open(root)
	if err != nil {
		panic(err)
	}
	id := -1
	for i, m := range s.Meshes {
		if m.Name == name {
			id = i
			break
		}
	}
	if id < 0 || s.Meshes[id].Triangles != triangles {
		panic("unexpected Jungle Ruins mesh " + name)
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
		images := jungleTextures(host, root, material)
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
		key := fmt.Sprintf("jungle-%s-%d", name, i)
		part := host.MeshCache().MeshWithGeometry(key, vertices, local, h)
		sd := shader_data_registry.Create("pbr").(*shader_data_registry.ShaderDataPBR)
		entity.OnDestroy.Add(sd.Destroy)
		host.Drawings.AddDrawing(rendering.Drawing{Material: mat.CreateInstance(images), Mesh: part, ShaderData: sd, Transform: &entity.Transform, ViewCuller: &host.Cameras.Primary})
	}
	setupJungleSun(host)
	return jungleOutput(root), s.SourceSHA256, mesh
}

func setupJungleSun(host *engine.Host) {
	light := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(), host.AssetDatabase(), host.MaterialCache(), rendering.LightTypeDirectional)
	light.SetDirection(matrix.Vec3{-.7, -1, -.45}.Normal())
	light.SetIntensity(4)
	light.SetAmbient(matrix.Vec3{.22, .24, .28})
	light.SetCastsShadows(true)
	sun := engine.NewEntity(host.WorkGroup())
	host.Lighting().Lights.Add(&sun.Transform, light)
	host.SetFrameRateLimit(0)
	host.SetSwapChainClearColor(matrix.Color{.24, .34, .44, 1})
}

func jungleImage(root, path string) *image.NRGBA {
	file, err := os.Open(filepath.Join(root, path))
	if err != nil {
		panic(err)
	}
	defer file.Close()
	img, _, err := image.Decode(file)
	if err != nil {
		panic(err)
	}
	if raw, ok := img.(*image.NRGBA); ok {
		return raw
	}
	rgba := image.NewNRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	return rgba
}

// Upload linear UNORM. The PBR shader decodes only base color as sRGB.
// The fixture uses grayscale roughness and metallic maps on the same UVs.
func jungleTextures(host *engine.Host, root string, mat jungle.Material) []*rendering.Texture {
	maps, err := mat.PBRMaps()
	if err != nil {
		panic(err)
	}
	images := make([]*rendering.Texture, 4)
	for slot, path := range []string{maps.BaseColor, maps.Normal, maps.Roughness} {
		var rgba *image.NRGBA
		if slot == 0 && mat.AlphaLinked && filepath.Ext(path) == ".tif" {
			rgba, err = jungleCutoutTIFF(filepath.Join(root, path))
			if err != nil {
				panic(err)
			}
		} else {
			rgba = jungleImage(root, path)
		}
		if slot == 2 {
			var metal *image.NRGBA
			if maps.Metallic != "" {
				metal = jungleImage(root, maps.Metallic)
				if metal.Bounds() != rgba.Bounds() {
					panic("mismatched metallic and roughness dimensions for " + mat.Name)
				}
			}
			for i := 0; i < len(rgba.Pix); i += 4 {
				var m byte
				if metal != nil {
					m = metal.Pix[i]
				}
				rgba.Pix[i], rgba.Pix[i+1], rgba.Pix[i+2], rgba.Pix[i+3] = 255, rgba.Pix[i], m, 255
			}
			path += ".orm." + maps.Metallic
		}
		images[slot], err = host.TextureCache().InsertRawLinearTextureWithPriority(path+".raw", rgba.Pix, rgba.Rect.Dx(), rgba.Rect.Dy(), textures.TextureFilterLinear, rendering.TextureUploadPriorityHigh)
		if err != nil {
			panic(err)
		}
	}
	images[3], err = host.TextureCache().Texture(assets.TextureBlankSquare, textures.TextureFilterLinear)
	if err != nil {
		panic(err)
	}
	return images
}

// These Photoshop TIFFs mark the fourth sample as unspecified. Only when
// Blender explicitly links this image's Alpha socket, interpret that sample
// as straight alpha in the decoder's private copy. Leave source bytes intact.
func jungleCutoutTIFF(path string) (*image.NRGBA, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) < 8 || string(data[:4]) != "II*\x00" {
		return nil, fmt.Errorf("expected little-endian TIFF: %s", path)
	}
	le := binary.LittleEndian
	at := int(le.Uint32(data[4:]))
	if at < 8 || at > len(data)-2 {
		return nil, fmt.Errorf("invalid TIFF directory")
	}
	count := int(le.Uint16(data[at:]))
	at += 2
	if count > (len(data)-at)/12 {
		return nil, fmt.Errorf("truncated TIFF directory")
	}
	for range count {
		entry := data[at : at+12]
		if le.Uint16(entry) == 338 && le.Uint16(entry[2:]) == 3 && le.Uint32(entry[4:]) == 1 && le.Uint16(entry[8:]) == 0 {
			le.PutUint16(entry[8:], 2)
		}
		at += 12
	}
	img, err := tiff.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	rgba, ok := img.(*image.NRGBA)
	if !ok {
		return nil, fmt.Errorf("expected RGBA8 cutout: %s", path)
	}
	return rgba, nil
}

type pyramidReport struct {
	Difference                      geometryDifference
	SourceSHA256, GoVersion         string
	Width, Height, Sections, Warmup int
	GOMAXPROCS                      int
	RenderThread, VerifyGeometry    bool
	DepthPyramid, StaticOcclusion   bool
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
	profileOrbit := os.Getenv("KAIJU_JUNGLE_PROFILE") == "orbit"
	profile := os.Getenv("KAIJU_JUNGLE_PROFILE") == "1" || profileOrbit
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
		DepthPyramid: os.Getenv("KAIJU_HIZ") == "1", StaticOcclusion: os.Getenv("KAIJU_HIZ") == "1" && os.Getenv("KAIJU_HIZ_STATIC") == "1",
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
					if profile && !profileOrbit {
						writeJungleProfile(root, "idle")
						os.Exit(0)
					}
					if profileOrbit {
						writeJungleProfile(root, "pre-orbit")
					}
					report.Idle = jungle.Summarize(samples[:], before, after)
					report.IdleGeometry = stats
					runtime.ReadMemStats(&before)
					last = time.Now()
				} else {
					if profileOrbit {
						writeJungleProfile(root, "orbit")
						os.Exit(0)
					}
					report.Orbit = jungle.Summarize(samples[:], before, after)
					report.OrbitGeometry = stats
					report.IdleGPU = summarizeGPU(timings[8 : frames-8])
					report.OrbitGPU = summarizeGPU(timings[frames+8 : 2*frames-8])
					pose(0)
					checkJungleImage(host, root, "pyramid", mesh.Triangles, 8, func(stats rendering.GeometryStats, diff geometryDifference) {
						report.Difference = diff
						data, err := json.MarshalIndent(report, "", "  ")
						if err != nil {
							panic(err)
						}
						if err = os.WriteFile(filepath.Join(root, "pyramid.json"), data, 0644); err != nil {
							panic(err)
						}
						fmt.Println(string(data))
						if !diff.acceptable() {
							panic("pyramid differs from original geometry")
						}
						if report.StaticOcclusion && (report.IdleGeometry.OccludedGroups == 0 || report.OrbitGeometry.OccludedGroups != 0) {
							panic("expected pyramid occlusion only with a stationary camera")
						}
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

// Compare the same camera and light against the uncooked mesh after timing.
// Allow several frames for queued submissions and lazy source buffer creation.
func checkJungleImage(host *engine.Host, root, name string, triangles, settle int, done func(rendering.GeometryStats, geometryDifference)) {
	view, _ := host.RenderViews.Default()
	capture := func(suffix string) *image.RGBA {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err = writeScreenshotImage(img, filepath.Join(root, name+suffix+".png")); err != nil {
			panic(err)
		}
		return img
	}
	host.RunAfterFrames(settle, func() {
		stats := view.GeometryStats()
		if stats.SourceTriangles != triangles || stats.Triangles <= 0 || stats.PendingPages != 0 || stats.IndirectBatches == 0 {
			panic(fmt.Sprintf("%s incomplete geometry %+v", name, stats))
		}
		if os.Getenv("KAIJU_VERIFY_GEOMETRY") == "1" && stats.VerifiedGPUFrames == 0 {
			panic("no verified GPU results")
		}
		img := capture("")
		view.SetGeometryView(rendering.GeometryOriginal)
		host.RunAfterFrames(8, func() {
			source := view.GeometryStats()
			if source.Triangles != triangles || source.IndirectPages != 0 {
				panic("incomplete original geometry")
			}
			diff := measureGeometryDifference(img, capture("-original"))
			view.SetGeometryView(rendering.GeometryShaded)
			done(stats, diff)
		})
	})
}

func testJungleTerrain(host *engine.Host) {
	root, sha, mesh := loadJungleMesh(host, "T_E_37", 244824)
	center := mesh.Low.Add(mesh.High).Scale(.5)
	cam := host.PrimaryCamera()
	cam.SetProperties(43, .01, 50, float32(host.Window.Width()), float32(host.Window.Height()))
	type sample struct {
		Offset     matrix.Vec3
		Geometry   rendering.GeometryStats
		Difference geometryDifference
	}
	report := struct {
		SourceSHA256, Mesh string
		Views              [2]sample
	}{SourceSHA256: sha, Mesh: mesh.Name}
	report.Views[0].Offset = matrix.Vec3{.7, 2, 3}
	report.Views[1].Offset = matrix.Vec3{-3, 4, 7}
	var run func(int)
	run = func(i int) {
		v := &report.Views[i]
		cam.SetPositionAndLookAt(center.Add(v.Offset), center)
		checkJungleImage(host, root, fmt.Sprintf("terrain-%d", i), mesh.Triangles, 150, func(stats rendering.GeometryStats, d geometryDifference) {
			v.Geometry, v.Difference = stats, d
			if i+1 < len(report.Views) {
				run(i + 1)
				return
			}
			data, err := json.MarshalIndent(report, "", "  ")
			if err != nil {
				panic(err)
			}
			if err = os.WriteFile(filepath.Join(root, "terrain.json"), data, 0644); err != nil {
				panic(err)
			}
			fmt.Println(string(data))
			for _, result := range report.Views {
				if !result.Difference.acceptable() {
					panic("terrain differs from original geometry")
				}
			}
			if report.Views[1].Geometry.Triangles >= mesh.Triangles {
				panic("terrain did not simplify")
			}
			os.Exit(0)
		})
	}
	run(0)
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
