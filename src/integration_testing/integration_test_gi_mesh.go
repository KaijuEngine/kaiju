//go:build debug && editor && !F64

// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"os"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/integration_testing/gilab/meshgi"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/shaderbuild"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["gi-mesh"] = integrationTestGIMesh }

func meshMust(err error) {
	if err != nil {
		panic(err)
	}
}

// Compile the experiment's renderer directly from the checkout. No new
// material, shader or texture assets are installed into a game project.
func meshMaterial(host *engine.Host, energy bool) *rendering.Material {
	const src = "src/integration_testing/gilab/meshgi/resolve"
	sd := rendering.ShaderData{Name: "material/gi-mesh21", Vertex: src + ".vert", Fragment: src + ".frag",
		VertexFlags: "-O", FragmentFlags: "-O", VertexSpv: "material/gi-mesh21.vert.spv", FragmentSpv: "material/gi-mesh21.frag.spv",
		SamplerLabels: []string{"cache", "shadow"}}
	if energy {
		// Keep the controls on their original codec and shader path.
		sd.FragmentFlags += " -DENERGY"
	}
	for i, id := range []string{"lamp", "power"} {
		sd.Properties = append(sd.Properties, rendering.ShaderProperty{ID: id, Label: id, Type: "vec4", Location: uint32(12 + i), Parameter: true, Visible: true, Default: []float64{0, 0, 0, 0}})
	}
	layout, err := rendering.MaterialRecord(sd.Properties)
	meshMust(err)
	sd.InstanceLayout = layout
	sd, bin, err := shaderbuild.Build(sd, func(path string) string { return path })
	meshMust(err)
	md := rendering.MaterialData{RenderPass: "opaque.renderpass", ShaderPipeline: "basic.shaderpipeline", TwoSided: true,
		Program: &rendering.MaterialProgram{Version: rendering.MaterialProgramVersion,
			Surface: rendering.MaterialModule{Shader: sd, Vertex: bin["Vertex"], Fragment: bin["Fragment"]}}}
	for _, label := range sd.SamplerLabels {
		md.Textures = append(md.Textures, rendering.MaterialTextureData{Label: label, Texture: assets.TextureSquare, Filter: "Nearest"})
	}
	mat, err := host.MaterialCache().InstallProgram(md)
	meshMust(err)
	return mat
}

// This fixture flattens the visible gallery once. CPU transport still uses
// the two-level BVH and shared source meshes. Geometry is never re-uploaded.
func meshGallery(host *engine.Host, scene *meshgi.Scene, coarseSpacing matrix.Float) *rendering.Mesh {
	var vertices []rendering.Vertex
	indices := make([]uint32, 0, scene.Triangles*3)
	for i, item := range scene.Instances {
		base := uint32(len(vertices))
		m := item.Mesh
		for j, p := range m.Positions {
			a := m.Albedo
			if len(m.Colors) > 0 {
				a = m.Colors[j]
			}
			vertices = append(vertices, rendering.Vertex{Position: item.Transform.TransformPoint(p), Color: matrix.Color{a[0], a[1], a[2], 1}, UV0: matrix.Vec2{matrix.Float(i), coarseSpacing}})
			if len(m.Indices) == 0 {
				indices = append(indices, base+uint32(j))
			}
		}
		for _, j := range m.Indices {
			indices = append(indices, base+j)
		}
	}
	return host.MeshCache().Mesh("gi-gallery21", vertices, indices)
}

type meshFrame struct {
	solve, pack, upload              time.Duration
	stats                            meshgi.Stats
	bytes, samples, dropped, clipped int
}

type meshAdvance func(phase matrix.Float, mode int, refresh bool) meshFrame

// The fixture can consume a fixed operator using the existing irradiance
// texture format. Its contents survive camera motion and direct-only blocks.
type meshLighting interface {
	Update(meshgi.Camera, meshgi.Light) meshgi.Stats
	Lookup(meshgi.Hit) (matrix.Vec3, bool)
	Samples([]meshgi.Sample) []meshgi.Sample
	CoarseSamples([]meshgi.Sample) ([]meshgi.Sample, matrix.Float)
}
type meshFixed struct {
	meshgi.Operator27
}

func (m meshFixed) Update(c meshgi.Camera, l meshgi.Light) meshgi.Stats {
	return m.Operator27.Update(c, l, meshgi.Screen{})
}
func (m meshFixed) Samples(dst []meshgi.Sample) []meshgi.Sample {
	return m.Operator27.(interface {
		Samples([]meshgi.Sample) []meshgi.Sample
	}).Samples(dst)
}
func (m meshFixed) CoarseSamples(dst []meshgi.Sample) ([]meshgi.Sample, matrix.Float) { return dst, 0 }

func integrationTestGIMesh(host *engine.Host) {
	var setup chrono.HighResolutionTimer
	setup.Start()
	scene, camera, light, cfg, err := meshgi.Demo("docs/examples/velvet/Content/models/Nocturne.glb")
	meshMust(err)
	sceneTime := setup.Elapsed()
	host.PrimaryCamera().SetFOV(float32(camera.FovY))
	cfg.Persistent = os.Getenv("KAIJU_GI_MESH_PERSISTENT") == "1"
	cfg.Energy = os.Getenv("KAIJU_GI_MESH_ENERGY") == "1"
	cfg.Differential = os.Getenv("KAIJU_GI_MESH_DIFFERENTIAL") == "1"
	cfg.Selective = os.Getenv("KAIJU_GI_MESH_SELECTIVE") == "1"
	cfg.Indexed = os.Getenv("KAIJU_GI_MESH_INDEXED") == "1"
	selected := 0
	for _, enabled := range []bool{cfg.Persistent, cfg.Energy, cfg.Differential, cfg.Selective, cfg.Indexed} {
		if enabled {
			selected++
		}
	}
	if selected > 1 {
		panic("select a single GI solver")
	}
	fmt.Printf("GI mesh persistent=%t energy=%t differential=%t selective=%t indexed=%t\n", cfg.Persistent, cfg.Energy, cfg.Differential, cfg.Selective, cfg.Indexed)
	var solver meshLighting
	fixed := os.Getenv("KAIJU_GI_MESH_FIXED")
	force := os.Getenv("KAIJU_GI_FORCE_UPLOAD") == "1"
	if fixed != "" {
		if selected > 0 {
			panic("fixed layer requires no other GI mode")
		}
		cfg.Energy = true
		solver = meshFixed{meshgi.NewOperator27(fixed, scene, cfg)}
		fmt.Printf("GI mesh fixed=%s force_upload=%v\n", fixed, force)
	} else {
		solver = meshgi.NewSolver(scene, cfg)
	}
	table := newMeshTable(cfg)
	texture := func(key string, pixels []byte, width int) *rendering.Texture {
		tex, err := host.TextureCache().InsertRawLinearTextureWithPriority(key+".raw", pixels, width, len(pixels)/4/width, textures.TextureFilterNearest, rendering.TextureUploadPriorityNormal)
		meshMust(err)
		return tex
	}
	cache := texture("gi-cache21", table.pixels, meshTableWidth)
	setup.Start()
	shadowPixels := meshShadow(scene, light)
	shadowTime := setup.Elapsed()
	shadow := texture("gi-shadow21", shadowPixels, 6*meshShadowSide)
	mat := meshMaterial(host, table.energy)
	draw, err := mat.NewInstance()
	meshMust(err)
	lamp := light.Position
	meshMust(draw.SetVec4("lamp", matrix.Vec4{lamp[0], lamp[1], lamp[2], cfg.Spacing}))
	e := engine.NewEntity(host.WorkGroup())
	_, coarseSpacing := solver.CoarseSamples(nil)
	host.Drawings.AddDrawing(rendering.Drawing{Material: mat.CreateInstance([]*rendering.Texture{cache, shadow}), Mesh: meshGallery(host, scene, coarseSpacing),
		ShaderData: draw, Transform: &e.Transform, ViewCuller: &host.Cameras.Primary})
	e.OnDestroy.Add(draw.Destroy)
	dev := host.Window.GpuInstance.PrimaryDevice()
	advance := func(phase matrix.Float, mode int, refresh bool) meshFrame {
		cam := camera
		extent := dev.LogicalDevice.SwapChain.Extent
		cam.Aspect = matrix.Float(extent.Width()) / matrix.Float(extent.Height())
		cam.Eye[0] += 1.5 * matrix.Sin(phase)
		cam.Target[0] -= .75 * matrix.Sin(phase)
		host.PrimaryCamera().SetPositionAndLookAt(cam.Eye, cam.Target)
		p := light.Power
		meshMust(draw.SetVec4("power", matrix.Vec4{p[0], p[1], p[2], matrix.Float(mode)}))
		var f meshFrame
		if refresh {
			var timer chrono.HighResolutionTimer
			timer.Start()
			f.stats = solver.Update(cam, light)
			f.solve = timer.Elapsed()
			// Only this fixture's point light, material and geometry remain fixed.
			if fixed != "" && !force && f.stats.Rebuilt == 0 && f.stats.Active == 0 {
				return f
			}
			table.samples = solver.Samples(table.samples)
			fine := len(table.samples)
			table.samples, _ = solver.CoarseSamples(table.samples)
			f.dropped, f.clipped = table.packLayers(table.samples, fine, coarseSpacing)
			f.samples = len(table.samples)
			f.pack = timer.Elapsed() - f.solve
			host.RunOnRenderThread(func(d *rendering.GPUDevice) {
				d.TextureWritePixels(cache, []rendering.GPUImageWriteRequest{{
					Region: matrix.Vec4i{0, 0, meshTableWidth, int32(len(table.pixels) / 4 / meshTableWidth)}, Pixels: table.pixels}})
			})
			f.upload = timer.Elapsed() - f.solve - f.pack
			f.bytes = len(table.pixels)
		}
		return f
	}
	fmt.Printf("GI mesh %d instances %d triangles %d bytes per upload\n", len(scene.Instances), scene.Triangles, len(table.pixels))
	fmt.Printf("GI mesh setup import_and_bvh=%s shadow_trace=%s shadow_bytes=%d\n", sceneTime, shadowTime, len(shadowPixels))
	if dir := os.Getenv("KAIJU_GI_MESH_CAPTURE"); dir != "" {
		meshBenchmark(host, dir, advance, scene, solver, camera, cfg)
		return
	}
	fmt.Println("1 Direct   2 Direct + indirect   3 Indirect   Space Pause camera")
	mode, paused, phase := 1, false, matrix.Float(0)
	host.Updater.AddUpdate(func(dt float64) {
		k := &host.Window.Keyboard
		for i, key := range []hid.KeyboardKey{hid.KeyboardKey1, hid.KeyboardKey2, hid.KeyboardKey3} {
			if k.KeyDown(key) {
				mode = i
			}
		}
		if k.KeyDown(hid.KeyboardKeySpace) {
			paused = !paused
		}
		if !paused {
			phase += .55 * matrix.Float(dt)
		}
		advance(phase, mode, mode != 0)
	})
}
