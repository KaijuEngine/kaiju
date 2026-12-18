//go:build editor

package integration_testing

import (
	"fmt"
	"os"
	"weak"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["sprite-renderer"] = integrationSpriteRenderer }

func integrationSpriteRenderer(host *engine.Host) {
	history := &memento.History{}
	history.Initialize(16)
	manager := &editor_stage_manager.StageManager{}
	manager.Initialize(host, history, nil)
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 5}, matrix.Vec3{})
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionEditorPicking)
	if err != nil {
		panic(err)
	}
	target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{Name: gpuPickingRenderName, Width: host.Window.Width(), Height: host.Window.Height(), Depth: true})
	if err != nil {
		panic(err)
	}
	_, err = host.RenderViews.Create(rendering.RenderViewOptions{Name: gpuPickingRenderName, Target: target, Camera: host.PrimaryCamera(), LayerMask: rendering.RenderLayerEditorPicking, Clear: true, Sort: -90})
	if err != nil {
		panic(err)
	}
	settings := renderer.SpriteRendererEntityData{Texture: assets.TextureSquare, Size: matrix.Vec2{1, 1}, Tint: matrix.ColorWhite(), Opacity: .6}
	add := func(name string, order int32) (*editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
		e := manager.AddEntity(name, matrix.Vec3{})
		s := settings
		s.Order = order
		b := entity_data_binding.ToDataBinding("SpriteRendererEntityData", &s)
		b.Gen.RegisterKey = renderer.BindingKey()
		data_binding_renderer.Attached(&b, weak.Make(host), manager, e)
		if e.StageData.PickingShaderData == nil || e.StageData.WorldBvh == nil || e.StageData.Mesh != nil {
			panic("sprite preview failed to register its picking proxy and bounds")
		}
		return e, &b
	}
	back, _ := add("back", 0)
	front, b := add("front", 1)
	parent := manager.AddEntity("parent", matrix.Vec3{})
	front.Entity.SetParent(&parent.Entity)
	game := host.NewEntity()
	game.SetParent(&parent.Entity)
	settings.Init(game, host)
	data := game.ShaderData().Base()
	var legacy sprite.Sprite
	legacy.Init(1, 0, 1, 1, host, assets.TextureSquare, matrix.ColorWhite())
	legacyData := legacy.ShaderData(0)
	tex, err := host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		panic(err)
	}
	legacy.SetFlipBookAnimation(10, []*rendering.Texture{tex, tex})
	frame := legacy.ShaderData(1)
	check := func(want *editor_stage_manager.StageEntity) {
		_, id, err := readVisiblePickingIDs(host, mat)
		if err != nil || id != want.PickID {
			panic(fmt.Sprintf("pick %d, expected %s (%d): %v", id, want.Name(), want.PickID, err))
		}
	}
	host.RunAfterFrames(10, func() {
		check(front)
		if !legacyData.IsDestroyed() || frame.Transform() != &legacy.Entity.Transform {
			panic("legacy flip-book replacement failed")
		}
		if data.Transform() != &game.Transform || game.Parent != &parent.Entity || data.IsDestroyed() {
			panic("renderer replaced authored entity or transform")
		}
		parent.Deactivate()
		if data.IsInView() {
			panic("deactivated sprite still active")
		}
	})
	host.RunAfterFrames(15, func() {
		check(back)
		parent.Activate()
		parent.Transform.SetPosition(matrix.Vec3{500, 0, 0})
	})
	host.RunAfterFrames(20, func() {
		check(back)
		if game.Transform.WorldPosition()[0] != 500 {
			panic("parent transform lost")
		}
		parent.Transform.SetPosition(matrix.Vec3{})
	})
	host.RunAfterFrames(25, func() {
		check(front)
		pick := front.StageData.PickingShaderData.Base()
		data_binding_renderer.Detatched(b, weak.Make(host), manager, front)
		if !pick.IsDestroyed() || front.StageData.PickingShaderData != nil || front.StageData.WorldBvh != nil {
			panic("detached sprite retained picking or bounds")
		}
		host.DestroyEntity(&parent.Entity)
		host.DestroyEntity(&legacy.Entity)
	})
	host.RunAfterFrames(32, func() {
		check(back)
		if !data.IsDestroyed() || !frame.IsDestroyed() {
			panic("sprite teardown left live draws")
		}
		fmt.Println("sprite-renderer passed")
		os.Exit(0)
	})
}
