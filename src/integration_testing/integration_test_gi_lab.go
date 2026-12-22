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
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func init() {
	tests["gi-lab"] = func(host *engine.Host) { giLaboratory(host, false) }
	tests["gi-surface"] = func(host *engine.Host) { giLaboratory(host, true) }
}

func giLaboratory(host *engine.Host, surface bool) {
	win := host.Window
	win.SetTitle("Kaiju  /  GI Laboratory")
	var lab *gilab.Lab
	if surface {
		lab = gilab.NewSurfaceLab()
	} else {
		lab = gilab.New()
	}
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
	pauseAtLampMove := false
	previewTip := false
	var drag *windowing.CursorDrag
	var flying bool
	var lastMove time.Time
	host.Updater.AddUpdate(func(dt float64) {
		if width != win.Width() || height != win.Height() {
			fit()
		}
		redraw := lab.Tick(dt)
		if pauseAtLampMove && lab.StudyLampMoved() {
			lab.Step(0)
			pauseAtLampMove = false
		}
		x, y := -1, -1
		if scale > 0 {
			p := win.Mouse.ScreenPosition()
			x, y = int((float32(p.X())-left)/scale), int((float32(p.Y())-top)/scale)
		}
		overView := gilab.InViewport(x, y)
		if lab.Measuring() {
			overView = false
		}
		mouse, kb := &win.Mouse, &win.Keyboard
		if win.IsFocused() && overView && mouse.Pressed(hid.MouseButtonRight) {
			drag = win.BeginCursorDrag(hid.MouseButtonRight)
			flying = true
			mouse.ClearMotion()
		}
		if flying && (!win.IsFocused() || (!mouse.Held(hid.MouseButtonRight) && !mouse.Pressed(hid.MouseButtonRight)) || drag != nil && !drag.Active()) {
			drag.End()
			flying = false
		}
		var move matrix.Vec3
		var turn matrix.Vec2
		if flying {
			turn = mouse.Delta()
			if drag.Active() {
				turn = mouse.RelativeMotion()
			}
			turn = turn.Scale(.003)
			axis := func(positive, negative hid.KeyboardKey) matrix.Float {
				var v matrix.Float
				if kb.KeyHeld(positive) {
					v++
				}
				if kb.KeyHeld(negative) {
					v--
				}
				return v
			}
			move = matrix.Vec3{axis(hid.KeyboardKeyD, hid.KeyboardKeyA), axis(hid.KeyboardKeyE, hid.KeyboardKeyQ), axis(hid.KeyboardKeyW, hid.KeyboardKeyS)}
			speed := matrix.Float(3)
			if kb.HasShift() {
				speed *= 3
			} else if kb.HasCtrl() {
				speed *= .2
			}
			if move != (matrix.Vec3{}) {
				move = move.Normal().Scale(speed * matrix.Float(min(dt, .075)))
			}
		}
		if win.IsFocused() && (overView || flying) && mouse.ScrollY != 0 {
			move[2] += matrix.Float(max(-4, min(4, mouse.ScrollY))) * .25
		}
		if move != (matrix.Vec3{}) || turn != (matrix.Vec2{}) {
			lab.Fly(move, turn)
			lastMove = time.Now()
			redraw = true
		} else if time.Since(lastMove) > 120*time.Millisecond {
			redraw = lab.Settle() || redraw
		}
		pressed := !flying && win.Mouse.Pressed(hid.MouseButtonLeft)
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
			case hid.KeyboardKeyR:
				if !lab.Measuring() {
					lab.ResetCamera()
				}
				redraw = true
			case hid.KeyboardKeyF:
				if !lab.Measuring() {
					lab.Focus()
				}
				redraw = true
			case hid.KeyboardKeyS:
				if flying {
					continue
				}
				path := "gi-lab-" + time.Now().Format("20060102-150405.000") + ".png"
				if err := writeScreenshotImage(frame, path); err != nil {
					fmt.Println(err)
				} else {
					fmt.Println("GI lab saved", path)
				}
			case hid.KeyboardKeyEscape:
				if flying {
					drag.End()
					flying = false
				} else {
					host.Close()
				}
			}
		}
		if redraw {
			frame = lab.Draw()
		}
		if flying || !previewTip && (!win.IsFocused() || captureDir != "") {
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
		type shot struct {
			name string
			x, y int
		}
		route := []shot{
			{"lighting", 500, 80}, {"patches", 476, 285}, {"picked", 570, 80}, {"rays", 752, 80},
			{"connections", 1220, 30}, {"focus", 470, 280}, {"flight", 1140, 30}, {"reset", 650, 80}, {"ray", 1150, 399}, {"isolated", 1050, 258}, {"bounce2", 870, 80},
			{"chain", 1055, 545}, {"hop", 870, 80}, {"plain", 500, 80}, {"smooth", 1000, 399}, {"sum", 1050, 357},
			{"all", 317, 80}, {"wait", 317, 80}, {"reference", 400, 80}, {"error", 56, 80},
			{"restore", 850, 680}, {"guide-direct", 800, 680}, {"guide-first", 800, 680},
			{"guide-all", 800, 680}, {"guide-grid", 800, 680}, {"guide-rays", 800, 680},
			{"guide-sample", 800, 680}, {"guide-links", 800, 680}, {"guide-path", 800, 680},
			{"guide-layer", 800, 680}, {"guide-blocked", 800, 680}, {"guide-fixed", 390, 30},
			{"cornell", 493, 30}, {"flashlight", 600, 30},
			{"emitter", 765, 30}, {"sun", 900, 30}, {"figure", 1030, 30}, {"thin", 385, 620}, {"leak", 1180, 30}, {"left", 752, 80}, {"tooltip", 0, 0},
		}
		if surface {
			route = []shot{
				{"live", 990, 550}, {"paused", 870, 80}, {"first", 1040, 550},
				{"second", 650, 80}, {"raw", 650, 80}, {"filtered", 560, 80},
				{"rays", 745, 80}, {"residency", 745, 80}, {"lighting", 990, 550},
				{"running", 395, 620}, {"sweep", 395, 620}, {"stopped", 286, 620},
				{"closed", 192, 620}, {"open", 400, 80},
				{"wait", 400, 80}, {"error", 60, 80}, {"restored", 60, 30},
				{"graph", 152, 30}, {"cache", 840, 680}, {"measure", 188, 82},
				{"uncertainty", 302, 82}, {"usefulness", 434, 82}, {"donors", 241, 30},
				{"settle", 0, 0}, {"response", 668, 80}, {"settle", 0, 0}, {"adaptive-response", 321, 30},
				{"settle", 0, 0}, {"replay", 388, 30}, {"settle", 0, 0}, {"scaling", 555, 80},
				{"budget", 143, 30}, {"settle", 0, 0}, {"adaptive-convergence", 782, 80},
				{"settle", 0, 0}, {"spatial-convergence", 489, 80}, {"spatial-rate", 321, 30},
				{"settle", 0, 0}, {"spatial-replay", 236, 80}, {"spatial-reuse", 862, 80},
				{"move", 0, 0}, {"predictive-reuse", 65, 80}, {"predictive-replay", 1045, 129},
				{"settle", 0, 0}, {"predictive-complete", 236, 80}, {"predictive-rays", 930, 80},
				{"move", 0, 0}, {"selective-reuse", 65, 80}, {"selective-replay", 1045, 129},
				{"settle", 0, 0}, {"selective-complete", 365, 80}, {"selective-lamp", 1000, 80},
				{"move", 0, 0}, {"direct-map", 65, 80}, {"direct-replay", 1045, 129},
				{"settle", 0, 0}, {"direct-complete", 1080, 80}, {"settle", 0, 0},
				{"pipeline-replay", 1010, 177}, {"pipeline-profile", 1145, 80}, {"settle", 0, 0},
				{"hold-profile", 489, 80}, {"hold-rate", 1210, 80}, {"move", 0, 0},
				{"events-jump", 1045, 129}, {"settle", 0, 0}, {"events-replay", 1010, 177}, {"events-profile", 550, 30}, {"settle", 0, 0},
				{"uniform-profile", 615, 30}, {"settle", 0, 0}, {"ranked-profile", 673, 30},
				{"settle", 0, 0}, {"speed-profile", 736, 30}, {"settle", 0, 0}, {"temporal-profile", 817, 30},
				{"settle", 0, 0}, {"confidence-profile", 900, 30}, {"settle", 0, 0}, {"localized-profile", 970, 30},
				{"settle", 0, 0}, {"guided-profile", 1032, 30}, {"settle", 0, 0}, {"visibility-profile", 1105, 30},
				{"settle", 0, 0}, {"correction-profile", 1148, 30}, {"settle", 0, 0}, {"recovery-profile", 1220, 30},
				{"settle", 0, 0}, {"simplified-profile", 60, 30},
				{"back", 680, 680}, {"adaptive-live", 556, 680}, {"spatial-live", 430, 680},
				{"predictive-live", 396, 620}, {"predictive-sweep", 305, 680}, {"selective-sweep", 245, 680},
				{"direct-sweep", 170, 680}, {"pipeline-sweep", 130, 680}, {"hold-sweep", 65, 680},
				{"events-sweep", 807, 80}, {"events-rate", 1020, 680}, {"uniform-rate", 1078, 680}, {"ranked-rate", 807, 80}, {"ranked-sweep", 994, 648},
				{"speed-sweep", 1078, 648}, {"temporal-sweep", 807, 80}, {"temporal-rate", 1181, 648},
				{"confidence-rate", 502, 30}, {"confidence-flashlight", 337, 620},
				{"confidence-shutter-rate", 807, 80}, {"confidence-sweep", 1181, 680},
				{"localized-sweep", 807, 80}, {"localized-shutter-rate", 266, 30},
				{"localized-rooms", 337, 620}, {"localized-rooms-rate", 807, 80}, {"localized-rooms-sweep", 998, 509},
				{"guided-rooms-sweep", 807, 80}, {"guided-rooms-rate", 502, 30},
				{"guided-flashlight", 337, 620}, {"guided-shutter-rate", 807, 80}, {"guided-sweep", 1085, 509},
				{"visibility-sweep", 807, 80}, {"visibility-shutter-rate", 266, 30},
				{"visibility-rooms", 337, 620}, {"visibility-rooms-rate", 807, 80}, {"visibility-rooms-sweep", 1184, 509},
				{"correction-rooms-sweep", 807, 80}, {"correction-rooms-rate", 502, 30},
				{"correction-flashlight", 337, 620}, {"correction-shutter-rate", 807, 80}, {"correction-sweep", 337, 620},
				// Remove the screen first so stopping the lamp is the only change.
				// Freeze the live cache before switching off Sweep, then single-step.
				{"lamp-only", 1098, 541}, {"recovery-sweep", 990, 541}, {"lamp-paused", 396, 620},
				{"recovery-stop", 1040, 541}, {"recovery-first", 807, 80},
				{"recovery-first-rate", 1040, 541}, {"recovery-second-rate", 1200, 541},
				{"simplified-ready", 337, 620}, {"simplified-shutter-rate", 807, 80},
				{"simplified-shutter", 337, 620}, {"simplified-sweep", 990, 541},
				{"simplified-paused", 396, 620}, {"simplified-stop", 1040, 541},
				{"simplified-first", 807, 80}, {"simplified-first-rate", 1040, 541},
				{"simplified-second-rate", 0, 0},
			}
		}
		deadline := time.Now().Add(5 * time.Minute)
		var capture func(int)
		capture = func(i int) {
			step := route[i]
			if step.name == "wait" || step.name == "settle" || step.name == "move" {
				if time.Now().After(deadline) {
					panic("GI capture timed out waiting for " + step.name)
				}
				if step.name == "wait" && lab.ReferenceReady() || step.name == "settle" && lab.StudyComplete() || step.name == "move" && lab.StudyLampMoved() {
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
			pauseAtLampMove = route[i+1].name == "move"
			win.Mouse.SetPosition(left+float32(step.x)*scale, top+float32(step.y)*scale, float32(width), float32(height))
			if step.name == "focus" {
				win.Mouse.SetDown(hid.MouseButtonRight)
				host.RunAfterFrames(1, func() {
					win.Mouse.SetMoveDelta(160, -60)
					win.Keyboard.SetKeyDown(hid.KeyboardKeyD)
				})
				host.RunAfterFrames(7, func() {
					win.Keyboard.SetKeyUp(hid.KeyboardKeyD)
					win.Mouse.SetUp(hid.MouseButtonRight)
					host.RunAfterTime(450*time.Millisecond, func() {
						if win.IsCursorLocked() {
							panic("GI lab flight did not release cursor")
						}
						capture(i + 1)
					})
				})
				return
			}
			if route[i+1].name == "tooltip" {
				previewTip = true
				host.RunAfterTime(600*time.Millisecond, func() { capture(i + 1) })
				return
			}
			win.Mouse.SetDown(hid.MouseButtonLeft)
			host.RunAfterFrames(1, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
			switch route[i+1].name {
			case "events-sweep", "uniform-rate", "ranked-rate", "speed-sweep", "temporal-sweep", "confidence-rate", "confidence-shutter-rate",
				"localized-sweep", "localized-rooms-rate", "guided-rooms-sweep", "guided-shutter-rate",
				"visibility-sweep", "visibility-rooms-rate", "correction-rooms-sweep", "correction-shutter-rate", "recovery-sweep",
				"simplified-shutter-rate", "simplified-sweep":
				// Let the event graph subscribe to a full window of paths.
				host.RunAfterFrames(48, func() { capture(i + 1) })
				return
			}
			host.RunAfterFrames(6, func() { capture(i + 1) })
		}
		host.RunAfterFrames(10, func() { capture(0) })
	}
}
