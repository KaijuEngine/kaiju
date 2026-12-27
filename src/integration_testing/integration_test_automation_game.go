//go:build debug && editor

package integration_testing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"runtime"
	"time"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/aidriver"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() {
	tests["automation-game"] = integrationAutomationGame
}

func integrationAutomationGame(host *engine.Host) {
	input, err := hid.NewActionMap(hid.ActionConfig{
		{Name: "zoom", Bindings: []hid.Binding{{Gesture: "pinch", Scale: 2}}},
		{Name: "lift", Bindings: []hid.Binding{{Key: "W"}}},
		{Name: "jump", Bindings: []hid.Binding{{Key: "Space"}, {Button: "bottom"}}},
		{Name: "move", Bindings: []hid.Binding{{Axis: "left_x", Deadzone: .2}}},
	})
	if err != nil {
		panic(err)
	}
	host.Input = input
	var hud ui.Manager
	if build.Ai_driver {
		hud.Init(host)
		createRenderViewModeLabel(&hud, "Score", 24, 24)
	}
	sphere := createRedSphere(host)
	sphere.SetName("Player")
	host.SetEntityId(sphere, "player-1")
	sphere.Transform.SetPosition(matrix.Vec3{0, 0.5, 0})
	host.Updater.AddUpdate(func(float64) {
		if host.Input.Pressed("zoom") {
			if matrix.Abs(host.Window.Touchpad.Pinch()-1.1) > .0001 || matrix.Abs(host.Input.Value("zoom")-.275007) > .0001 {
				panic("pinch and action samples disagree")
			}
		}
		if host.Input.Held("lift") || host.Input.Held("move") {
			pos := sphere.Transform.Position()
			pos[0] += host.Input.Value("move") * .125
			pos[1] += host.Input.Value("lift") * .125
			sphere.Transform.SetPosition(pos)
		}
	})
	h := aidriver.NewSession(host).Handler()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		script := `
			local matches=kaiju.components.list{query="CameraEntityData"}
			assert(#matches==1 and kaiju.components.describe{id=matches[1].id}.name=="CameraEntityData")
			local g=kaiju.game
			local before=g.pause()
			assert(before.paused)
			assert(#g.list({query="player"})==1)
			local tape=g.record(function()
				g.hold("W",2)
				g.step(3)
			end)
			assert(g.find("Player").position.y==0.75)
			assert(g.replay(tape)==2)
			assert(g.find("player-1").position.y==1)
			local s=g.state().simulation
			assert(s.paused and s.frame-before.frame==12)
			g.press("Space")
			local tap=g.actions()
			assert(tap.configured and tap.frame==s.frame+1)
			assert(tap.actions.jump.pressed and tap.actions.jump.released and not tap.actions.jump.held)
			g.step(1)
			assert(not g.actions().actions.jump.pressed)
			g.input{actions={{type="gamepad_axis",axis="left_x",device=0,value=.6}}}
			assert(math.abs(g.find("Player").position.x-.0625)<.001)
			assert(g.actions().actions.move.released)
			g.input{actions={{type="gamepad_press",button="bottom",device=0}}}
			assert(g.actions().actions.jump.released)
			g.input{actions={{type="gesture",gesture="pinch",value=1.1,phase="begin",sequence=1}}}
 assert(g.actions().actions.zoom.pressed)
 g.input{actions={{type="gesture",gesture="pinch",value=1,phase="cancel",sequence=1}}}
 assert(g.actions().actions.zoom.released)
 local inspected=g.inspect_entity{name="Player"}
			assert(inspected.id=="player-1" and inspected.activeDrawings>=1)
			g.assert_entity{id="player-1",active=true,rendered=true}
			local pixels=g.assert_visible{name="Player",minimumPixels=100}
			assert(pixels.changedPixels>=100)
			local view=g.state()
			local opts={name="sphere",sizes={{width=800,height=600},{width=960,height=540}},entities={"Player"}}
			if kaiju.supports("game.hud") then opts.hud={margin=2} end
			local sweep=g.check_resolutions(opts)
			assert(sweep.passed and #sweep.cases==2)
			if opts.hud then assert(sweep.cases[2].hud.checked==1) end
			assert(sweep.cases[1].state.tick==sweep.cases[2].state.tick)
			assert(sweep.cases[1].state.width~=sweep.cases[2].state.width)
			local after=g.state()
			assert(after.window.width==view.window.width and after.window.height==view.window.height)
			assert(after.simulation.frame==view.simulation.frame)
			local ok=pcall(g.check_resolutions,{name="bad",sizes={{width=800,height=600}},entities={"missing"}})
			assert(not ok)
			local restored=g.state().window
			assert(restored.width==view.window.width and restored.height==view.window.height)
			local r=kaiju.render.regression{frames=4,settle=4,baseline={gpuP95MS=0}}
			assert(not r.passed and r.frames==4 and r.checks.gpuP95MS.delta>0)
			assert(not g.resume().paused)
			return s
		`
		args, _ := json.Marshal(map[string]string{"script": script})
		if _, err := h(ctx, "execute", args); err != nil {
			fmt.Fprintln(os.Stderr, "game automation:", err)
			os.Exit(1)
		}
		capture, err := h(ctx, "capture", json.RawMessage(`{"settle":2}`))
		runtime.KeepAlive(&hud)
		if err != nil {
			fmt.Fprintln(os.Stderr, "capture:", err)
			os.Exit(1)
		}
		img, err := png.Decode(bytes.NewReader(capture.PNG))
		if err != nil {
			fmt.Fprintln(os.Stderr, "PNG decode:", err)
			os.Exit(1)
		}
		// The red sphere starts above center and moves upward. Count red
		// pixels to detect both a vertical flip and swapped color channels.
		upper, lower := 0, 0
		for y := range img.Bounds().Dy() {
			for x := range img.Bounds().Dx() {
				r, g, b, _ := img.At(x, y).RGBA()
				if r > 0x8000 && r > g*2 && r > b*2 {
					if y < img.Bounds().Dy()/2 {
						upper++
					} else {
						lower++
					}
				}
			}
		}
		fmt.Printf("game capture %v, red pixels above/below center %d/%d\n", capture.Data, upper, lower)
		if upper < 100 || upper <= lower {
			os.Exit(1)
		}
		os.Exit(0)
	}()
}
