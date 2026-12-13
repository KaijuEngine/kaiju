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
	SourceSHA256, GoVersion     string
	Width, Height, Sections     int
	Idle, Orbit                 jungle.Measurement
	IdleGeometry, OrbitGeometry rendering.GeometryStats
}

func runPyramidFrames(host *engine.Host, root, sha string, mesh jungle.Mesh) {
	cam := host.PrimaryCamera()
	cam.SetProperties(43, .1, 180, float32(host.Window.Width()), float32(host.Window.Height()))
	view, _ := host.RenderViews.Default()
	center := mesh.Low.Add(mesh.High).Scale(.5)
	const warmup = 120
	const frames = 360
	pose := func(i int) {
		a := matrix.Deg2Rad(matrix.Float(i) + 30)
		eye := center.Add(matrix.Vec3{matrix.Sin(a) * 64, 17, matrix.Cos(a) * 64})
		cam.SetPositionAndLookAt(eye, center)
	}
	pose(0)
	report := pyramidReport{SourceSHA256: sha, GoVersion: runtime.Version(), Width: host.Window.Width(), Height: host.Window.Height(), Sections: len(mesh.Sections)}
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
			runtime.ReadMemStats(&before)
			last = time.Now()
		} else if frame <= frames*2 {
			now := time.Now()
			samples[(frame-1)%frames] = now.Sub(last)
			last = now
			if frame%frames == 0 {
				runtime.ReadMemStats(&after)
				stats := view.GeometryStats()
				if stats.Triangles == 0 || stats.SourceTriangles == 0 {
					panic("missing virtualized pyramid geometry")
				}
				if os.Getenv("KAIJU_VERIFY_GEOMETRY") == "1" && stats.VerifiedGPUFrames == 0 {
					panic("indirect command verification did not run")
				}
				if frame == frames {
					report.Idle = jungle.Summarize(samples[:], before, after)
					report.IdleGeometry = stats
					runtime.ReadMemStats(&before)
					last = time.Now()
				} else {
					report.Orbit = jungle.Summarize(samples[:], before, after)
					report.OrbitGeometry = stats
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
