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
	"kaijuengine.com/engine/cameras"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["sprite-sorting"] = integrationSpriteSorting }

func integrationSpriteSorting(host *engine.Host) {
	history := &memento.History{}
	history.Initialize(32)
	manager := &editor_stage_manager.StageManager{}
	manager.Initialize(host, history, nil)
	cam := cameras.NewStandardCameraOrthographic(8, 4, float32(host.Window.Width()), float32(host.Window.Height()), matrix.Vec3{0, 0, 5})
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 5}, matrix.Vec3{})
	host.Cameras.Primary.ChangeCamera(cam)
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionEditorPicking)
	if err != nil {
		panic(err)
	}
	target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{Name: gpuPickingRenderName, Width: host.Window.Width(), Height: host.Window.Height(), Depth: true})
	if err != nil {
		panic(err)
	}
	_, err = host.RenderViews.Create(rendering.RenderViewOptions{Name: gpuPickingRenderName, Target: target, Camera: cam, LayerMask: rendering.RenderLayerEditorPicking, Clear: true, Sort: -90})
	if err != nil {
		panic(err)
	}

	add := func(name string, point matrix.Vec3, d renderer.SpriteRendererEntityData) *editor_stage_manager.StageEntity {
		e := manager.AddEntity(name, point)
		b := entity_data_binding.ToDataBinding("SpriteRendererEntityData", &d)
		b.Gen.RegisterKey = renderer.BindingKey()
		data_binding_renderer.Attached(&b, weak.Make(host), manager, e)
		if e.StageData.PickingShaderData == nil {
			panic("missing sprite pick proxy")
		}
		return e
	}
	_, err = host.TextureCache().InsertRawTexture("sprite-stripes", []byte{255, 0, 0, 255, 0, 0, 255, 255}, 2, 1, textures.TextureFilterLinear)
	if err != nil {
		panic(err)
	}
	bg := add("Background", matrix.Vec3{}, renderer.SpriteRendererEntityData{Texture: "sprite-stripes", LayerName: "Rear", SortingLayer: -1, Size: matrix.Vec2{2, 1}, Tint: matrix.ColorWhite(), Opacity: 1, Parallax: matrix.Vec2{.5, 0}, RepeatX: true, RepeatY: true})
	actor := renderer.SpriteRendererEntityData{Texture: assets.TextureSquare, LayerName: "Actors", SortingGroup: "Cast", GroupOrder: 2, SortY: true, SortOrigin: matrix.Vec2{0, -.1}, Size: matrix.Vec2{1, 1}, Tint: matrix.ColorGreen(), Opacity: 1, Parallax: matrix.Vec2{1, 1}}
	top := add("Top", matrix.Vec3{0, .1, 0}, actor)
	actor.Tint = matrix.ColorWhite()
	bottom := add("Bottom", matrix.Vec3{0, -.1, 0}, actor)
	overlay := add("Relative", matrix.Vec3{1.247, 0, 0}, renderer.SpriteRendererEntityData{Texture: assets.TextureSquare, LayerName: "HUD", SortingLayer: 4, CameraRelative: true, PixelSnap: true, Size: matrix.Vec2{.5, .5}, Tint: matrix.ColorGreen(), Opacity: 1})
	checkPick := func(want *editor_stage_manager.StageEntity) {
		_, id, err := readVisiblePickingIDs(host, mat)
		if err != nil || id != want.PickID {
			panic(fmt.Sprintf("pick %d, expected %s (%d): %v", id, want.Name(), want.PickID, err))
		}
	}
	// The two source texels alternate red and blue, and repeat every two
	// world units. Check the first three stripes at the top of the picture.
	stripes := func(width int) bool {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		var red [3]bool
		for i := range red {
			c := img.RGBAAt(w*(2*i+1)/(2*width), h/9)
			if matrix.Abs(matrix.Float(c.R)-matrix.Float(c.B)) < 75 {
				panic(fmt.Sprintf("missing repeat at %d, color %v", i, c))
			}
			red[i] = c.R > c.B
		}
		if red[0] == red[1] || red[1] == red[2] {
			panic(fmt.Sprintf("unexpected stripe pattern %v", red))
		}
		green := img.RGBAAt(w/2+w*5/(4*width), h/2)
		if green.G <= green.R || green.G <= green.B {
			panic(fmt.Sprintf("camera-relative sprite did not follow camera: %v", green))
		}
		return red[0]
	}
	var initial bool
	host.RunAfterFrames(10, func() {
		checkPick(bottom)
		initial = stripes(8)
		top.Transform.SetPosition(matrix.Vec3{0, -.2, 0})
	})
	host.RunAfterFrames(16, func() {
		checkPick(top)
		manager.SetEntityLocked(top, true)
	})
	host.RunAfterFrames(22, func() {
		checkPick(bottom)
		manager.SetEntityLocked(top, false)
		manager.IsolateSpriteLayer(&editor_stage_manager.SpriteLayer{Number: -1, Name: "Rear"})
	})
	host.RunAfterFrames(28, func() {
		checkPick(bg)
		if !top.IsIsolatedOut() || !top.IsActive() || bg.IsIsolatedOut() {
			panic("layer isolation changed activation")
		}
		manager.IsolateSpriteLayer(nil)
		cam.SetPositionAndLookAt(matrix.Vec3{2, 0, 5}, matrix.Vec3{2, 0, 0})
	})
	host.RunAfterFrames(34, func() {
		checkPick(bg)
		if initial == stripes(8) {
			panic("half-speed parallax did not move by one stripe")
		}
		if got := data_binding_renderer.SpritePivotMatrix(overlay, cam).ExtractPosition()[0]; !matrix.Approx(got, 3.25) || overlay.Transform.Position()[0] != 1.247 {
			panic(fmt.Sprintf("snap changed simulation or wrong display: %v", got))
		}
		cam.SetWidth(12)
		cam.SetHeight(3)
	})
	host.RunAfterFrames(40, func() {
		stripes(12)
		fmt.Println("sprite-sorting passed")
		os.Exit(0)
	})
}
