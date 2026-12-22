//go:build editor

package integration_testing

import (
	"fmt"
	"os"
	"time"

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type gameDisplayAssets struct {
	editor_embedded_content.EditorContent
}

func (a *gameDisplayAssets) Exists(key string) bool {
	return key == display.AssetKey || a.EditorContent.Exists(key)
}

func (a *gameDisplayAssets) Read(key string) ([]byte, error) {
	if key == display.AssetKey {
		return []byte(`{"Aspect":"4:3","Locked":true,"Startup":"640x480","Resolutions":"320x240,640x480"}`), nil
	}
	return a.EditorContent.Read(key)
}

func init() { tests["game-display"] = testGameDisplay }

func testGameDisplay(host *engine.Host) {
	time.AfterFunc(40*time.Second, func() { fmt.Println("no display frame"); os.Exit(1) })
	w := host.Window
	if w.Width() != 640 || w.Height() != 480 {
		panic(fmt.Sprintf("unexpected startup %dx%d", w.Width(), w.Height()))
	}
	view, _ := host.RenderViews.Default()
	view.SetTemporalAA(false)
	view.SetSkyEnvironment(rendering.SkyEnvironment{Zenith: matrix.Vec3One(), Horizon: matrix.Vec3One(), Ground: matrix.Vec3One(), Exposure: .5})
	createRedSphere(host)
	man := new(ui.Manager)
	man.Init(host)
	tex, err := host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		panic(err)
	}
	panel := man.Add().ToPanel()
	panel.Init(tex, ui.ElementTypePanel)
	panel.DontFitContent()
	panel.SetColor(matrix.NewColor(0, 1, 0, 1))
	layout := panel.Base().Layout()
	layout.SetPositioning(ui.PositioningAbsolute)
	layout.SetOffset(20, 20)
	layout.Scale(48, 48)
	layout.SetZ(1)
	ortho := false
	retries := 0
	host.RunAfterFrames(6, func() {
		w.SetFullscreen()
		if err := w.ApplyResolution(display.Size{Width: 320, Height: 240}); err != nil {
			panic(err)
		}
		var check func(*rendering.GPUDevice, engine.RenderFrame)
		check = func(device *rendering.GPUDevice, frame engine.RenderFrame) {
			a, b := device.SceneRasterSize(view)
			retries++
			if retries > 60 {
				panic(fmt.Sprintf("no matching fullscreen frame, raster %dx%d", a, b))
			}
			if a != 320 || b != 240 || retries < 4 {
				host.RunAfterRender(check)
				return
			}
			host.RunOnMainThread(func() {
				img, err := captureScreenshotImage(host)
				if err != nil {
					panic(err)
				}
				area := w.GameBounds()
				fmt.Printf("display output %v game %v scene %v\n", img.Rect, area, w.SceneResolution())
				if img.Rect.Dx() != w.Width() || img.Rect.Dy() != w.Height() || area.Empty() {
					panic("bad display size")
				}
				fmt.Println("center", img.RGBAAt(img.Rect.Dx()/2, img.Rect.Dy()/2), "side", img.RGBAAt(1, 1))
				for _, p := range [][2]int{{area.Min.X + 5, area.Min.Y + 5}, {area.Max.X - 6, area.Max.Y - 6}, {1, 1}} {
					c := img.RGBAAt(p[0], p[1])
					_, inside := w.GamePoint(p[0], p[1])
					fmt.Println("display probe", p, c, inside)
					if inside != (max(c.R, c.G, c.B) > 15) {
						panic("screenshot and game area disagree")
					}
				}
				hud := img.RGBAAt(area.Min.X+44, area.Min.Y+44)
				fmt.Println("hud", hud, "orthographic", ortho, "raster", a, b)
				if hud.G < 120 || hud.R > 64 || hud.B > 64 {
					panic("HUD misplaced")
				}
				if !ortho {
					ortho = true
					host.Cameras.Primary.Camera = cameras.NewStandardCameraOrthographic(8, 6, float32(area.Dx()), float32(area.Dy()), matrix.Vec3{0, 0, 5})
					host.RunAfterFrames(6, func() { host.RunAfterRender(check) })
					return
				}
				w.SetWindowed(640, 480)
				host.RunAfterFrames(12, func() {
					if w.SceneResolution() != (display.Size{Width: 640, Height: 480}) {
						panic("failed window restore")
					}
					fmt.Println("game-display passed")
					os.Exit(0)
				})
			})
		}
		host.RunAfterRender(check)
	})
}
