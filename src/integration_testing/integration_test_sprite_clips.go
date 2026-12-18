//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"weak"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine_entity_data/content_id"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gpu_types"
)

func init() { tests["sprite-clips"] = integrationSpriteClips }

func integrationSpriteClips(host *engine.Host) {
	root := automationEditorFixture()
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	var details *document.Document
	markup.InspectDocument = func(path string, d *document.Document) {
		if filepath.Base(path) == "stage_workspace_details.go.html" {
			details = d
		}
	}
	ed, w, cleanup, err := editor.IntegrationSpriteEditor(host, root)
	markup.InspectDocument = nil
	must(err)
	fs, cache := ed.ProjectFileSystem(), ed.Cache()

	check := func(ok bool, msg string) {
		if !ok {
			panic("sprite-clips: " + msg)
		}
	}
	const dest = "Content/Runner.sprite"
	sheet := image.NewNRGBA(image.Rect(0, 0, 96, 32))
	for i, c := range []color.NRGBA{{235, 51, 67, 255}, {28, 82, 254, 255}, {44, 216, 96, 255}} {
		x, y := 32*i+16, 10-i*3
		box := func(r image.Rectangle, fill color.NRGBA) {
			draw.Draw(sheet, r, image.NewUniform(fill), image.Point{}, draw.Src)
		}
		box(image.Rect(x-8, y, x+8, y+13), c)
		box(image.Rect(x-5, y-3, x+5, y), c)
		box(image.Rect(x+3, y+1, x+5, y+4), color.NRGBA{255, 255, 255, 255})
		box(image.Rect(x-7+i*2, y+13, x-3+i*2, y+17), c)
		box(image.Rect(x+3-i*2, y+13, x+7-i*2, y+17), c)
	}
	var b bytes.Buffer
	must(png.Encode(&b, sheet))
	must(fs.WriteFile("Content/Runner.png", b.Bytes(), 0644))
	must(cache.Build(fs))
	el := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		check(ok, "missing "+id)
		return e
	}
	click := func(id string) {
		e := el(id)
		check(e.UI.IsActive(), "inactive "+id)
		e.UI.ExecuteEvent(ui.EventTypeClick)
	}
	field := func(id string) string { return el(id).UI.ToInput().Text() }
	set := func(id, value string) { el(id).UI.ToInput().SetTextWithoutEvent(value) }
	submit := func(id, value string) { set(id, value); el(id).UI.ExecuteEvent(ui.EventTypeSubmit) }
	open := func(name string) {
		cc, err := ed.Cache().Resolve(name)
		must(err)
		result := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorOpenRelatedAsset, Params: map[string]string{"asset": cc.Id(), "workspace": "sprite"}})
		check(result.OK, result.Message)
	}
	back := func() {
		r := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorReturnFromAsset})
		check(r.OK, r.Message)
	}
	read := func() visual2d.SpriteDocument {
		cc, err := ed.Cache().Resolve(dest)
		must(err)
		raw, err := fs.ReadFile(dest)
		must(err)
		d, err := visual2d.DecodeSprite(raw, cc.Id())
		must(err)
		return d
	}

	var doc visual2d.SpriteDocument
	host.RunAfterFrames(3, func() {
		open("Content/Runner.png")
		click("sheet")
		click("apply")
		click("animate")
		click("clipNew")
		submit("clipName", "Walk")
		submit("clipFPS", "4")
		submit("frameHold", "2")
		el("entries").Children[2].UI.ExecuteEvent(ui.EventTypeDragStart)
		el("canvas").UI.ExecuteEvent(ui.EventTypeDrop)
		check(field("frameHold") == "1", "drop did not append a frame")
		submit("frameEvent", "Step")
		click("pointAdd")
		submit("pointName", "Hat")
		submit("pointY", "4")
		el("entries").Children[3].UI.ExecuteEvent(ui.EventTypeClick)
		click("clipNew")
		submit("clipName", "Jump")
		click("clipLoop")
		click("clipPing")
		el("entries").Children[1].UI.ExecuteEvent(ui.EventTypeClick)
		click("frameAppend")
		click("clipPrev")
		check(field("clipName") == "Walk", "select previous clip")
		click("clipPlay")
		w.Update(.51)
		click("clipPlay")
		check(field("frameEvent") == "Step" && field("pointName") == "Hat", "studio play did not reach Step")
		submit("clipFPS", "8")
		click("undo")
		check(field("clipFPS") == "4", "undo FPS")
		click("redo")
		check(field("clipFPS") == "8", "redo FPS")
		click("save")
		doc = read()
		check(len(doc.Clips) == 2 && doc.Clips[0].FPS == 8 && len(doc.Clips[1].Frames) == 2, "clip save")
		back()
	})
	host.RunAfterFrames(9, func() {
		open(dest)
		click("animate")
		check(field("clipFPS") == "8", "reopen FPS")
		submit("clipFPS", "4")
		click("save")
		back()
	})
	host.RunAfterFrames(15, func() {
		open(dest)
		click("animate")
		check(field("clipFPS") == "4", "restored FPS")
		click("frameNext")
		click("clipOnion")
		check(field("frameEvent") == "Step" && field("pointY") == "4", "restored metadata")
		check(read().Clips[0].ID == doc.Clips[0].ID, "unstable clip ID")
		doc = read()
	})
	cam := cameras.NewStandardCameraOrthographic(8, 4, 320, 160, matrix.Vec3{0, 0, 5})
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 5}, matrix.Vec3{})
	target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{Name: "sprite-clips", Width: 320, Height: 160, Depth: true, ColorFormat: gpu_types.FormatR8g8b8a8Unorm})
	must(err)
	_, err = host.RenderViews.Create(rendering.RenderViewOptions{Name: target.Name(), Target: target, Camera: cam, LayerMask: rendering.RenderLayerWorld, Clear: true})
	must(err)
	m := ed.StageView().Manager()

	var settings renderer.SpriteRendererEntityData
	row := func(name string) *document.Element {
		list, _ := details.GetElementById("boundEntityDataList")
		for _, row := range list.Children[1].Children[1].Children {
			if strings.ReplaceAll(row.Children[0].InnerLabel().Text(), " ", "") == name {
				return row
			}
		}
		panic("missing " + name)
	}
	pick := func(name string) {
		sel := row("Clip").Children[7].Children[0].UI.ToSelect()
		sel.PickOptionByLabel(name)
		check(row("Clip").Children[7].Children[0].UI.ToSelect().Name() == name, "unable to select "+name)
	}
	speed := func(value string) {
		input := row("ClipSpeed").Children[1].Children[0].UI
		input.ToInput().SetTextWithoutEvent(value)
		input.ExecuteEvent(ui.EventTypeChange)
	}
	reopen := func() {
		m.DeselectEntity(m.List()[0])
		must(m.LoadStage(m.StageId(), host, cache, ed.Project()))
		ed.History().Clear()
		for _, e := range m.List() {
			for _, binding := range e.DataBindings() {
				data_binding_renderer.Attached(binding, weak.Make(host), m, e)
			}
		}
	}
	checkSaved := func(expected float32) renderer.SpriteRendererEntityData {
		e := m.List()[0]
		m.SelectEntity(e)
		data, ok := data_binding_renderer.SpriteSettings(e.DataBindingsByKey(renderer.BindingKey())[0])
		check(ok && data.ClipSpeed == expected && data.Clip == doc.Clips[0].ID, "lost speed or clip after reopen")
		check(row("Clip").Children[7].Children[0].UI.ToSelect().Name() == "Walk", "lost clip label")
		return data
	}
	host.RunAfterFrames(22, func() {
		capture, err := captureScreenshotImage(host)
		must(err)
		must(os.MkdirAll(".cache", 0755))
		must(writeScreenshotImage(capture, ".cache/sprite-clips.png"))
		back()
		host.AssetDatabase().(*editor_embedded_content.EditorContent).SetProjectContentIndex(cache.List())
		settings = renderer.SpriteRendererEntityData{Sprite: content_id.Sprite(doc.ContentID), Region: doc.Regions[0].ID, ClipSpeed: 1, Opacity: 1, Tint: matrix.ColorWhite(), Size: matrix.Vec2{2, 2}, Parallax: matrix.Vec2{1, 1}}
		e := m.AddEntity("Runner", matrix.Vec3{-2, 0, 0})
		b := entity_data_binding.ToDataBinding("Sprite Renderer", &settings)
		b.Gen.RegisterKey = renderer.BindingKey()
		e.AddDataBinding(&b)
		data_binding_renderer.Attached(&b, weak.Make(host), m, e)
		m.SelectEntity(e)
	})
	var playback *renderer.Playback
	var runtime *engine.Entity
	var cancelFade func()
	var stepCount int
	host.RunAfterFrames(28, func() {
		pick("Walk")
		check(settings.Clip == doc.Clips[0].ID && settings.Region == "", "select Walk")
		ed.History().Undo()
		check(settings.Clip == "" && settings.Region == doc.Regions[0].ID, "undo Walk")
		ed.History().Redo()
		check(settings.Clip == doc.Clips[0].ID, "redo Walk")
		speed("2")
		check(settings.ClipSpeed == 2, "edit ClipSpeed")
		must(m.SetStageId("Motion", cache))
		must(m.SaveStage(cache, fs))
		reopen()
	})
	host.RunAfterFrames(31, func() {
		saved := checkSaved(2)
		runtime = engine.NewEntity(host.WorkGroup())
		runtime.Transform.SetPosition(matrix.Vec3{2, 0, 0})
		// The animation track is evaluated before the sprite's own clock.
		// Re-registering that clock on every write would starve playback.
		cancelFade = host.AddAnimationUpdate(func(float64) {
			if playback.Playing() {
				first := runtime.ShaderData()
				next := *renderer.RuntimeFor(runtime)
				next.Tint[2] = 0
				must(next.Refresh(runtime, host))
				check(first == runtime.ShaderData(), "tint replaced the draw")
			}
		})
		saved.Init(runtime, host)
		playback = renderer.PlaybackFor(runtime)
		playback.OnEvent.Add(func(f visual2d.ClipFrame) {
			check(f.Event == "Step", "wrong event")
			stepCount++
		})
		must(playback.Seek(.51))
		hat, ok := playback.Attachment("Hat")
		check(ok && hat == (matrix.Vec3{2, .75, 0}), fmt.Sprintf("hat position %v", hat))
	})
	host.RunAfterFrames(34, func() {
		img := captureTemporalPane(host, target)
		a, b := img.RGBAAt(80, 80), img.RGBAAt(240, 80)
		check(a.R > 155 && a.B < 100 && b.B > 155 && b.R < 100, fmt.Sprintf("expected red Walk preview and blue Step, got %v %v", a, b))
		must(writeScreenshotImage(img, ".cache/sprite-clips-walk.png"))
		must(playback.Seek(.75))
		check(playback.Current().Region == doc.Regions[0].ID, "loop boundary")
		check(stepCount == 0, "seek emitted events")
		must(playback.Seek(.499))
		playback.Play()
		host.StepSimulation()
	})
	host.RunAfterFrames(38, func() {
		cancelFade()
		check(stepCount == 1 && playback.Current().Event == "Step", "tint track starved playback")
		check(playback.Time() == .499+host.FixedClock().FixedTimeStep()*2, "inspector speed did not affect playback")
		c := captureTemporalPane(host, target).RGBAAt(240, 80)
		check(c.B < 30 && c.G > 40, fmt.Sprintf("cached frame retained stale tint %v", c))
		host.SetSimulationPaused(false)
		pick("Jump")
		settingsCopy, _ := data_binding_renderer.SpriteSettings(m.List()[0].DataBindingsByKey(renderer.BindingKey())[0])
		must(settingsCopy.Refresh(runtime, host))
		playback.Pause()
		check(playback.Name() == "Jump" && playback.Mode() == "pingpong", fmt.Sprintf("jump got %q %q, applied %q expected %q, stage selection %d", playback.Name(), playback.Mode(), settingsCopy.Clip, doc.Clips[1].ID, len(m.Selection())))
	})
	host.RunAfterFrames(44, func() {
		img := captureTemporalPane(host, target)
		a, b := img.RGBAAt(80, 80), img.RGBAAt(240, 80)
		check(a.G > 155 && a.R < 100 && b.G > 155 && b.R < 100, fmt.Sprintf("expected green Jump in both renders, got %v %v", a, b))
		must(writeScreenshotImage(img, ".cache/sprite-clips-jump.png"))
		pick("Walk")
		speed("1")
		must(m.SaveStage(cache, fs))
		reopen()
	})
	host.RunAfterFrames(50, func() {
		checkSaved(1)
		d, err := authoring.Open(root, m.StageId())
		must(err)
		report, err := d.ValidateProject(context.Background())
		must(err)
		check(report.Valid && report.Materials == 0 && report.Components == 1, fmt.Sprintf("validation %+v", report))
		d.Close()
		cleanup()
		_ = os.RemoveAll(root)
		fmt.Println("sprite-clips passed, Walk, Jump, Step, Hat and Stage Details, validated 0/0 project materials")
		os.Exit(0)
	})
}
