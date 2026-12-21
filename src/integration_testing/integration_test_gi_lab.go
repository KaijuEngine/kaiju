package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/integration_testing/gilab"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["gi-lab"] = giLaboratory }

func giLaboratory(host *engine.Host) {
	win := host.Window
	win.SetTitle("Kaiju  /  GI Laboratory")
	lab := gilab.New()
	host.OnClose.Add(lab.Close)
	frame := lab.Draw()
	tex, err := host.TextureCache().InsertRawTexture("gi-lab.raw", frame.Pix, gilab.Width, gilab.Height, textures.TextureFilterLinear)
	if err != nil {
		panic(err)
	}
	var manager ui.Manager
	manager.Init(host)
	screen := manager.Add().ToImage()
	screen.Init(tex)
	layout := screen.Base().Layout()
	layout.SetPositioning(ui.PositioningAbsolute)
	var width, height int
	var scale, left, top float32
	fit := func() {
		width, height = win.Width(), win.Height()
		scale = min(float32(width)/gilab.Width, float32(height)/gilab.Height)
		left, top = (float32(width)-gilab.Width*scale)/2, (float32(height)-gilab.Height*scale)/2
		layout.SetOffset(left, top)
		layout.Scale(gilab.Width*scale, gilab.Height*scale)
	}
	fit()
	captureDir := os.Getenv("KAIJU_GI_LAB_CAPTURE")
	previewTip := false
	host.Updater.AddUpdate(func(float64) {
		if width != win.Width() || height != win.Height() {
			fit()
		}
		redraw := lab.Poll()
		x, y := -1, -1
		if scale > 0 {
			p := win.Mouse.ScreenPosition()
			x, y = int((float32(p.X())-left)/scale), int((float32(p.Y())-top)/scale)
		}
		pressed := win.Mouse.Pressed(hid.MouseButtonLeft)
		if pressed {
			redraw = lab.Click(x, y) || redraw
		}
		for _, press := range win.Keyboard.KeyPresses() {
			switch press.Key {
			case hid.KeyboardKeyLeft:
				lab.Step(-1)
				redraw = true
			case hid.KeyboardKeyRight:
				lab.Step(1)
				redraw = true
			case hid.KeyboardKeyS:
				path := "gi-lab-" + time.Now().Format("20060102-150405.000") + ".png"
				if err := writeScreenshotImage(frame, path); err != nil {
					fmt.Println(err)
				} else {
					fmt.Println("GI lab saved", path)
				}
			case hid.KeyboardKeyEscape:
				host.Close()
			}
		}
		if redraw {
			frame = lab.Draw()
		}
		if !previewTip && (!win.IsFocused() || captureDir != "") {
			x, y = -1, -1
		}
		if !lab.Hover(x, y, pressed, time.Now()) && !redraw {
			return
		}
		data := lab.WithTooltip(frame).Pix
		host.RunOnRenderThread(func(dev *rendering.GPUDevice) {
			dev.TextureWritePixels(tex, []rendering.GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, gilab.Width, gilab.Height}, Pixels: data}})
		})
	})
	if dir := captureDir; dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			panic(err)
		}
		route := []struct {
			name string
			x, y int
		}{
			{"lighting", 500, 80}, {"patches", 476, 285}, {"picked", 570, 80}, {"rays", 752, 80},
			{"connections", 650, 80}, {"ray", 1150, 399}, {"isolated", 1050, 258}, {"bounce2", 870, 80},
			{"chain", 870, 80}, {"plain", 500, 80}, {"smooth", 1000, 399}, {"sum", 1050, 357},
			{"all", 317, 80}, {"wait", 317, 80}, {"reference", 400, 80}, {"error", 56, 80},
			{"restore", 390, 30}, {"cornell", 493, 30}, {"flashlight", 600, 30},
			{"emitter", 765, 30}, {"sun", 900, 30}, {"figure", 1030, 30}, {"thin", 385, 620}, {"leak", 1180, 30}, {"left", 752, 80}, {"tooltip", 0, 0},
		}
		deadline := time.Now().Add(5 * time.Minute)
		var capture func(int)
		capture = func(i int) {
			step := route[i]
			if step.name == "wait" {
				if time.Now().After(deadline) {
					panic("GI reference timed out")
				}
				if lab.ReferenceReady() {
					i++
				}
				host.RunAfterFrames(6, func() { capture(i) })
				return
			}
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if err = writeScreenshotImage(img, filepath.Join(dir, step.name+".png")); err != nil {
				panic(err)
			}
			if i+1 == len(route) {
				os.Exit(0)
			}
			win.Mouse.SetPosition(left+float32(step.x)*scale, top+float32(step.y)*scale, float32(width), float32(height))
			if route[i+1].name == "tooltip" {
				previewTip = true
				host.RunAfterTime(600*time.Millisecond, func() { capture(i + 1) })
				return
			}
			win.Mouse.SetDown(hid.MouseButtonLeft)
			host.RunAfterFrames(1, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
			host.RunAfterFrames(6, func() { capture(i + 1) })
		}
		host.RunAfterFrames(10, func() { capture(0) })
	}
}
