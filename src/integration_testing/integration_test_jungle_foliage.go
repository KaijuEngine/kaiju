//go:build debug && editor

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/tools/jungle"
)

func init() { tests["jungle-foliage"] = testJungleFoliage }

// Draw all authored placements of one cutout prototype. Compare GPU
// compaction and indirect rasterization against CPU culling and direct draws.
func testJungleFoliage(host *engine.Host) {
	root := os.Getenv("KAIJU_JUNGLE")
	s, err := jungle.OpenBenchmark(root)
	if err != nil {
		panic(err)
	}
	id := slices.IndexFunc(s.Meshes, func(m jungle.Mesh) bool { return m.Name == "ShrubSorrel_07_Translucent" })
	if id < 0 {
		panic("missing sorrel")
	}
	m := s.Meshes[id]
	models, err := s.Models(id)
	if err != nil {
		panic(err)
	}
	if len(models) != 90675 || len(m.Sections) != 1 {
		panic("unexpected sorrel census")
	}
	vertices, indices, err := s.Geometry(id)
	if err != nil {
		panic(err)
	}
	h, err := vg.BuildFoliage(vertices, indices, nil)
	if err != nil {
		panic(err)
	}
	mesh := host.MeshCache().MeshWithGeometry(m.Name, vertices, indices, h)
	instances, err := rendering.NewStaticInstances(mesh, models)
	if err != nil {
		panic(err)
	}
	material := s.Materials[m.Sections[0].Material]
	if !material.AlphaLinked || material.BackfaceCulling {
		panic("expected two-sided masked material")
	}
	mat, err := host.MaterialCache().Material("pbr_masked.material")
	if err != nil {
		panic(err)
	}
	sd := shader_data_registry.Create("pbr")
	host.Drawings.AddDrawing(rendering.Drawing{Static: instances, Mesh: mesh, Material: mat.CreateInstance(jungleTextures(host, root, material)), ShaderData: sd})
	setupJungleSun(host)
	cam := host.PrimaryCamera()
	cam.SetProperties(48, .001, 12, float32(host.Window.Width()), float32(host.Window.Height()))
	view, _ := host.RenderViews.Default()
	view.SetStaticShadowCache(true)
	center := m.Low.Add(m.High).Scale(.5)
	pose := func(i int) {
		target := models[i].TransformPoint(center)
		radius := mesh.Bounds().Transform(models[i]).Extent.Length()
		cam.SetPositionAndLookAt(target.Add(matrix.Vec3{1, 1.5, 2}.Scale(radius)), target)
	}
	pose(0)
	device := host.Window.GpuInstance.PrimaryDevice()
	measurePipeline := junglePipelineMode(device) == "enabled"
	if measurePipeline {
		device.SetGPUTimingEnabled(true)
	}
	// Release the one-time placement and texture decode scratch during warmup,
	// as in jungle-scene. Otherwise Go can still be scavenging hundreds of MiB
	// at frame 120 and growing the scavenger timer heap on newly used Ps.
	host.RunAfterFrames(20, debug.FreeOSMemory)
	var before, after runtime.MemStats
	host.RunAfterFrames(120, func() {
		readSettledMemStats(host, &before)
	})
	// Register both callbacks before measuring. Scheduling the second inside
	// the first would measure the test harness's closure allocation.
	host.RunAfterFrames(480, func() {
		readSettledMemStats(host, &after)
		mallocs, bytes := after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc
		fmt.Printf("Static foliage settled interval: %d mallocs, %d bytes, %d GCs, heap released delta %d bytes\n",
			mallocs, bytes, after.NumGC-before.NumGC, int64(after.HeapReleased)-int64(before.HeapReleased))
		if os.Getenv("KAIJU_JUNGLE_REQUIRE_ZERO") == "1" && (mallocs != 0 || bytes != 0) {
			panic("static foliage idle interval allocated")
		}
		if measurePipeline {
			s := device.GPUTiming().Statistics
			fmt.Printf("Settled foliage statistics %+v\n", s)
			if !s.Supported || s.Dropped != 0 || s.Queries == 0 ||
				s.EarlyMasked.Add(s.LateMasked).Fragment == 0 ||
				s.EarlySolid.Add(s.LateSolid) != (rendering.GPUInvocationCounts{}) ||
				s.ShadowSolid.Add(s.ShadowMasked) != (rendering.GPUInvocationCounts{}) {
				panic("invalid masked-only foliage pipeline statistics")
			}
		}
		var compare func(int)
		compare = func(i int) {
			stats := view.GeometryStats()
			if stats.CachedCascades != int(cam.NumCSMCascades()) {
				panic(fmt.Sprint("missing stationary foliage shadow maps ", stats.CachedCascades))
			}
			gpu := stats.Static
			if gpu.Placements != len(models) || gpu.IndirectDraws == 0 || gpu.Dispatches != 0 || gpu.Visible == 0 {
				panic(fmt.Sprint("invalid stationary GPU stream ", gpu))
			}
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if err = writeScreenshotImage(img, filepath.Join(jungleOutput(root), fmt.Sprintf("foliage-%d.png", i))); err != nil {
				panic(err)
			}
			view.SetGeometryView(rendering.GeometryOriginal)
			host.RunAfterFrames(10, func() {
				source := view.GeometryStats()
				if source.CachedCascades != 0 {
					panic("original geometry reused cached cascades")
				}
				cpu := source.Static
				ref, err := captureScreenshotImage(host)
				if err != nil {
					panic(err)
				}
				diff := measureGeometryDifference(img, ref)
				fmt.Printf("Foliage pose %d: GPU %+v CPU %+v cached cascades %d image %+v\n", i, gpu, cpu, stats.CachedCascades, diff)
				if cpu.DirectDraws == 0 || cpu.Visible != gpu.Visible+gpu.Occluded || !diff.acceptable() {
					panic("static GPU/CPU mismatch")
				}
				if i == 1 {
					sd.Destroy()
					os.Exit(0)
				}
				pose(len(models) / 2)
				view.SetGeometryView(rendering.GeometryShaded)
				host.RunAfterFrames(12, func() { compare(1) })
			})
		}
		compare(0)
	})
}
