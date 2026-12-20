package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
)

func init() {
	tests["sprite-modes"] = testSpriteModes
}

// A legacy transparent blue sprite sits behind a red Stage sprite. Check the
// same pixel after each change, including the old default with no mode set.
func testSpriteModes(host *engine.Host) {
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	back := host.NewEntity()
	back.Transform.SetPosition(matrix.Vec3{0, 0, -1})
	cfg := engine_entity_data_sprite.SpriteEntityData{
		TextureId: assets.TextureSquare, Width: 3, Height: 3, Color: matrix.ColorBlue(),
	}
	cfg.Init(back, host)
	front := host.NewEntity()
	cases := []struct {
		mode      sprite.RenderMode
		alpha     matrix.Float
		red, blue bool
	}{
		{"", 1, true, false},
		{sprite.Opaque, 0, true, false},
		{sprite.AlphaCutout, .45, false, true},
		{sprite.AlphaCutout, .55, true, false},
		{sprite.Transparent, .5, true, true},
		{sprite.Transparent, 1, true, false},
	}
	var next func()
	next = func() {
		if len(cases) == 0 {
			os.Exit(0)
		}
		c := cases[0]
		cases = cases[1:]
		cfg.RenderMode = string(c.mode)
		cfg.Color = matrix.Color{1, 0, 0, c.alpha}
		ctrl := engine_entity_data_sprite.NewSpriteController(front, host, cfg)
		host.RunAfterFrames(8, func() {
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			p := img.RGBAAt(img.Rect.Dx()/2, img.Rect.Dy()/2)
			fmt.Printf("sprite %q alpha=%.2f pixel=%v\n", c.mode, c.alpha, p)
			if (p.R > 60) != c.red || (p.B > 60) != c.blue || p.G > 30 {
				panic("unexpected sprite coverage")
			}
			ctrl.Destroy(host)
			next()
		})
	}
	next()
}
