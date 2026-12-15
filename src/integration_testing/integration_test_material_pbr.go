// Copyright (c) 2015-present Brent Farris. MIT License.
package integration_testing

import (
	"context"
	"fmt"
	"image"
	"os"
	"slices"
	"strconv"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

func init() {
	tests["material-pbr-profile"] = profileMaterialPBR
}

// Exercise a heavier workload than material-lighting. Both receivers see
// identical geometry, shadow maps, light assignments and instance overrides.
// ABBA ordering balances first-order clock drift. This is an opt-in GPU test.
func profileMaterialPBR(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	var limit float64
	if value := os.Getenv("KAIJU_PBR_MAX_RATIO"); value != "" {
		var err error
		limit, err = strconv.ParseFloat(value, 64)
		must(err)
		if !(limit > 0) || matrix.IsInf(limit, 0) {
			panic("KAIJU_PBR_MAX_RATIO must be a positive finite number")
		}
	}
	gpu := host.Window.GpuInstance.PrimaryDevice()
	gpu.SetGPUTimingEnabled(true)
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 6}, matrix.Vec3Zero())
	view, _ := host.RenderViews.Default()
	view.SetClusteredLighting(true)
	sun := engine.NewEntity(host.WorkGroup())
	key := rendering.NewLight(gpu, host.AssetDatabase(), host.MaterialCache(), rendering.LightTypeDirectional)
	key.SetDirection(matrix.Vec3{1, -1, -1}.Normal())
	key.SetIntensity(2)
	key.SetCastsShadows(true)
	host.Lighting().Lights.Add(&sun.Transform, key)
	for i := range 6 {
		e := engine.NewEntity(host.WorkGroup())
		pos := matrix.Vec3{matrix.Float(i%3-1) * 3, matrix.Float(i/3)*3 - 1.5, 1.5}
		e.Transform.SetPosition(pos)
		light := rendering.NewLight(gpu, host.AssetDatabase(), host.MaterialCache(), rendering.LightTypePoint)
		light.SetPosition(pos)
		light.SetIntensity(.4)
		light.SetClusterRange(3)
		host.Lighting().Lights.Add(&e.Transform, light)
	}
	// A fixed caster keeps shadow map invalidation out of the measurements.
	caster, _ := newPBRTestSphereDrawing(host)
	caster.Transform.SetPosition(matrix.Vec3{-3, 2, 2})
	host.Drawings.AddDrawing(caster)

	const samples = 60
	var times [2][]time.Duration
	var reference *image.RGBA
	var draws [2][]rendering.DrawInstance
	setup := func(plane bool) {
		opt := materialbuild.Options{ID: fmt.Sprintf("pbr-profile-%t", plane), PBR: true,
			ReceiverPlane: plane, IncludeDir: "src/editor/editor_embedded_content/editor_content/renderer/src"}
		data, err := materialbuild.Build(context.Background(), materials.StockPBR(), opt)
		must(err)
		graph, err := host.MaterialCache().InstallProgram(data)
		must(err)
		var solid *rendering.Material
		if plane {
			solid, err = host.MaterialCache().Material("pbr_opaque.material")
			must(err)
		}
		for i := range 60 {
			native, stock := newPBRTestSphereDrawing(host)
			if solid != nil {
				native.Material = solid.CreateInstance(native.Material.Textures)
			}
			native.SkipShadows = true
			native.Transform.SetScale(matrix.Vec3{.56, .56, .56})
			native.Transform.SetPosition(matrix.Vec3{matrix.Float(i%10) - 4.5, matrix.Float(i/10) - 2.5, matrix.Float(i%2) * .3})
			stock.VertColors = matrix.ColorWhite()
			metallic, roughness := matrix.Float(i%10)/9, matrix.Float(i/10+1)/6
			stock.MeRoEmAo = matrix.Vec4{metallic, roughness, 0, 1}
			host.Drawings.AddDrawing(native)
			compiled := native
			surface, err := graph.NewInstance()
			must(err)
			must(surface.SetFloat("metallic", metallic))
			must(surface.SetFloat("roughness", roughness))
			must(surface.SetFloat("emissive", 0))
			compiled.Material, compiled.ShaderData = graph, surface
			host.Drawings.AddDrawing(compiled)
			draws[0] = append(draws[0], stock)
			draws[1] = append(draws[1], surface)
		}
	}
	var measure func(int)
	measure = func(step int) {
		plane := step >= 4
		if step%4 == 0 {
			setup(plane)
		}
		mode := [4]int{0, 1, 1, 0}[step%4]
		for i, group := range draws {
			for _, d := range group {
				if i == mode {
					d.Activate()
				} else {
					d.Deactivate()
				}
			}
		}
		frames := make([]rendering.GPUFrameTiming, samples)
		host.RunAfterFrames(24, func() {
			host.RunOnRenderThread(func(g *rendering.GPUDevice) { g.CaptureGPUTimings(frames) })
		})
		host.RunAfterFrames(24+samples+12, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			if step%4 == 0 {
				reference = img
			} else if mode == 1 {
				checkPBRImage(reference, img)
			}
			for _, frame := range frames {
				var duration time.Duration
				for _, pass := range frame.Passes[:frame.Count] {
					if pass.Name == "opaque" {
						duration += pass.Duration
					}
				}
				if duration <= 0 {
					panic("material-pbr-profile requires GPU timestamps for every opaque frame")
				}
				times[mode] = append(times[mode], duration)
			}
			if step%4 == 3 {
				for i, group := range draws {
					slices.Sort(times[i])
					for _, d := range group {
						d.Destroy()
					}
				}
				ratio := float64(times[1][samples]) / float64(times[0][samples])
				fmt.Printf("material-pbr-profile plane=%t size=%v samples=%d native=%v p95=%v generated=%v p95=%v ratio=%.4f\n",
					plane, img.Bounds().Size(), len(times[0]), times[0][samples], times[0][samples*2*95/100], times[1][samples], times[1][samples*2*95/100], ratio)
				if limit > 0 && ratio > limit {
					panic("generated PBR exceeded KAIJU_PBR_MAX_RATIO")
				}
				if plane {
					os.Exit(0)
				}
				times, draws = [2][]time.Duration{}, [2][]rendering.DrawInstance{}
			}
			measure(step + 1)
		})
	}
	measure(0)
}

func checkPBRImage(a, b *image.RGBA) {
	if a.Bounds() != b.Bounds() {
		panic("PBR comparison resolution changed")
	}
	var squared int64
	var red [256]int
	for i, c := range a.Pix {
		if i%4 == 0 {
			red[c]++
		}
		delta := int64(c) - int64(b.Pix[i])
		squared += delta * delta
	}
	// Background alone, even with the fixed caster, is not a useful
	// performance comparison. The grid should fill most of the viewport.
	if slices.Max(red[:]) > 9*(len(a.Pix)/4)/10 {
		panic("PBR reference image lacks visible receivers")
	}
	rms := matrix.Sqrt(float64(squared) / float64(len(a.Pix)))
	fmt.Printf("material-pbr-profile RGBA8 RMS %.4f\n", rms)
	if rms > 1 {
		panic("native and generated PBR images differ")
	}
}
