//go:build debug && editor && ai_driver

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/aidriver"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["ui-game"] = integrationGameUI }

func integrationGameUI(host *engine.Host) {
	manager := new(ui.Manager)
	manager.Init(host)
	var calls atomic.Int32
	screen, err := kui.Load(manager, "integration_testing/html/route.kui", nil, map[string]func(*document.Element){
		"viewRoute": func(e *document.Element) {
			if e.Attribute("data-kui-path") == "root/route" {
				calls.Add(1)
			}
		},
	})
	if err != nil {
		panic(err)
	}
	script, err := os.ReadFile("docs/examples/automation/ui_game.lua")
	if err != nil {
		panic(err)
	}
	request, _ := json.Marshal(map[string]string{"script": string(script)})
	handler := aidriver.NewSession(host).Handler()
	host.RunAfterFrames(10, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if _, err := handler(ctx, "execute", request); err != nil {
				panic(err)
			}
			if calls.Load() != 1 {
				panic("UI action receipt did not match Go callback count")
			}
			host.RunOnMainThread(func() {
				screen.Destroy()
				fmt.Println("ui-game passed")
				os.Exit(0)
			})
		}()
	})
}
