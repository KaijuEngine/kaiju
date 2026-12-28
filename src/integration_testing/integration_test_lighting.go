//go:build debug && editor

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"time"

	"kaijuengine.com/editor/editor_workspace/lighting_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	lights "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func init() {
	tests["lighting-tooltips"] = testLightingTooltips
	tests["lighting-workspace"] = func(host *engine.Host) {
		ed, err := newWorkspaceTestEditorWithStageView(host)
		if err != nil {
			panic(err)
		}
		// Lighting saves invalidate Stage previews through the editor.
		if err := ed.ContentPreviewer().Initialize(ed); err != nil {
			ed.cleanup()
			panic(err)
		}
		w := new(lighting_workspace.Workspace)
		if err = w.Initialize(ed); err != nil {
			panic(err)
		}
		w.Open()
		for _, s := range []stages.EntityDescription{
			{Mesh: "texturable_cube", Material: "pbr_opaque.material", Scale: matrix.Vec3One()},
			{Mesh: "plane", Material: "pbr_opaque.material", Position: matrix.Vec3{0, -.5, 0}, Scale: matrix.Vec3{6, 6, 6}},
		} {
			e := host.NewEntity()
			e.Transform.SetPosition(s.Position)
			e.Transform.SetScale(s.Scale)
			if _, err := stages.SetupEntityFromDescription(e, host, &s); err != nil {
				panic(err)
			}
		}
		sun := host.NewEntity()
		sun.Transform.SetRotation(matrix.Vec3{30, 15, 40})
		lights.LightEntityData{Intensity: 5, CastsShadows: true}.Init(sun, host)
		ed.stageView.Camera().FrameBounds(geometry.AABB{Extent: matrix.Vec3{2, 2, 2}})
		host.Updater.AddUpdate(w.Update)
		click := func(id string) {
			el, ok := w.Doc.GetElementById(id)
			if !ok {
				panic(id)
			}
			el.UI.ExecuteEvent(ui.EventTypeClick)
		}
		reload := func(choice string) {
			previous := markup.InspectDocument
			defer func() { markup.InspectDocument = previous }()
			var prompt *document.Document
			markup.InspectDocument = func(_ string, d *document.Document) { prompt = d }
			click("reload")
			if prompt == nil {
				panic("reload discarded unsaved lighting without confirmation")
			}
			button, _ := prompt.GetElementById(choice)
			button.UI.ExecuteEvent(ui.EventTypeClick)
		}
		intensity, _ := w.Doc.GetElementById("skyIntensity")
		input := intensity.UI.ToInput()
		host.RunAfterFrames(12, func() {
			click("profileTab")
			click("ultra")
			click("performance")
			click("undo")
			click("save")
			cfg, err := lighting.ReadProject(ed.ProjectFileSystem())
			if err != nil {
				panic(err)
			}
			if cfg.Default.Distance != 1024 {
				panic("lighting workspace did not persist undo")
			}
			click("redo")
			click("save")
			cfg, err = lighting.ReadProject(ed.ProjectFileSystem())
			if err != nil || cfg.Default.Distance != 128 || cfg.Default.MemoryMiB != 64 {
				panic("lighting workspace did not persist redo")
			}
			click("ultra")
			reload("cancel")
			if host.LightingProfiles.Default.Distance != 1024 {
				panic("cancelling reload discarded lighting changes")
			}
			reload("confirm")
			if host.LightingProfiles.Default.Distance != 128 || len(w.UnsavedChanges()) != 0 {
				panic("confirmed reload did not restore the saved profile")
			}
			click("shadowTab")
			click("skyTab")
			input.Focus()
			input.SelectAll()
		})
		// Let the live preview process each change before typing the next digit.
		const decimal = "1.05"
		for i, ch := range decimal {
			host.RunAfterFrames(13+i, func() {
				if i > 0 && input.Text() != decimal[:i] {
					panic(fmt.Sprintf("skylight intensity changed from %q to %q while typing", decimal[:i], input.Text()))
				}
				input.InsertText(string(ch))
			})
		}
		host.RunAfterFrames(13+len(decimal), func() {
			if input.Text() != decimal || host.LightingProfiles.Default.Skylight.Intensity != 1.05 {
				panic("skylight decimal did not update the live preview")
			}
			click("undo")
			if input.Text() != "1" {
				panic("skylight undo did not refresh the focused input")
			}
			click("redo")
			input.RemoveFocus()
			strength, _ := w.Doc.GetElementById("skyStrength")
			strength.UI.ToInput().SetTextWithoutEvent("0.42")
			strength.UI.ExecuteEvent(ui.EventTypeChange)
			click("undo")
			click("redo")
			click("save")
			cfg, err := lighting.ReadProject(ed.ProjectFileSystem())
			if err != nil || cfg.Default.Skylight.Strength != .42 || cfg.Default.Skylight.Intensity != 1.05 {
				panic("skylight undo/redo failed")
			}
			edit := func(id, value string) {
				el, ok := w.Doc.GetElementById(id)
				if !ok {
					panic(id)
				}
				el.UI.ToInput().SetTextWithoutEvent(value)
				el.UI.ExecuteEvent(ui.EventTypeChange)
			}
			pick := func(id string, index int) {
				el, ok := w.Doc.GetElementById(id)
				if !ok {
					panic(id)
				}
				el.UI.ToSelect().PickOptionWithoutEvent(index)
				el.UI.ExecuteEvent(ui.EventTypeChange)
			}
			click("rayTracingTab")
			pick("platform", 1)
			pick("rayQuality", 2)
			rays, _ := w.Doc.GetElementById("rayEnabled")
			rays.UI.ToCheckbox().SetCheckedWithoutEvent(true)
			rays.UI.ExecuteEvent(ui.EventTypeChange)
			edit("rayHistory", "0.7")
			click("undo")
			click("redo")
			click("save")
			cfg, err = lighting.ReadProject(ed.ProjectFileSystem())
			rt := cfg.Resolve("", "windows").RayTracing
			if err != nil || !rt.Enabled || rt.Quality != "high" || rt.Samples != 4 || rt.HistoryWeight != .7 ||
				cfg.Default.RayTracing != (lighting.RayTracing{}) {
				panic("ray tracing edits must persist in the selected platform only")
			}
			pick("platform", 0)
			click("atmosphereTab")
			edit("fogDensity", "0.006")
			pick("atmosphereSlot", 3)
			click("atmosphereCenter")
			edit("localFogColor1", "0.7")
			click("reflectionsTab")
			pick("reflectionsSlot", 1)
			click("reflectionsCenter")
			edit("probeRotation", "74")
			fs := ed.ProjectFileSystem()
			if err := fs.MkdirAll("Content", 0755); err != nil {
				panic(err)
			}
			upload := func(id, path, data string) {
				if err := fs.WriteFile(path, []byte(data), 0644); err != nil {
					panic(err)
				}
				edit(id+"Path", path)
				click(id + "Import")
			}
			upload("local", "Content/Studio.hdr", "#?RADIANCE\nFORMAT=32-bit_rle_rgbe\n\n-Y 1 +X 2\n\x80\x90\x40\x80\x20\x40\x80\x82")
			click("postTab")
			upload("grade", "Content/Neutral.cube", "LUT_3D_SIZE 2\n0 0 0\n1 0 0\n0 1 0\n1 1 0\n0 0 1\n1 0 1\n0 1 1\n1 1 1\n")
			pick("toneMap", 2)
			edit("bloom", "0.16")
			click("postCenter")
			edit("localExposure", "1.2")
			click("undo")
			click("redo")
			click("save")
			cfg, err = lighting.ReadProject(ed.ProjectFileSystem())
			p := cfg.Default
			if err != nil || p.Atmosphere.FogDensity != .006 || p.Atmosphere.Volumes[3].Color[1] != .7 ||
				p.Atmosphere.Volumes[3].Radius != 8 || p.Atmosphere.Volumes[0].Radius != 0 ||
				p.Reflections.Probes[1].Rotation != 74 || p.Reflections.Probes[0].Rotation != 0 ||
				p.Reflections.Probes[1].Map == "" || p.Reflections.Map != "" || p.Post.LUT == "" ||
				p.Post.ToneMap != "neutral" || p.Post.Bloom != .16 || p.Post.Volumes[0].Exposure != 1.2 {
				panic("lighting effects did not survive save and reload")
			}
			pick("toneMap", 3)
			click("save")
			saved, err := lighting.ReadProject(fs)
			p.Post.ToneMap = "none"
			if err != nil || saved.Default != p {
				panic("None changed unrelated settings or did not persist")
			}
			click("profileTab")
			click("preset2d")
			click("save")
			saved, err = lighting.ReadProject(fs)
			sprite, _ := lighting.Preset("2d")
			if err != nil || saved.Default != sprite || saved.Resolve("", "windows") != cfg.Resolve("", "windows") {
				panic("2D did not replace only the default profile")
			}
			click("undo")
			click("undo")
			click("save")
			saved, err = lighting.ReadProject(fs)
			if err != nil || saved.Default != cfg.Default {
				panic("undo did not restore original lighting")
			}
			click("postTab")
			host.RunAfterTime(650*time.Millisecond, func() {
				if t := host.Window.GpuInstance.PrimaryDevice().GPUTiming(); t.Supported && (t.Sequence == 0 || t.Duration == 0) {
					panic("missing completed editor timing")
				}
				if err := os.MkdirAll(".cache/lighting", 0755); err != nil {
					panic(err)
				}
				takeScreenshotToFile(host, ".cache/lighting/camera.png")
				click("reflectionsTab")
				host.RunAfterFrames(8, func() {
					takeScreenshotToFile(host, ".cache/lighting/materials.png")
					click("atmosphereTab")
					host.RunAfterFrames(8, func() {
						takeScreenshotToFile(host, ".cache/lighting/workspace.png")
						click("rayTracingTab")
						pick("platform", 1)
						pick("rayQuality", 3)
						click("giTab")
						gi, _ := w.Doc.GetElementById("rayGI")
						gi.UI.ToCheckbox().SetCheckedWithoutEvent(true)
						gi.UI.ExecuteEvent(ui.EventTypeChange)
						pick("rayGIQuality", 4)
						edit("rayIndirectSamples", "2")
						edit("rayGIDistance", "4")
						click("save")
						cfg, err = lighting.ReadProject(ed.ProjectFileSystem())
						advanced := cfg.Resolve("", "windows").RayTracing
						if err != nil || !advanced.Reflections || !advanced.GlobalIllumination || advanced.GIQuality != "custom" ||
							advanced.IndirectSamples != 2 || advanced.GIDistance != 4 {
							panic("advanced lighting profile did not persist")
						}
						reloadGI := func() {
							pick("rayGIQuality", 0)
							click("profileTab")
							reload("confirm")
							pick("platform", 1)
							click("giTab")
						}
						reloadGI()
						quality, _ := w.Doc.GetElementById("rayGIQuality")
						if quality.UI.ToSelect().Value() != "custom" {
							panic("GI quality did not follow the selected profile")
						}
						pick("rayGIQuality", 1)
						click("save")
						reloadGI()
						cfg, err = lighting.ReadProject(ed.ProjectFileSystem())
						advanced.GIQuality = "medium"
						if err != nil || quality.UI.ToSelect().Value() != "medium" || cfg.Resolve("", "windows").RayTracing != advanced {
							panic("restoring GI quality changed unrelated ray settings")
						}
						click("rayTracingTab")
						host.RunAfterFrames(16, func() {
							takeScreenshotToFile(host, ".cache/lighting/rays.png")
							device := host.Window.GpuInstance.PrimaryDevice()
							if timing := device.GPUTiming(); timing.Supported {
								temporal := false
								for _, pass := range timing.Passes[:timing.Count] {
									if pass.Name == "temporal" {
										fmt.Printf("Lighting viewport temporal AA: %v\n", pass.Duration)
										temporal = true
									}
								}
								if !temporal {
									panic("missing temporal AA in Lighting viewport")
								}
							}
							stats := device.RayTracingStats()
							fmt.Printf("Lighting preview %+v\n", stats)
							caps := device.RayTracingCapabilities()
							verify := (caps.DeviceEnabled || caps.SoftwareGI) && os.Getenv("KAIJU_RAY_TRACING") == ""
							if verify && (!stats.Dispatched || !stats.Denoised || !stats.GlobalIllumination || stats.Materials == 0 ||
								stats.SoftwareGI != caps.SoftwareGI || stats.Reflections == caps.SoftwareGI) {
								panic("saved advanced profile did not render in stage viewport")
							}
							if verify && (stats.GIQuality != advanced.GIQuality || stats.SurfaceWidth == 0 || stats.SurfaceHeight == 0 ||
								stats.SurfaceWidth > stats.TraceWidth || stats.SurfaceHeight > stats.TraceHeight) {
								panic("GI diagnostics do not match the saved quality and active view")
							}
							pick("platform", 0)
							click("profileTab")
							host.RunAfterFrames(8, func() {
								if verify && device.RayTracingStats().Dispatched {
									panic("preview retained previous platform lighting")
								}
								takeScreenshotToFile(host, ".cache/lighting/profile.png")
								w.Close()
								w.Shutdown()
								ed.cleanup()
								os.Exit(0)
							})
						})
					})
				})
			})
		})
	}
}

func testLightingTooltips(host *engine.Host) {
	ed, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		panic(err)
	}
	w := new(lighting_workspace.Workspace)
	if err := w.Initialize(ed); err != nil {
		panic(err)
	}
	w.Open()
	// Advance the hover delay independently of GPU frame time.
	host.Updater.AddUpdate(func(float64) { w.Update(.05) })
	if err := os.MkdirAll(".cache/lighting", 0755); err != nil {
		panic(err)
	}
	const screenshot = ".cache/lighting/tooltip.png"
	win := host.Window
	input, _ := w.Doc.GetElementById("skyStrength")
	row := input.Parent.Value()
	host.RunAfterFrames(12, func() {
		moveToPaintedCenter(host, row.Children[0].UI)
	})
	var border image.Point
	check := func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		point, width := tooltipBorder(img, win.Mouse.ScreenPosition(), int(win.ScalePixels(20)))
		if width == 0 || width > int(win.ScalePixels(340)) {
			_ = writeScreenshotImage(img, screenshot)
			panic(fmt.Sprintf("expected wrapped row tooltip, got width %d", width))
		}
		border = point
	}
	host.RunAfterFrames(26, func() {
		check()
		moveToPaintedCenter(host, input.UI)
	})
	host.RunAfterFrames(30, func() {
		check() // Crossing onto the input must not restart the delay.
		takeScreenshotToFile(host, screenshot)
		win.Mouse.SetPosition(1, 1, float32(win.Width()), float32(win.Height()))
	})
	host.RunAfterFrames(35, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if isTooltipEdge(img, border.X, border.Y) {
			panic("tooltip remained visible after leaving the row")
		}
		post, _ := w.Doc.GetElementById("postTab")
		post.UI.ExecuteEvent(ui.EventTypeClick)
		add, _ := w.Doc.GetElementById("cameraAdd")
		catalog, _ := w.Doc.GetElementById("cameraCatalog")
		param, _ := w.Doc.GetElementById("cameraControl0")
		for i, effect := range lighting.CameraEffects()[:2] {
			catalog.UI.ToSelect().PickOptionWithoutEvent(i)
			add.UI.ExecuteEvent(ui.EventTypeClick)
			if param.Attribute("title") != effect.Controls[0].Help {
				panic("parameter tooltip did not follow the selected camera pass")
			}
		}
		w.Close()
		w.Shutdown()
		ed.cleanup()
		os.Exit(0)
	})
}
