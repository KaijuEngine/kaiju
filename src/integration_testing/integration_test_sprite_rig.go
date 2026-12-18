//go:build editor

package integration_testing

import (
	"fmt"
	"os"
	"weak"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_stage_manager"
	stage "kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	v "kaijuengine.com/engine/systems/visual2d"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["sprite-rig"] = integrationSpriteRig }

// Compare live deformation on the same Vulkan draw with the Stage preview
// evaluated at authored times. The stationary red surface exposes sorting
// mistakes and stale vertex buffers when both rig samples move away.
func integrationSpriteRig(h *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	check := func(ok bool, msg string) {
		if !ok {
			panic("sprite-rig: " + msg)
		}
	}
	history := &memento.History{}
	history.Initialize(16)
	manager := &editor_stage_manager.StageManager{}
	manager.Initialize(h, history, nil)
	h.SetSimulationPaused(true)
	h.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3{})
	tex, err := h.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	must(err)
	size := matrix.Vec2i{int32(tex.Width), int32(tex.Height)}
	w, height := matrix.Float(size[0]), matrix.Float(size[1])
	center := matrix.Vec2{w / 2, height / 2}
	const id = "test-rig"
	weights := []v.BoneWeight{{Bone: "bone", Weight: 1}}
	doc := v.SpriteDocument{
		Header:  v.Header{Kind: "sprite", Version: 1, ContentID: id},
		Texture: assets.TextureSquare, PixelsPerUnit: w / 2,
		Regions: []v.Region{{ID: "panel", Name: "Panel", Frame: v.Frame{Source: matrix.Vec4i{0, 0, size[0], size[1]}, Size: size, Pivot: center}}},
		Rig: &v.Rig{
			Meshes:      []v.RigMesh{{ID: "skin", Region: "panel", Vertices: []matrix.Vec2{{0, 0}, {w, 0}, {w, height}, {0, height}}, Triangles: []uint32{0, 1, 2, 0, 2, 3}, Weights: [][]v.BoneWeight{weights, weights, weights, weights}}},
			Bones:       []v.RigBone{{ID: "bone", Pivot: center, End: matrix.Vec2{w, height / 2}}},
			Attachments: []v.RigAttachment{{ID: "pin", Bone: "bone", Position: center}},
			Clips:       []v.RigClip{{ID: "move", Name: "Move", Duration: 1, Bones: []v.BoneTrack{{Bone: "bone", Keys: []v.BoneKey{{}, {Time: 1, Offset: matrix.Vec2{w, 0}}}}}}},
		},
	}
	data, err := doc.RuntimeBytes(size)
	must(err)
	root, err := os.MkdirTemp("", "kaiju-rig-*")
	must(err)
	fs, err := project_file_system.New(root)
	must(err)
	must(fs.WriteFile("test.sprite", data, 0644))
	db := h.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = &fs
	db.SetProjectContentIndex([]content_database.CachedContent{{Path: "test.sprite", Config: content_database.ContentConfig{ID: id}}})
	back := renderer.SpriteRendererEntityData{Texture: assets.TextureSquare, Size: matrix.Vec2{2, 2}, Tint: matrix.ColorRed(), Opacity: 1}
	must(back.Refresh(h.NewEntity(), h))
	game := h.NewEntity()
	s := renderer.SpriteRendererEntityData{Sprite: id, RigClip: "move", RigSpeed: 2, Size: back.Size, Tint: matrix.ColorGreen(), Opacity: 1, Order: 1}
	must(s.Refresh(game, h))
	p := renderer.PlaybackFor(game)
	first := game.ShaderData()
	preview := manager.AddEntity("Preview", matrix.Vec3{})
	s.Tint, s.RigTime, s.Order = matrix.ColorBlue(), 1, 2
	b := entity_data_binding.ToDataBinding("Sprite Renderer", &s)
	b.Gen.RegisterKey = renderer.BindingKey()
	stage.Attached(&b, weak.Make(h), manager, preview)
	verify := func(x matrix.Float) {
		at, ok := p.Attachment("pin")
		check(ok && at == (matrix.Vec3{x, 0, 0}) && p.RigAttachments()["pin"] == at, fmt.Sprintf("attachment %v", at))
		box, ok := p.Bounds()
		check(ok && box.Center == at && box.Extent[0] == 1, fmt.Sprintf("bounds %v", box))
		check(first == game.ShaderData(), "replaced runtime draw")
		box, _, _, ok = stage.SpriteSurface(preview)
		check(ok && box.Center[0] == 2*matrix.Float(s.RigTime) && stage.SpriteHit(preview, matrix.Vec2{.5, .5}, func(_ string, uv matrix.Vec2) bool { return uv == (matrix.Vec2{.5, .5}) }), "Stage bounds or UV")
	}
	pixel := func(channel int) {
		img, err := captureScreenshotImage(h)
		must(err)
		c := img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()/2)
		check([]uint8{c.R, c.G, c.B}[channel] > 170, fmt.Sprintf("expected channel %d, got %v", channel, c))
		fmt.Println("sprite-rig center", c)
	}
	h.RunAfterFrames(8, func() {
		verify(0)
		pixel(1)
		must(p.Seek(.5))
		verify(1)
		bad := renderer.RuntimeFor(game)
		bad.RigClip = "gone"
		check(bad.Refresh(game, h) != nil && bad.RigClip == "move", "bad clip did not roll back")
		verify(1)
		must(p.Seek(1))
	})
	h.RunAfterFrames(15, func() {
		verify(2)
		pixel(0)
		s.RigTime = 0
		stage.Updated(&b, weak.Make(h), preview)
	})
	h.RunAfterFrames(22, func() {
		verify(2)
		pixel(2)
		s.RigTime = 1
		stage.Updated(&b, weak.Make(h), preview)
		live := renderer.RuntimeFor(game)
		live.RigTime = .125
		must(live.Refresh(game, h))
		verify(.25)
		p.Play()
		h.StepSimulation()
	})
	h.RunAfterFrames(29, func() {
		check(p.Time() == .125+h.FixedClock().FixedTimeStep()*2, "speed or fixed-step clock")
		pixel(1)
		must(fs.Close())
		must(os.RemoveAll(root))
		fmt.Println("sprite-rig passed")
		os.Exit(0)
	})
}
