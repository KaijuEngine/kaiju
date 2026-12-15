//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/vfx"
)

func init() { tests["automation-vfx"] = automationVFX }

// Exercise the same authenticated handler as an attached agent, in a fresh
// project. Run scripts on a separate goroutine so capture can wait for frames.
func automationVFX(host *engine.Host) {
	root := automationEditorFixture()
	handler, cleanup, err := editor.IntegrationAutomation(host, root)
	if err != nil {
		panic(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	token := rand.Text()
	srv, err := session.Listen(ctx, 0, token, handler)
	if err != nil {
		panic(err)
	}
	h := mcp.Client("http://"+srv.Addr+"/mcp", token)
	host.RunAfterFrames(6, func() {
		go func() {
			check := func(err error) {
				if err != nil {
					panic(err)
				}
			}
			call := func(tool string, args session.Args) (mcp.Result, error) {
				raw, err := json.Marshal(args)
				check(err)
				return h(ctx, tool, raw)
			}
			run := func(script string) mcp.Result {
				r, e := call("execute", session.Args{"script": script})
				if e != nil {
					panic(fmt.Errorf("VFX script %s: %w", script, e))
				}
				return r
			}
			reject := func(script string) {
				if _, e := call("execute", session.Args{"script": script}); e == nil {
					panic("expected rejection: " + script)
				}
			}
			_, err := call("inspect", session.Args{"query": "session"})
			check(err)
			direction, err := os.ReadFile("docs/examples/automation/vfx-direction.lua")
			check(err)
			views := run(string(direction))
			check(os.WriteFile("integration_test_vfx_direction.png", views.PNG, 0600))
			metadata := views.Data.(session.Args)["capture"].(session.Args)
			shots := metadata["frames"].([]any)
			if len(shots) != 6 || shots[1].(session.Args)["rmse"] == json.Number("0") || metadata["bounds"] == nil {
				panic("empty VFX sweep")
			}
			if host.Window.GpuInstance.PrimaryDevice().PhysicalDevice.FindGraphicsFamiliy().TimestampValidBits != 0 {
				opt, err := os.ReadFile("docs/examples/automation/vfx-optimize.lua")
				check(err)
				result := run(string(opt))
				check(os.WriteFile("integration_test_vfx_optimized.png", result.PNG, 0600))
				fmt.Println("VFX optimization", result.Data.(session.Args)["value"])
				run(`local f=kaiju.vfx
 f.current()
 assert(f.inspect{layer="Fireflies"}.layer.rate==120)
 assert(f.inspect{variation="Fewer fireflies",layer="Fireflies"}.layer.rate<120)
 f.discard{name="Fewer fireflies"}`)
			}
			sequence, err := os.ReadFile("docs/examples/automation/vfx-temporal.lua")
			check(err)
			pair := run(string(sequence))
			pairMeta := pair.Data.(session.Args)["capture"].(session.Args)
			difference := pairMeta["comparison"].(session.Args)["difference"].(session.Args)
			motion, err := difference["maxMotionError"].(json.Number).Float64()
			check(err)
			if motion <= 0 || pairMeta["renderer"] != "Vulkan editor viewport" || len(pairMeta["frames"].([]any)) != 12 {
				panic(fmt.Sprint("invalid Vulkan temporal comparison ", pairMeta))
			}
			fmt.Println("VFX temporal comparison", difference)
			check(os.WriteFile("integration_test_vfx_temporal.png", pair.PNG, 0600))
			run(`local f=kaiju.vfx; f.current()
 assert(f.inspect{variation="Mobile",layer="Fireflies"}.layer.rate<120)
 assert(f.inspect{layer="Fireflies"}.layer.rate==120)
 f.discard{name="Mobile"}`)
			run(`local f=kaiju.vfx;local d=f.current();assert(d.time==2.2 and next(d.overrides)==nil and not d.overdraw);f.save{path="Content/Direction.vfx"}`)
			atlas, err := os.ReadFile("docs/examples/automation/vfx-flipbook.lua")
			check(err)
			baked := run(string(atlas))
			atlasReport := baked.Data.(session.Args)["capture"].(session.Args)["temporal"].(session.Args)
			if atlasReport["loop"] != true || len(atlasReport["samples"].([]any)) != 16 || atlasReport["seamChange"] == nil {
				panic("missing loop measurements")
			}
			check(os.WriteFile("integration_test_vfx_flipbook.png", baked.PNG, 0600))
			run(`local f=kaiju.vfx;local d=f.current();assert(d.time==2.25 and not d.playing);f.save{path="Content/Atlas.vfx"}`)
			sample, err := os.ReadFile("docs/examples/automation/vfx.lua")
			check(err)
			sheet := run(string(sample))
			img, err := png.Decode(bytes.NewReader(sheet.PNG))
			check(err)
			if img.Bounds().Dx() != 960 || img.Bounds().Dy() != 540 {
				panic("wrong contact sheet dimensions")
			}
			check(os.WriteFile("integration_test_vfx_sheet.png", sheet.PNG, 0600))
			run(`local f=kaiju.vfx
   local draft=f.current()
   assert(kaiju.supports("vfx.live") and draft.dirty and not draft.playing and draft.time==0.8)
   assert(draft.markers.release==0.6)
   f.patch{set={markers={release=1.1}}}
   f.patch{layer="Echo",set={appearance={emission=4}}}
   f.variation{name="Late"}`)
			reject(`kaiju.vfx.share{name="Late",revision="stale"}`)
			reject(`kaiju.vfx.context{entity="missing-actor",volume=true}`)
			reject(`kaiju.vfx.context{environment=true}`)
			reject(`kaiju.vfx.context{environment="unknown"}`)
			run(`assert(kaiju.vfx.current().environment=="empty")`)
			run(`kaiju.vfx.context{volume=true,environment="floor"}`)
			run(`local d=kaiju.vfx.current();assert(d.volume and d.environment=="floor")`)
			run(`kaiju.vfx.context{environment="empty"}`)
			reject(`kaiju.vfx.share{name="Late"}; error("abort")`)
			run(`local f=kaiju.vfx; assert(f.current().galleryCount==0); f.share{name="Late"}`)
			reject(`kaiju.vfx.share{name="Late"}`)
			run(`local d=kaiju.vfx.current(); assert(d.galleryCount==1 and not d.galleryOpen and d.markers.release==0.6)`)
			capture := func(variation string, settle int) []byte {
				args := session.Args{"target": "vfx", "time": 0.8, "layer": "Echo"}
				if settle >= 0 {
					args["settle"] = settle
				}
				if variation != "" {
					args["variation"] = variation
				}
				r, err := call("capture", args)
				check(err)
				frame := r.Data.(session.Args)["frames"].([]any)[0].(session.Args)
				wantVisible := json.Number("1")
				if variation == "Late" {
					wantVisible = "0"
				}
				if frame["tick"] != json.Number("48") || frame["visible"] != wantVisible {
					panic(fmt.Sprint("unexpected Echo sample ", frame))
				}
				// The emitted ring is bright against a dark sky. Both states
				// must include that sky, including the one with zero births.
				img, err := png.Decode(bytes.NewReader(r.PNG))
				check(err)
				w, h := img.Bounds().Dx(), img.Bounds().Dy()
				var peak uint32
				for y := h / 4; y < h*3/4; y++ {
					for x := w / 4; x < w*3/4; x++ {
						_, g, _, a := img.At(x, y).RGBA()
						if a == 0 {
							panic("transparent Echo viewport")
						}
						peak = max(peak, g)
					}
				}
				if (peak > 0x8000) != (variation == "") {
					panic(fmt.Sprintf("Echo variation %q has wrong frame (settle=%d, peak=%d)", variation, settle, peak))
				}
				return r.PNG
			}
			check(os.WriteFile("integration_test_vfx_echo.png", capture("", -1), 0600))
			capture("Late", -1)
			for range 3 {
				// Rapidly retire the gizmo while a captured render frame may
				// still reference its mesh. Check the very next Echo frame.
				run(`kaiju.vfx.context{volume=true}`)
				run(`kaiju.vfx.context{}`)
				capture("", 0)
				capture("Late", 0)
			}
			reject(`local f=kaiju.vfx; f.create{}; f.preview{}`)
			reject(`local f=kaiju.vfx; f.current(); f.patch{set={seed=100}}; f.preview{};error("abort")`)
			run(`local f=kaiju.vfx;assert(f.current().markers.release==0.6);f.preview{variation="Late"}`)
			run(`local f=kaiju.vfx;assert(f.current().markers.release==1.1 and f.inspect{layer="Echo"}.layer.appearance.emission==4)`)
			run(`kaiju.history.undo()`)
			run(`local f=kaiju.vfx;assert(f.current().markers.release==0.6 and f.inspect{layer="Echo"}.layer.appearance.emission<2)`)
			run(`kaiju.history.redo()`)
			run(`kaiju.vfx.seek{time=1.2,solo="Echo",playing=false}`)
			run(`local f=kaiju.vfx; local d=f.current();assert(d.time==1.2 and d.solo[1]=="Echo");f.save{path="Content/Twin.vfx"}`)
			run(`local f=kaiju.vfx;local d=f.current();assert(not d.dirty and d.id~="" and d.path=="Content/Twin.vfx");f.patch{set={seed=31}};f.save{}`)
			reject(`kaiju.vfx.preview{variation="Late"}`)
			raw, err := os.ReadFile(filepath.Join(root, "Content", "Twin.vfx"))
			check(err)
			spell, err := vfx.Decode(raw)
			check(err)
			if spell.Seed != 31 || spell.Markers["release"] != 1.1 {
				panic("saved effect mismatch")
			}
			library, err := os.ReadFile("docs/examples/automation/vfx-library.lua")
			check(err)
			if len(run(string(library)).PNG) == 0 {
				panic("missing preset contact sheet")
			}
			run(`local f=kaiju.vfx; local d=f.current(); assert(d.name=="Blue caldera" and d.dirty); f.save{path="Content/Caldera.vfx"}`)
			cinematic, err := os.ReadFile("docs/examples/automation/vfx-cinematic.lua")
			check(err)
			sheet = run(string(cinematic))
			check(os.WriteFile("integration_test_vfx_cinematic.png", sheet.PNG, 0600))
			run(`local f=kaiju.vfx
   local d=f.current()
   assert(d.resolution=="half" and not d.overdraw and d.time==2.35)
   assert(f.inspect{layer="Valley fog"}.layer.appearance.cinematic.density>3)`)
			run(`kaiju.vfx.seek{time=2.35,overdraw=true}`)
			heat := run(`assert(kaiju.vfx.current().overdraw)
   kaiju.render.capture{target="vfx",time=2.35,width=1280,height=720}`)
			if len(heat.PNG) == 0 || bytes.Equal(sheet.PNG, heat.PNG) {
				panic("overdraw did not change live capture")
			}
			check(os.WriteFile("integration_test_vfx_overdraw.png", heat.PNG, 0600))
			run(`kaiju.vfx.seek{time=2.35,resolution="full",overdraw=false}`)
			run(`local f=kaiju.vfx; f.current(); f.save{path="Content/Inversion.vfx"}`)
			procedural, err := os.ReadFile("docs/examples/automation/vfx-procedural.lua")
			check(err)
			sheet = run(string(procedural))
			check(os.WriteFile("integration_test_vfx_halo.png", sheet.PNG, 0600))
			run(`local f=kaiju.vfx
   local d=f.current()
   assert(d.live>0 and d.dropped==0)
   assert(f.inspect{layer="Golden dust"}.layer.motion[1].type=="morph")
   f.save{path="Content/Halo.vfx"}`)
			shower, err := os.ReadFile("docs/examples/automation/vfx-events.lua")
			check(err)
			sheet = run(string(shower))
			check(os.WriteFile("integration_test_vfx_events.png", sheet.PNG, 0600))
			run(`local d=kaiju.vfx.current();assert(d.trigger=="rain" and d.live==54 and d.dropped==0)`)
			rings := func(trigger string) []byte {
				frame, err := call("capture", session.Args{"target": "vfx", "time": 0.6, "layer": "Rings", "trigger": trigger})
				check(err)
				return frame.PNG
			}
			if bytes.Equal(rings("rain"), rings("")) {
				panic("trigger did not produce visible collision rings")
			}
			run(`local f=kaiju.vfx; assert(f.current().trigger=="rain");f.save{path="Content/Shower.vfx"}`)
			controls, err := os.ReadFile("docs/examples/automation/vfx-parameters.lua")
			check(err)
			sheet = run(string(controls))
			check(os.WriteFile("integration_test_vfx_parameters.png", sheet.PNG, 0600))
			run(`local d=kaiju.vfx.current()
   assert(d.parameters[1].default==1 and d.overrides.charge==0.5 and d.live==32)`)
			reject(`local f=kaiju.vfx; f.current(); f.patch{set={name="Rejected"}}; f.preview{parameters={charge=2}}`)
			signal := func(options session.Args) []byte {
				options["target"], options["time"] = "vfx", 0.5
				frame, err := call("capture", options)
				check(err)
				return frame.PNG
			}
			if bytes.Equal(signal(session.Args{}), signal(session.Args{"parameters": session.Args{"charge": 0}})) {
				panic("VFX capture ignored charge override")
			}
			run(`local d=kaiju.vfx.current()
   assert(d.name=="Aurora signal" and d.overrides.charge==0.5 and d.live==32)`)
			run(`kaiju.vfx.seek{time=0.5,parameters={}}`)
			run(`local f=kaiju.vfx;assert(next(f.current().overrides)==nil)
   f.preview{parameters={charge=0.25},time=0.5,playing=false}`)
			run(`local f=kaiju.vfx;assert(f.current().overrides.charge==0.25);f.save{path="Content/Signal.vfx"}`)
			run(`local f=kaiju.vfx; assert(f.inspect{path="Content/Signal.vfx"}.parameters[1].default==1)`)
			rendered, err := call("execute", session.Args{
				"script":  `local fx=kaiju.vfx; fx.create{preset="violet-ascension"}; assert(#fx.inspect().layers==15); fx.preview{time=2.25,playing=false}`,
				"capture": session.Args{"target": "vfx", "times": []float64{0.65, 1.95, 2.15, 2.7}, "columns": 2, "width": 1440, "height": 810},
			})
			check(err)
			check(os.WriteFile("integration_test_vfx_violet.png", rendered.PNG, 0600))
			if host.Window.GpuInstance.PrimaryDevice().PhysicalDevice.FindGraphicsFamiliy().TimestampValidBits != 0 {
				result := run(`kaiju.vfx.gpu_profile{frames=12}`)
				action := result.Data.(session.Args)["action"].(session.Args)
				if action["frame"].(session.Args)["samples"] != json.Number("12") || action["passes"].(session.Args)["vfx_additive"] == nil {
					panic(fmt.Sprint(action))
				}
				if host.Window.GpuInstance.PrimaryDevice().GPUTiming().Statistics.Supported {
					work, ok := action["vfxInvocations"].(session.Args)
					if !ok || work["frames"] != json.Number("12") || work["fragmentsPerFrame"] == json.Number("0") || work["verticesPerFrame"] == json.Number("0") {
						panic(fmt.Sprint("missing VFX invocation counts ", action))
					}
				}
				fmt.Println("VFX timing", action)
			}
			if path := os.Getenv("KAIJU_AUTOMATION_VFX_VIDEO"); path != "" {
				check(editor.IntegrationVFXClip(ctx, h, path))
				run(`local d=kaiju.vfx.current();assert(d.time==2.25 and not d.playing and #d.layers==15)`)
			}
			run(`local f=kaiju.vfx; f.current(); f.save{path="Content/Violet.vfx"}`)
			helix, err := os.ReadFile("docs/examples/automation/helix.lua")
			check(err)
			sheet = run(string(helix))
			check(os.WriteFile("integration_test_vfx_helix.png", sheet.PNG, 0600))
			run(`local f=kaiju.vfx
   assert(#f.current().layers==7)
   f.patch{layer="Spiral",set={appearance={turns=-2,coil=0.38}}}
   f.preview{time=0.8,playing=false}`)
			run(`local f=kaiju.vfx; f.current(); assert(f.inspect{layer="Spiral"}.layer.appearance.turns==-2)`)
			solar, err := os.ReadFile("docs/examples/vfx/solar-wind.vfx")
			check(err)
			_, err = call("execute", session.Args{
				"script": `local f=kaiju.vfx; f.current(); f.replace{source=kaiju.params().source}; f.preview{time=3,playing=false}`,
				"params": session.Args{"source": string(solar)},
			})
			check(err)
			run(`local e=kaiju.vfx.current().execution
   assert(e.Photosphere=="cpu")
   assert((e["Magnetic equator"]=="compute" and e["Polar jets"]=="analytical") or
          (e["Magnetic equator"]=="cpu" and e["Polar jets"]=="cpu"))`)
			reject(`kaiju.vfx.seek{time=3,qualityPercent=51}`)
			run(`kaiju.vfx.seek{time=3,qualityPercent=50}`)
			run(`local f=kaiju.vfx
   local d=f.current()
   local q=d.layerQualityPercent
   assert(d.qualityPercent==50 and q.Photosphere==100)
   if d.execution["Outer dust"]~="cpu" then
     assert(q["Magnetic equator"]==50 and q["Outer dust"]==25 and q["Polar jets"]==75)
   else
     assert(q["Outer dust"]==100)
   end
   f.patch{layer="Outer dust",set={qualityPriority="critical"}}
   f.variation{name="Full dust"}`)
			dust := func(variation string) []byte {
				opts := session.Args{"target": "vfx", "time": 3, "layer": "Outer dust"}
				if variation != "" {
					opts["variation"] = variation
				}
				frame, err := call("capture", opts)
				check(err)
				return frame.PNG
			}
			thin, full := dust(""), dust("Full dust")
			if host.Window.GpuInstance.PrimaryDevice().PhysicalDevice.FindGraphicsFamiliy().TimestampValidBits != 0 {
				comparison := run(`kaiju.render.capture{target="vfx",time=3,width=1200,height=360,columns=2,
					layer="Outer dust",studio="night",pitch=-30,profileFrames=8,gpuBudgetMs=500,maxError=1,
					shots={{label="Preview"},{variation="Full dust"}}}`)
				result := comparison.Data.(session.Args)["capture"].(session.Args)
				if result["matched"] != true || result["recommendedShot"] == nil {
					panic(fmt.Sprint(result))
				}
				fmt.Println("VFX recommended shot", result["recommendedShot"], "frame ms", result["gpuFrameMs"])
				check(os.WriteFile("integration_test_vfx_comparison.png", comparison.PNG, 0600))
			}
			if bytes.Equal(thin, full) {
				run(`assert(kaiju.vfx.current().execution["Outer dust"]=="cpu")`)
			}
			run(`local f=kaiju.vfx
   assert(f.current().qualityPercent==50 and f.inspect{layer="Outer dust"}.layer.qualityPriority=="background")`)
			run(`kaiju.vfx.seek{time=3,qualityPercent=100}`)
			run(`assert(kaiju.vfx.current().layerQualityPercent["Outer dust"]==100)`)
			comet, err := os.ReadFile("docs/examples/vfx/comet-trail.vfx")
			check(err)
			_, err = call("execute", session.Args{
				"script": `local f=kaiju.vfx; f.current(); f.replace{source=kaiju.params().source}; f.preview{time=1.5,moving=true,playing=false}`,
				"params": session.Args{"source": string(comet)},
			})
			check(err)
			run(`assert(kaiju.vfx.current().moving)`)
			trail := func(moving bool) []byte {
				frame, err := call("capture", session.Args{"target": "vfx", "time": 1.5, "layer": "Wake", "moving": moving})
				check(err)
				return frame.PNG
			}
			if bytes.Equal(trail(true), trail(false)) {
				panic("the moving source did not emit a visible trail")
			}
			sheet, err = call("capture", session.Args{"target": "vfx", "times": []float64{0.2, 1.0, 1.8, 2.6}, "columns": 2, "width": 1440, "height": 810})
			check(err)
			check(os.WriteFile("integration_test_vfx_comet.png", sheet.PNG, 0600))
			run(`local d=kaiju.vfx.current(); assert(d.moving and d.time==1.5 and not d.playing)`)
			crown, err := os.ReadFile("docs/examples/vfx/echo-crown.vfx")
			check(err)
			_, err = call("execute", session.Args{
				"script": `local f=kaiju.vfx; f.current(); f.replace{source=kaiju.params().source}; f.preview{time=0,moving=false,playing=false}`,
				"params": session.Args{"source": string(crown)},
			})
			check(err)
			run(`local d=kaiju.vfx.current()
   assert(d.execution.Crown=="cpu" or #d.gpuScheduledLayers==4)`)
			cancel()
			host.RunOnMainThread(func() { cleanup(); os.RemoveAll(root); fmt.Println("automation-vfx passed"); os.Exit(0) })
		}()
	})
}
