//go:build debug && editor

// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"slices"
	"strings"

	"kaijuengine.com/editor/editor_workspace/lighting_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	lights "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/textures"
)

func init() {
	tests["lighting-gi"] = testLightingGI
}

// The floor and spheres receive both direct light and light from a warm panel.
// All of these drawings live only for the duration of the workspace test.
func lightingGIScene(host *engine.Host) {
	lamp, err := host.TextureCache().InsertRawLinearTextureWithPriority("gi-panel.raw",
		[]byte{255, 90, 24, 255}, 1, 1, textures.TextureFilterLinear, rendering.TextureUploadPriorityHigh)
	if err != nil {
		panic(err)
	}
	cube := rendering.NewMeshCube(host.MeshCache())
	add := func(mesh *rendering.Mesh, pos, scale matrix.Vec3, tint matrix.Color, emission matrix.Float) {
		d, sd := newPBRTestSphereDrawing(host)
		if mesh != nil {
			d.Mesh = mesh
		}
		slots := slices.Clone(d.Material.Textures)
		slots[2], slots[3] = slots[0], lamp
		d.Material = d.Material.CreateInstance(slots)
		sd.VertColors = tint
		sd.MeRoEmAo = matrix.Vec4{0, .8, emission, 1}
		d.Transform.SetPosition(pos)
		d.Transform.SetScale(scale)
		host.Drawings.AddDrawing(d)
	}
	add(cube, matrix.Vec3{0, -.11, 0}, matrix.Vec3{5, .22, 3.8}, matrix.Color{.42, .42, .42, 1}, 0)
	add(cube, matrix.Vec3{0, 1.1, -1.8}, matrix.Vec3{5, 2.2, .2}, matrix.Color{.36, .4, .48, 1}, 0)
	add(cube, matrix.Vec3{-2.4, 1.1, 0}, matrix.Vec3{.2, 2.2, 3.8}, matrix.Color{.5, .12, .03, 1}, 1)
	add(nil, matrix.Vec3{-.95, .85, -.45}, matrix.Vec3One().Scale(.85), matrix.ColorWhite(), 0)
	add(nil, matrix.Vec3{.75, .6, .4}, matrix.Vec3One().Scale(.6), matrix.Color{.03, .45, .56, 1}, 0)
	sun := host.NewEntity()
	sun.Transform.SetRotation(matrix.Vec3{30, 15, 40})
	lights.LightEntityData{Intensity: 3, CastsShadows: true}.Init(sun, host)
}

func testLightingGI(host *engine.Host) {
	if os.Getenv("KAIJU_RAY_TRACING") != "" {
		panic("lighting-gi requires KAIJU_RAY_TRACING unset for live preview")
	}
	restore := isolateEditorSettings()
	ed, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		panic(err)
	}
	if err := ed.ContentPreviewer().Initialize(ed); err != nil {
		panic(err)
	}
	w := new(lighting_workspace.Workspace)
	if err := w.Initialize(ed); err != nil {
		panic(err)
	}
	w.Open()
	lightingGIScene(host)
	ed.stageView.Camera().FrameBounds(geometry.AABB{Center: matrix.Vec3{0, .85, 0}, Extent: matrix.Vec3{1.7, 1.2, 1.4}})
	host.Updater.AddUpdate(func(float64) { w.Update(.05) })

	el := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			panic("missing control " + id)
		}
		return e
	}
	click := func(id string) { el(id).UI.ExecuteEvent(ui.EventTypeClick) }
	pick := func(id string, index int) { el(id).UI.ToSelect().PickOption(index) }
	check := func(id string, on bool) {
		e := el(id).UI
		e.ToCheckbox().SetCheckedWithoutEvent(on)
		e.ExecuteEvent(ui.EventTypeChange)
	}
	edit := func(id, text string) {
		e := el(id).UI
		e.ToInput().SetTextWithoutEvent(text)
		e.ExecuteEvent(ui.EventTypeChange)
	}
	preview := func() lighting.RayTracing {
		view, ok := host.RenderViews.View("stage-main")
		if !ok {
			panic("missing Lighting viewport")
		}
		return view.Lighting().RayTracing
	}
	read := func() lighting.Config {
		c, err := lighting.ReadProject(ed.ProjectFileSystem())
		if err != nil {
			panic(err)
		}
		return c
	}
	original := read().Default
	device := host.Window.GpuInstance.PrimaryDevice()
	caps := device.RayTracingCapabilities()
	supported := caps.DeviceEnabled || caps.SoftwareGI
	if err := os.MkdirAll(".cache/lighting", 0755); err != nil {
		panic(err)
	}
	var previous *image.RGBA
	var shadedHelp string
	capture := func(name string, debug lighting.RayDebug, enabled bool) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, ".cache/lighting/gi-"+name+".png"); err != nil {
			panic(err)
		}
		rt := preview()
		stats := device.RayTracingStats()
		grid, cost := el("giGrid").InnerLabel().Text(), el("giCost").InnerLabel().Text()
		fmt.Printf("GI %s: %s / %s\n", name, grid, cost)
		if rt.Debug != debug || rt.GlobalIllumination != enabled {
			panic(fmt.Sprintf("unexpected %s preview: %+v", name, rt))
		}
		if supported && (stats.Dispatched && stats.GlobalIllumination) != enabled {
			panic(fmt.Sprintf("unexpected %s dispatch: %+v", name, stats))
		}
		if supported && enabled {
			size := fmt.Sprintf("%d×%d", stats.SurfaceWidth, stats.SurfaceHeight)
			if stats.GIQuality != rt.GIQuality || !strings.Contains(grid, size) ||
				!strings.Contains(grid, rt.GIQuality) || cost == "" {
				panic("GI readout does not match the active preview")
			}
		}
		if supported && previous != nil {
			// Restrict the comparison to the viewport so changed labels and
			// GPU timings alone cannot satisfy a diagnostic view switch.
			x0, y0, x1, y1 := elementBoundsPixels(host, img.Bounds(), el("view").UI)
			r := image.Rect(int(x0), int(y0), int(x1), int(y1)).Intersect(img.Bounds()).Inset(40)
			changed := 0
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					a, b := previous.RGBAAt(x, y), img.RGBAAt(x, y)
					if matrix.Abs(int(a.G)-int(b.G)) > 12 {
						changed++
					}
				}
			}
			if r.Empty() || changed < r.Dx()*r.Dy()/100 {
				panic("diagnostic did not change the viewport: " + name)
			}
		}
		previous = img
	}

	host.RunAfterFrames(10, func() { moveToPaintedCenter(host, el("giTab").UI) })
	host.RunAfterFrames(12, func() { host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(14, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(18, func() {
		if !el("giTab").HasClass("active") {
			panic("GI tab did not open on mouse click")
		}
		host.Window.Mouse.SetPosition(1, 1, float32(host.Window.Width()), float32(host.Window.Height()))
		pick("platform", 1)
		check("rayGI", true)
		rt := preview()
		if !rt.Enabled || !rt.GlobalIllumination || rt.Reflections || rt.AmbientOcclusion ||
			rt.DirectionalShadows || rt.LocalShadows || rt.ContactShadows {
			panic(fmt.Sprintf("enabling GI on a fresh profile: %+v", rt))
		}
		pick("rayGIQuality", 4)
		if el("rayIndirectSamplesRow").HasClass("hidden") || !el("giBackendRow").HasClass("hidden") {
			panic("custom samples or advanced controls have incorrect visibility")
		}
		edit("rayIndirectSamples", "2")
		edit("rayGIDistance", "8")
		edit("rayGIStrength", "0.85")
		edit("giTargetFPS", "72")
		pick("giFiltering", 3)
		click("giAdvanced")
		if el("giBackendRow").HasClass("hidden") || el("giHistoryRow").HasClass("hidden") {
			panic("advanced controls did not open")
		}
		pick("giBackend", 1)
		if preview().Backend != lighting.RayBackendQuery {
			panic("GI backend change missing from preview")
		}
		pick("giBackend", 0)
		edit("giHistory", "0.7")
		check("giDenoise", false)
		if preview().Denoise || !el("giHistoryRow").HasClass("hidden") {
			panic("denoise still active")
		}
		click("undo")
		if !preview().Denoise {
			panic("undo did not restore denoising")
		}
	})
	host.RunAfterFrames(26, func() { el("controls").UI.ToPanel().ScrollToChild(el("giReflections").UI) })
	host.RunAfterFrames(34, func() {
		takeScreenshotToFile(host, ".cache/lighting/gi-advanced.png")
		click("giAdvanced")
		pick("rayGIQuality", 2)
		if !el("rayIndirectSamplesRow").HasClass("hidden") {
			panic("high quality still exposes custom samples")
		}
		el("controls").UI.ToPanel().SetScrollY(0)
	})
	host.RunAfterFrames(54, func() {
		capture("shaded", lighting.RayDebugOff, true)
		shadedHelp = el("giViewHelp").InnerLabel().Text()
		pick("giView", 1)
		el("controls").UI.ToPanel().ScrollToChild(el("giCost").UI)
	})
	host.RunAfterFrames(74, func() {
		capture("only", lighting.RayDebugGI, true)
		pick("giView", 2)
	})
	host.RunAfterFrames(94, func() {
		capture("coverage", lighting.RayDebugCoverage, true)
		click("save")
		if read().Resolve("", "windows").RayTracing.Debug != lighting.RayDebugOff {
			panic("the coverage overlay was saved as a game setting")
		}
		pick("giView", 3)
	})
	host.RunAfterFrames(114, func() {
		capture("off", lighting.RayDebugOff, false)
		click("save")
		c := read()
		p := c.Resolve("", "windows")
		rt := p.RayTracing
		if c.Default != original || c.Resolve("", "android") != original ||
			p.MaxAnisotropy != 4 || p.GITargetFPS != 72 || !rt.Enabled || !rt.GlobalIllumination ||
			rt.Debug != lighting.RayDebugOff || rt.GIQuality != "high" || rt.IndirectSamples != 2 ||
			rt.GIDistance != 8 || rt.GIStrength != .85 || rt.HistoryWeight != .7 || !rt.Denoise {
			panic(fmt.Sprintf("GI platform profile did not persist: %+v", rt))
		}
		pick("giView", 2)
		pick("platform", 4)
		if el("giView").UI.ToSelect().Value() != "shaded" || preview().GlobalIllumination {
			panic("GI preview leaked into Android scope")
		}
		click("giSuggest")
		if preview().GIQuality != "low" || preview().Enabled {
			panic("Android suggestion must select low quality without enabling ray tracing")
		}
		click("undo")
		pick("platform", 1)
		pick("giView", 1)
		click("rayTracingTab")
		if preview().Debug != lighting.RayDebugOff {
			panic("GI preview leaked into Rays tab")
		}
		w.Close()
		host.LightingProfiles = lighting.Config{} // Force a fresh read from disk.
		w.Open()
		pick("platform", 1)
		click("giTab")
		if preview() != rt || el("giView").UI.ToSelect().Value() != "shaded" ||
			el("rayGIQuality").UI.ToSelect().Value() != "high" || !el("rayGI").UI.ToCheckbox().IsChecked() {
			panic("saved GI profile did not reopen in shaded mode")
		}
	})
	host.RunAfterFrames(134, func() {
		previous = nil
		capture("reopened", lighting.RayDebugOff, true)
		if el("giViewHelp").InnerLabel().Text() != shadedHelp {
			panic("reopened GI tab still describes a diagnostic view")
		}
		w.Shutdown()
		ed.cleanup()
		restore()
		os.Exit(0)
	})
}
