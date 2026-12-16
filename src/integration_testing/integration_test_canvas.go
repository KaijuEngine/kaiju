package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

func init() {
	tests["runtime-drawing"] = integrationTestRuntimeDrawing
}

func integrationTestRuntimeDrawing(h *engine.Host) {
	cam := h.PrimaryCamera()
	cam.SetPositionAndLookAt(matrix.Vec3{0, 5, 4}, matrix.Vec3Zero())
	world := h.WorldDraw(0).Persistent()
	world.Disc(matrix.Vec2{}, .7, matrix.ColorRed())
	world.Ring(matrix.Vec2{}, 1, .08, matrix.ColorWhite())
	world.Billboard(matrix.Vec2{-2, 0}, matrix.Vec2{.5, .5}, matrix.ColorWhite())
	world.Text(matrix.Vec2{2, 0}, "World", 24, matrix.ColorWhite())
	screen := h.ScreenDraw()
	active := true
	h.Updater.AddUpdate(func(dt float64) {
		if active {
			screen.Disc(matrix.Vec2{76, 76}, 32, matrix.Color{0, 1, 0, 1})
			screen.Text(matrix.Vec2{76, 131}, "Screen", 20, matrix.ColorWhite())
		}
	})
	var sample func(bool)
	sample = func(visible bool) {
		img, err := captureScreenshotImage(h)
		if err != nil {
			panic(err)
		}
		w, ht := img.Bounds().Dx(), img.Bounds().Dy()
		if visible {
			if err := writeScreenshotImage(img, "runtime_draw.png"); err != nil {
				panic(err)
			}
		}
		a := img.RGBAAt(w/2, ht/2)
		b := img.RGBAAt(76*w/h.Window.Width(), 76*ht/h.Window.Height())
		if (int(a.R) > int(a.G)+70) != visible || (int(b.G) > int(b.R)+70) != visible {
			panic(fmt.Sprintf("runtime drawing visibility %v, world %v screen %v", visible, a, b))
		}
		if !visible {
			os.Exit(0)
		}
		active = false
		world.Clear()
		h.RunAfterFrames(4, func() { sample(false) })
	}
	h.RunAfterFrames(8, func() { sample(true) })
}
