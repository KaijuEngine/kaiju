//go:build editor && debug

package integration_testing

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/systems/sequence"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine_entity_data/content_id"
	audio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	controller "kaijuengine.com/engine_entity_data/engine_entity_data_sequence"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gpu_types"
)

func init() { tests["sequence-runtime"] = integrationSequenceRuntime }

// Drive real runtime bindings on exact simulation ticks. Both a frame clip
// and a sequence affect the left sprite. The right sprite uses a variation.
func integrationSequenceRuntime(h *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	check := func(ok bool, detail any) {
		if !ok {
			panic(fmt.Sprint("sequence runtime: ", detail))
		}
	}
	ed, err := newWorkspaceTestEditor(h)
	must(err)
	fs, cache := ed.ProjectFileSystem(), ed.Cache()
	must(fs.MkdirAll("Content", 0755))
	atlas := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	for i, c := range []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}} {
		draw.Draw(atlas, image.Rect(i*16, 0, (i+1)*16, 16), image.NewUniform(c), image.Point{}, draw.Src)
	}
	var buf bytes.Buffer
	must(png.Encode(&buf, atlas))
	must(fs.WriteFile("Content/Test.png", buf.Bytes(), 0644))
	// Silent looping source. Verify voice identity and gain without audio output.
	const wav = "RIFF\x2c\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00" +
		"\x40\x1f\x00\x00\x40\x1f\x00\x00\x01\x00\x08\x00data\x08\x00\x00\x00\x80\x80\x80\x80\x80\x80\x80\x80"
	must(fs.WriteFile("Content/Silent.wav", []byte(wav), 0644))
	must(cache.Build(fs))
	src, err := authoring.NewSprite(fs, cache, "Content/Test.png", "Content/Test.sprite")
	must(err)
	doc := src.Document()
	doc.PixelsPerUnit = 16
	doc.Regions = nil
	for i, id := range []string{"red", "green"} {
		f := visual2d.Frame{Source: matrix.Vec4i{int32(16 * i), 0, 16, 16}, Size: matrix.Vec2i{16, 16}, Pivot: matrix.Vec2{8, 8}}
		doc.Regions = append(doc.Regions, visual2d.Region{ID: id, Name: id, Frame: f})
		doc.Layers = append(doc.Layers, visual2d.SpriteLayer{ID: id, Name: id, Region: id, Visible: i == 0, Tint: matrix.ColorWhite(), Opacity: 1})
	}
	doc.Variations = []visual2d.Variation{{ID: "go", Name: "Go", Layers: []string{"green"}}}
	doc.Clips = []visual2d.FrameClip{{ID: "blink", Name: "Blink", FPS: 4, Loop: true, Frames: []visual2d.ClipFrame{{Region: "red", Hold: 1}, {Region: "green", Hold: 1, Event: "tick"}}}}
	must(src.Edit(doc))
	must(src.Save())
	db := h.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	db.SetProjectContentIndex(cache.List())
	sound, err := cache.Resolve("Content/Silent.wav")
	must(err)
	h.SetSimulationPaused(true)
	h.FixedClock().SetFixedTimeStep(.125)
	entity := func(id engine.EntityId) *engine.Entity { e := h.NewEntity(); check(h.SetEntityId(e, id), id); return e }
	runner, sign, lamp, mixer := entity("runner"), entity("sign"), entity("lamp"), entity("mixer")
	runner.Transform.SetPosition(matrix.Vec3{-1, 0, 0})
	sign.Transform.SetPosition(matrix.Vec3{1, 0, 0})
	light.LightEntityData{Type: light.LightTypePoint, Intensity: 1, Constant: 1}.Init(lamp, h)
	lm := lamp.NamedData("LightModule")[0].(*light.LightModule)
	audio.PlaySoundEntityData{SoundId: content_id.Sound(sound.Id()), Trigger: "play", Volume: .1, Loop: true}.Init(mixer, h)
	check(len(mixer.NamedData(audio.SoundBindingKey())) == 1, "unavailable audio source")
	source := mixer.NamedData(audio.SoundBindingKey())[0].(*audio.Player)
	track := func(target, key string, values ...any) sequence.Track {
		tr := sequence.Track{Target: target, Property: key}
		for i := 0; i < len(values); i += 2 {
			tr.Keys = append(tr.Keys, sequence.Key{Time: values[i].(float64), Value: values[i+1]})
		}
		return tr
	}
	player := func(tracks ...sequence.Track) *controller.Player {
		data, err := json.Marshal(sequence.Document{Root: "shot", Clips: []sequence.Clip{{ID: "shot", Name: "Test", Duration: 1, Speed: 1, Mode: "once", Tracks: tracks}}})
		must(err)
		e := h.NewEntity()
		controller.SequenceEntityData{Sequence: string(data)}.Init(e, h)
		return controller.SequenceFor(e)
	}
	// Register the controller before the frame clip to exercise animation callback ordering.
	p := player(
		track("runner", "sprite.tint", 0., matrix.ColorWhite(), 1., matrix.Color{.7, .7, 1, 1}),
		track("runner", "sprite.opacity", 0., 1., 1., .75),
		track("runner", "sprite.material", 0., "", .5, assets.MaterialDefinitionSpriteOrdered, .75, ""),
		track("sign", "sprite.variation", 0., "", .5, "go"),
		track("sign", "sprite.layer", 0., "", .75, "red", 1., ""),
		track("lamp", "light.color", 0., matrix.Vec3{1, 0, 0}, 1., matrix.Vec3{0, 0, 1}),
		track("lamp", "light.intensity", 0., 2., 1., 10.),
		track("mixer", "audio.play", .25, "play"),
		track("mixer", "audio.volume", 0., 0., 1., 1.))
	data := sprite.SpriteRendererEntityData{Sprite: content_id.Sprite(doc.ContentID), Tint: matrix.ColorWhite(), Opacity: 1, Parallax: matrix.Vec2{1, 1}}
	data.Init(sign, h)
	data.Clip, data.ClipSpeed = "blink", 1
	data.Init(runner, h)
	anim := sprite.PlaybackFor(runner)
	ticks := 0
	anim.OnEvent.Add(func(frame visual2d.ClipFrame) { ticks++ })
	cam := cameras.NewStandardCameraOrthographic(4, 2, 160, 80, matrix.Vec3{0, 0, 5})
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 5}, matrix.Vec3{})
	target, err := h.RenderTargets.Create(rendering.RenderTargetOptions{Name: "sequence-runtime", Width: 160, Height: 80, Depth: true, ColorFormat: gpu_types.FormatR8g8b8a8Unorm})
	must(err)
	_, err = h.RenderViews.Create(rendering.RenderViewOptions{Name: target.Name(), Target: target, Camera: cam, LayerMask: rendering.RenderLayerWorld, Clear: true})
	must(err)
	must(p.Play())
	voice := source.Handle
	check(voice == 0, "audio played before the first cue")
	var inspect func(int)
	inspect = func(n int) {
		t := float32(n) / 8
		must(p.Err())
		check(p.Time() == float64(t) && anim.Time() == float64(t), fmt.Sprintf("clocks at step %d: %v %v", n, p.Time(), anim.Time()))
		check(lm.Data.Intensity == 2+t*8 && lm.Data.Diffuse == (matrix.Vec3{1 - t, 0, t}), lm.Data)
		// The renderer caches a value copy. Reapplying the sampled state
		// should be a no-op even while simulation is paused.
		cached := h.Lighting().Lights.UpdateCache(cam.Position())[0]
		cached.ResetFrameDirty()
		cached.SetIntensity(lm.Data.Intensity)
		cached.SetDiffuse(lm.Data.Diffuse)
		check(cached.IsValid() && !cached.FrameDirty(), "stale renderer light cache")
		s := sprite.RuntimeFor(runner)
		check(s.Opacity == 1-.25*t && matrix.Abs(s.Tint[0]-(1-.3*t)) < 1e-6 &&
			(string(s.Material) == assets.MaterialDefinitionSpriteOrdered) == (n >= 4 && n < 6), s)
		check(source.Volume() == t, source.Volume())
		if n == 2 {
			voice = source.Handle
			check(voice != 0, "cue did not play")
		}
		check(source.Handle == voice, "volume track restarted the voice")
		check(ticks == (n+2)/4, ticks)
		pixels := captureTemporalPane(h, target)
		for i, green := range []bool{n%4 >= 2, n == 4 || n == 5 || n == 8} {
			c := pixels.RGBAAt(40+i*80, 40)
			check(green && int(c.G) > int(c.R)+40 || !green && int(c.R) > int(c.G)+40, fmt.Sprintf("step %d, sprite %d, got %v", n, i, c))
		}
		if n < 8 {
			h.StepSimulation()
			h.RunAfterFrames(2, func() { inspect(n + 1) })
			return
		}
		check(!p.Playing() && p.EventCount() == 1 && ticks == 2, "endpoint")
		must(p.Seek(.25))
		check(p.EventCount() == 1 && source.Handle == voice && source.Volume() == .25, "seek replayed audio")
		check(lm.Data.Intensity == 4 && anim.Time() == 1, "seek changed an independent clock")
		source.Stop()
		ed.cleanup()
		fmt.Println("sequence-runtime passed")
		os.Exit(0)
	}
	h.RunAfterFrames(5, func() { inspect(0) })
}
