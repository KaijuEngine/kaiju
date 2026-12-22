//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
)

func init() { tests["camera-preview"] = integrationCameraPreview }

// Exercise the actual Stage renderer and read the inset independently of the UI.
func integrationCameraPreview(host *engine.Host) {
	root := automationEditorFixture()
	if err := os.WriteFile(filepath.Join(root, "database", "project.json"), []byte(`{"Name":"Fixture","Display":{"Aspect":"16:9"},"PreviewPresets":"Phone=9:20, Tablet=4:3"}`), 0644); err != nil {
		panic(err)
	}
	h, cleanup, err := editor.IntegrationAutomation(host, root)
	if err != nil {
		panic(err)
	}
	host.RunAfterFrames(6, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			run := func(script string) {
				req, _ := json.Marshal(session.Args{"script": script})
				if _, err := h(ctx, "execute", req); err != nil {
					panic(err)
				}
			}
			capture := func(source string, w, hgt int) []byte {
				res, err := h(ctx, "capture", json.RawMessage(`{"target":"camera_preview","settle":4}`))
				if err != nil {
					panic(err)
				}
				cfg, err := png.DecodeConfig(bytes.NewReader(res.PNG))
				if err != nil || cfg.Width != w || cfg.Height != hgt || res.Data.(session.Args)["source"] != source {
					panic(fmt.Sprintf("unexpected camera capture %v %v %v", cfg, res.Data, err))
				}
				return res.PNG
			}
			run(`kaiju.viewport.camera{preset="Phone"}`)
			capture("default", 576, 1280)
			run(`kaiju.viewport.camera{width=640,height=360}`)
			capture("default", 640, 360)
			run(`assert(kaiju.stage.current():summary().count==0)
				local c=kaiju.viewport.camera_status()
				assert(c.pinned and c.source=="default" and c.mainCount==0)`)
			run(`kaiju.stage.current():create("cube",{name="Target",position=vec3(0,0,-3)})`)
			a := capture("default", 640, 360)
			run(`kaiju.stage.current():create("camera",{name="Main",position=vec3(0,0,5),fields={IsMainCamera=true}})`)
			if bytes.Equal(a, capture("main", 640, 360)) {
				panic("main camera did not change the rendered image")
			}
			run(`kaiju.stage.current():get("Main"):delete()`)
			capture("default", 640, 360)
			run(`kaiju.history.undo()`)
			run(`kaiju.viewport.camera{width=640,height=480}`)
			capture("main", 640, 480)
			run(`kaiju.viewport.camera{}`)
			run(`assert(not kaiju.viewport.camera_status().pinned)`)
			host.RunOnMainThread(func() { cleanup(); os.RemoveAll(root); fmt.Println("camera-preview passed"); os.Exit(0) })
		}()
	})
}
