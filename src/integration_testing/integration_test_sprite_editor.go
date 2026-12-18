//go:build editor

package integration_testing

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"

	"kaijuengine.com/editor/editor_overlay/sprite_editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func init() {
	tests["sprite_editor"] = IntegrationTestSpriteEditor
}

func makeTestSpriteSheetPNG() ([]byte, *image.NRGBA) {
	img := image.NewNRGBA(image.Rect(0, 0, 192, 96))
	// Row 1: 4 distinct character frames (32x32 each, spaced out on transparent bg)
	frameColors := []color.NRGBA{
		{R: 235, G: 85, B: 95, A: 255},
		{R: 95, G: 210, B: 135, A: 255},
		{R: 85, G: 165, B: 245, A: 255},
		{R: 245, G: 195, B: 75, A: 255},
	}
	for i, c := range frameColors {
		ox := 8 + i*44
		oy := 8
		// Draw body + head silhouette with border highlight
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				if (x >= 4 && x < 28 && y >= 10 && y < 30) || (x >= 9 && x < 23 && y >= 2 && y < 12) {
					px := c
					if x == 4 || x == 27 || y == 29 || y == 2 {
						px = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
					}
					img.SetNRGBA(ox+x, oy+y, px)
				}
			}
		}
	}
	// Row 2: A classic nine-slice UI panel with distinct gold corners & dark blue center
	px0, py0, pw, ph := 8, 48, 40, 40
	for y := 0; y < ph; y++ {
		for x := 0; x < pw; x++ {
			inCornerX := x < 10 || x >= pw-10
			inCornerY := y < 10 || y >= ph-10
			var c color.NRGBA
			if x < 2 || y < 2 || x >= pw-2 || y >= ph-2 {
				c = color.NRGBA{R: 255, G: 215, B: 90, A: 255}
			} else if inCornerX && inCornerY {
				c = color.NRGBA{R: 210, G: 130, B: 45, A: 255}
			} else if inCornerX || inCornerY {
				c = color.NRGBA{R: 75, G: 110, B: 165, A: 255}
			} else {
				c = color.NRGBA{R: 28, G: 40, B: 62, A: 255}
			}
			img.SetNRGBA(px0+x, py0+y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes(), img
}

func makeTestNineSlicePanelPNG() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 48, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			inCornerX := x < 12 || x >= 36
			inCornerY := y < 12 || y >= 36
			var c color.NRGBA
			if x < 3 || y < 3 || x >= 45 || y >= 45 {
				c = color.NRGBA{R: 255, G: 215, B: 90, A: 255}
			} else if inCornerX && inCornerY {
				c = color.NRGBA{R: 215, G: 95, B: 65, A: 255}
			} else if inCornerX || inCornerY {
				c = color.NRGBA{R: 70, G: 130, B: 205, A: 255}
			} else {
				c = color.NRGBA{R: 30, G: 44, B: 68, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func IntegrationTestSpriteEditor(host *engine.Host) {
	sheetPNG, sheetImg := makeTestSpriteSheetPNG()
	panelPNG := makeTestNineSlicePanelPNG()

	detected := textures.DetectSprites(sheetImg, textures.DefaultDetectOptions())
	var frames []textures.SpriteAnimationFrame
	for i := 0; i < min(4, len(detected)); i++ {
		frames = append(frames, textures.SpriteAnimationFrame{SpriteKey: detected[i].Key, Hold: 1})
	}
	meta := &textures.TextureMeta{
		IsSprite:      true,
		PixelsPerUnit: 32,
		NineSlice:     &textures.NineSlice{Left: 12, Top: 12, Right: 12, Bottom: 12},
		Sprites:       detected,
		Animations: []textures.SpriteAnimation{
			{Name: "walk", FPS: 8, Loop: "loop", Frames: frames},
		},
	}

	// Render a 3D/2D nine-slice mesh in the background scene to also verify nine-slice geometry!
	panelTex, err := host.TextureCache().InsertRawTexture(textures.GenerateUniqueTextureKey, panelPNG, 0, 0, textures.TextureFilterNearest)
	if err != nil {
		panic(err)
	}
	host.RunOnRenderThread(func(device *rendering.GPUDevice) {
		panelTex.DelayedCreate(device)
	})
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	if err != nil {
		panic(err)
	}
	mat = mat.CreateInstance([]*rendering.Texture{panelTex})
	nsMesh := rendering.NewMeshNineSlice(host.MeshCache(), rendering.NineSliceMeshOptions{
		Width:         4.5,
		Height:        1.8,
		Pivot:         [2]float32{0.5, 0.5},
		TexWidth:      48,
		TexHeight:     48,
		Borders:       textures.NineSlice{Left: 12, Top: 12, Right: 12, Bottom: 12},
		PixelsPerUnit: 32,
	})
	host.PrimaryCamera().SetPositionAndLookAt(matrix.NewVec3(0, 0, 4), matrix.Vec3Zero())
	e := engine.NewEntity(host.WorkGroup())
	e.Transform.SetPosition(matrix.Vec3Zero())
	sd := shader_data_registry.Create(mat.Shader.DrawInstanceDataName()).(*shader_data_registry.ShaderDataUnlit)
	sd.Color = matrix.ColorWhite()
	sd.UVs = matrix.NewVec4(0, 0, 1, 1)
	host.Drawings.AddDrawing(rendering.Drawing{
		Material:   mat,
		Mesh:       nsMesh,
		ShaderData: sd,
		Transform:  &e.Transform,
		ViewCuller: &host.Cameras.Primary,
	})

	// Capture the 3D/2D nine-slice mesh first, then open the modal and capture all 3 tabs!
	host.RunAfterFrames(4, func() {
		takeScreenshotToFile(host, "integration_test_sprite_nineslice_mesh.png")
		ov, err := sprite_editor.Show(host, sprite_editor.Config{
			TextureName: "hero_sheet.png",
			TextureData: sheetPNG,
			Filter:      textures.TextureFilterNearest,
			InitialMeta: meta,
			InitialTab:  sprite_editor.TabNineSlice,
		})
		if err != nil {
			panic(err)
		}
		host.RunAfterFrames(6, func() {
			takeScreenshotToFile(host, "integration_test_sprite_modal_nineslice.png")
			ov.SetTab(sprite_editor.TabSprites)
			host.RunAfterFrames(4, func() {
				takeScreenshotToFile(host, "integration_test_sprite_modal_sprites.png")
				ov.SetTab(sprite_editor.TabAnimations)
				host.RunAfterFrames(4, func() {
					takeScreenshotToFile(host, "integration_test_sprite_modal_animations.png")
					ov.Close()
					os.Exit(0)
				})
			})
		})
	})
}
