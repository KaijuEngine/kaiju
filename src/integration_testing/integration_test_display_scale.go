//go:build editor

package integration_testing

import (
	"fmt"
	"os"
	"runtime"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

func init() { tests["display-scale"] = testDisplayScale }

// Run on a display large enough for the scaled 1280x720 client. The live
// variant is driven by the isolated X11 settings manager in the window tests.
func testDisplayScale(host *engine.Host) {
	win := host.Window
	// Keep real cursor messages from replacing the test's client coordinates.
	win.EnableScriptedInput()
	man := new(ui.Manager)
	man.Init(host)
	doc := markup.DocumentFromHTMLString(man, `<!doctype html><html><head><style>
    body { margin:0; background-color:#202228 }
    #panel {position:absolute; left:40px; top:40px; width:400px; height:200px; background-color:#303540}
    #action {position:absolute; top:20px; left:20px; width:calc(50% - 20px); height:60px;
        font-size:18px; color:white; background-color:#881e1e}
    #track {position:absolute; top:120px; left:20px; width:50%; height:20px; background-color:#88bbdd}
    </style></head><body><div id="panel"><div id="action">Display scale</div><div id="track"></div></div></body></html>`, "", nil, nil, nil)
	panel, _ := doc.GetElementById("panel")
	action, _ := doc.GetElementById("action")
	track, _ := doc.GetElementById("track")
	defaultLabel := man.Add().ToLabel()
	defaultLabel.Init("")
	fixed := man.Add().ToLabel()
	fixed.Init("")
	fixed.SetFontSize(14)
	var clicks, enters, drags, scrolls int
	action.UI.AddEvent(ui.EventTypeEnter, func() { enters++ })
	action.UI.AddEvent(ui.EventTypeClick, func() { clicks++ })
	action.UI.AddEvent(ui.EventTypeScroll, func() { scrolls++ })
	action.UI.AddEvent(ui.EventTypeDragStart, func() { drags++ })
	live := os.Getenv("KAIJU_TEST_LIVE_SCALE") == "1"
	step := 0
	run := func() {
		scale := win.UIScale()
		if live && scale != []float32{1, 1.75, 1}[step] {
			panic(fmt.Sprintf("unexpected scale %g at step %d", scale, step))
		}
		wantW, wantH := engine.DefaultWindowWidth, engine.DefaultWindowHeight
		if runtime.GOOS == "linux" || runtime.GOOS == "windows" {
			wantW = int(matrix.Round(float32(wantW) * scale))
			wantH = int(matrix.Round(float32(wantH) * scale))
		}
		if win.Width() != wantW || win.Height() != wantH {
			panic(fmt.Sprintf("window %dx%d want %dx%d", win.Width(), win.Height(), wantW, wantH))
		}
		for _, vp := range []matrix.Vec4{host.Cameras.Primary.Camera.Viewport(), host.Cameras.UI.Camera.Viewport()} {
			if vp[2] != matrix.Float(wantW) || vp[3] != matrix.Float(wantH) {
				panic(fmt.Sprintf("camera %v", vp))
			}
		}
		check := func(name string, got, want float32) {
			if matrix.Abs(got-want) > 0.6 {
				panic(fmt.Sprintf("%s at scale %g got %g want %g", name, scale, got, want))
			}
		}
		check("panel", float32(panel.UI.Layout().PixelSize().X()), 400*scale)
		check("percentage", float32(track.UI.Layout().PixelSize().X()), 200*scale)
		check("calc", float32(action.UI.Layout().PixelSize().X()), 180*scale)
		check("font", action.CSSFontSize(), 18*scale)
		check("default font", defaultLabel.FontSize(), 14*scale)
		check("explicit font", fixed.FontSize(), 14)
		move := func(x, y float32) {
			win.Mouse.SetPosition(x*scale, y*scale, float32(win.Width()), float32(win.Height()))
		}
		clicks, enters, drags, scrolls = 0, 0, 0, 0
		move(10, 10)
		host.RunAfterFrames(2, func() { move(200, 90) })
		host.RunAfterFrames(4, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(6, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
		host.RunAfterFrames(8, func() { win.Mouse.SetScroll(0, -1) })
		host.RunAfterFrames(10, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(12, func() { move(320, 100) })
		host.RunAfterFrames(14, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
		host.RunAfterFrames(18, func() {
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if err = writeScreenshotImage(img, fmt.Sprintf("integration_test_display_scale_%g_%d.png", scale, step)); err != nil {
				panic(err)
			}
			if img.Bounds().Dx() != wantW || img.Bounds().Dy() != wantH {
				panic("unexpected framebuffer dimensions")
			}
			// Check rendered ink too. Cached glyphs can be stale even when
			// computed CSS metrics already report the new font size.
			// Use the green-channel midpoint between #881e1e and white.
			// Requiring near-white pixels misses antialiased end glyphs on Mesa 23.
			const inkThreshold = (0x1e + 0xff) / 2
			left, right := img.Bounds().Dx(), 0
			for y := int(60 * scale); y < int(120*scale); y++ {
				for x := int(60 * scale); x < int(240*scale); x++ {
					if img.RGBAAt(x, y).G > inkThreshold {
						left = min(left, x)
						right = max(right, x)
					}
				}
			}
			if width := float32(right-left+1) / scale; width < 95 || width > 115 {
				panic(fmt.Sprintf("rendered caption width %g CSS pixels at scale %g, want 95–115", width, scale))
			}
			if enters < 1 || clicks != 1 || drags < 1 || scrolls < 1 {
				panic(fmt.Sprintf("input enter=%d clicks=%d drags=%d scrolls=%d", enters, clicks, drags, scrolls))
			}
			runtime.KeepAlive(doc)
			runtime.KeepAlive(man)
			if !live || step == 2 {
				os.Exit(0)
			}
			step++
			fmt.Println("KAIJU_SCALE_READY", step)
		})
	}
	if live {
		// Update ticks continue while the swapchain rebuild is deferred. Wait
		// for presentation at the new size before exercising input and paint.
		win.OnDisplayScaleChanged.Add(func() {
			want := win.ScalePixels(engine.DefaultWindowWidth)
			var presented func(*rendering.GPUDevice, engine.RenderFrame)
			presented = func(device *rendering.GPUDevice, _ engine.RenderFrame) {
				if float32(device.LogicalDevice.SwapChain.Extent.Width()) != want {
					host.RunAfterRender(presented)
					return
				}
				host.RunAfterFrames(3, run)
			}
			host.RunAfterRender(presented)
		})
	}
	// The compositor can report a fractional scale after the first buffer.
	// Updates continue during the resize delay, before another swap succeeds.
	host.RunAfterFrames(12, func() {
		host.RunAfterRender(func(*rendering.GPUDevice, engine.RenderFrame) {
			host.RunAfterFrames(3, run)
		})
	})
}
