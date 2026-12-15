//go:build editor

package integration_testing

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

// Simulate an exported game whose initial stage uses only raster lighting.
// A different stage must be able to turn ray tracing on after device creation.
type rayProfileAssets struct {
	editor_embedded_content.EditorContent
}

func (a *rayProfileAssets) Exists(key string) bool {
	return key == lighting.AssetKey || a.EditorContent.Exists(key)
}

func (a *rayProfileAssets) Read(key string) ([]byte, error) {
	if key != lighting.AssetKey {
		return a.EditorContent.Read(key)
	}
	c := lighting.Default()
	p := c.Default
	p.RayTracing, _ = lighting.RayTracingPreset("advanced")
	c = c.With("forest", runtime.GOOS, p, false)
	p.RayTracing, _ = lighting.RayTracingPreset("medium")
	return json.Marshal(c.With("courtyard", runtime.GOOS, p, false))
}

func init() { tests["ray-profile"] = testRayProfile }

func testRayProfile(host *engine.Host) {
	device := host.Window.GpuInstance.PrimaryDevice()
	mode := os.Getenv("KAIJU_RAY_TRACING")
	if mode != "" && mode != "0" {
		panic("ray-profile requires KAIJU_RAY_TRACING unset or 0")
	}
	if device.LogicalDevice.RayQueriesEnabled() != (mode == "") {
		panic("unexpected device negotiation for stage override (requires ray query hardware)")
	}
	sphere, _ := newPBRTestSphereDrawing(host)
	host.Drawings.AddDrawing(sphere)
	sun := engine.NewEntity(host.WorkGroup())
	light := rendering.NewLight(device, host.AssetDatabase(), host.MaterialCache(), rendering.LightTypeDirectional)
	light.SetDirection(matrix.Vec3{1, 0, -1}.Normal())
	light.SetCastsShadows(true)
	light.SetIntensity(3)
	host.Lighting().Lights.Add(&sun.Transform, light)
	stages := []string{"", "forest", "courtyard", "forest", "", "courtyard", ""}
	var check func(int)
	check = func(i int) {
		if err := host.WaitForRenderThread(); err != nil {
			panic(err)
		}
		stats := device.RayTracingStats()
		enabled := stages[i] != "" && mode == ""
		advanced := enabled && stages[i] == "forest"
		if enabled && (!stats.DirectionalShadows || !stats.Denoised || stats.Instances != 1 || stats.HistoryBytes == 0) ||
			advanced && (!stats.Reflections || !stats.GlobalIllumination || stats.Materials != 1 || stats.MaterialBytes == 0 || stats.IndirectHistoryBytes == 0) ||
			!advanced && (stats.Reflections || stats.GlobalIllumination || stats.Materials != 0 || stats.IndirectHistoryBytes != 0 || stats.DedicatedPipeline) ||
			!enabled && stats != (rendering.RayTracingStats{}) {
			panic(fmt.Sprintf("stage %q expected ray tracing %t, got %+v", stages[i], enabled, stats))
		}
		i++
		if i == len(stages) {
			fmt.Printf("Stage lighting transitions passed, device enabled %t\n", device.LogicalDevice.RayQueriesEnabled())
			if mode == "" {
				checkRayDebugViews(host)
				return
			}
			os.Exit(0)
		}
		host.ApplyStageLighting(stages[i])
		host.RunAfterFrames(16, func() { check(i) })
	}
	host.RunAfterFrames(16, func() { check(0) })
}

// At the center of the red sphere the light is unobstructed, and there
// is no other surface to reflect or bounce light from. Check both the
// recorded passes and what survived the final HDR resolve.
func checkRayDebugViews(host *engine.Host) {
	device := host.Window.GpuInstance.PrimaryDevice()
	cam := host.PrimaryCamera().(*cameras.StandardCamera)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	view, _ := host.RenderViews.Default()
	p := host.LightingProfiles.Resolve("forest", runtime.GOOS)
	views := []lighting.RayDebug{
		lighting.RayDebugShadows, lighting.RayDebugAO,
		lighting.RayDebugReflections, lighting.RayDebugGI,
		lighting.RayDebugRaw, lighting.RayDebugFiltered, lighting.RayDebugOff,
	}
	var show func(int)
	show = func(i int) {
		mode := views[i]
		p.RayTracing.Debug = mode
		p.RayTracing.Denoise = mode != lighting.RayDebugFiltered
		if err := view.SetLighting(p); err != nil {
			panic(err)
		}
		host.RunAfterFrames(16, func() {
			if err := host.WaitForRenderThread(); err != nil {
				panic(err)
			}
			s := device.RayTracingStats()
			visibility := mode == lighting.RayDebugShadows || mode == lighting.RayDebugAO
			if !s.Dispatched || !s.DirectionalShadows || !s.AmbientOcclusion ||
				s.Denoised != (mode != lighting.RayDebugRaw) ||
				s.Reflections != (!visibility && mode != lighting.RayDebugGI) ||
				s.GlobalIllumination != (!visibility && mode != lighting.RayDebugReflections) {
				panic(fmt.Sprintf("unexpected ray debug %s passes: %+v", mode, s))
			}
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			c := img.RGBAAt(img.Rect.Dx()/2, img.Rect.Dy()/2)
			fmt.Printf("Ray debug %s center RGB %d %d %d\n", mode, c.R, c.G, c.B)
			switch {
			case visibility:
				if min(c.R, c.G, c.B) < 100 || max(c.R, c.G, c.B)-min(c.R, c.G, c.B) > 8 {
					panic("expected bright unobstructed visibility")
				}
			case mode == lighting.RayDebugReflections || mode == lighting.RayDebugGI:
				if max(c.R, c.G, c.B) > 8 {
					panic("isolated miss retained direct lighting")
				}
			case c.R < 25:
				panic("lit view did not restore direct lighting")
			}
			if i+1 == len(views) {
				os.Exit(0)
			}
			show(i + 1)
		})
	}
	show(0)
}
