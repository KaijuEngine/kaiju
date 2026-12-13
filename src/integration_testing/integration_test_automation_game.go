//go:build debug && editor

package integration_testing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/aidriver"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() {
	tests["automation-game"] = integrationAutomationGame
}

func integrationAutomationGame(host *engine.Host) {
	sphere := createRedSphere(host)
	sphere.SetName("Player")
	host.SetEntityId(sphere, "player-1")
	sphere.Transform.SetPosition(matrix.Vec3{0, 0.5, 0})
	host.Updater.AddUpdate(func(float64) {
		if host.Window.Keyboard.KeyHeld(hid.KeyboardKeyW) {
			pos := sphere.Transform.Position()
			pos[1] += 0.125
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
			assert(not g.resume().paused)
			return s
		`
		args, _ := json.Marshal(map[string]string{"script": script})
		if _, err := h(ctx, "execute", args); err != nil {
			fmt.Fprintln(os.Stderr, "game automation:", err)
			os.Exit(1)
		}
		capture, err := h(ctx, "capture", json.RawMessage(`{"settle":2}`))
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
