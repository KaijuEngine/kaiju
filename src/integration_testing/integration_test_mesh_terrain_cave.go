//go:build debug && editor

package integration_testing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
)

func init() { tests["mesh-terrain-cave"] = integrationMeshTerrainCave }

// Capture the same view through the tunnel twice so the refined portal edges
// can be compared directly with their shaded result.
func integrationMeshTerrainCave(host *engine.Host) {
	root := automationEditorFixture()
	_, w, h, cleanup, err := editor.IntegrationMeshTerrain(host, root)
	if err != nil {
		panic(err)
	}
	script, err := os.ReadFile("docs/examples/automation/mesh_terrain_cave.lua")
	if err != nil {
		panic(err)
	}
	req, err := json.Marshal(map[string]any{"script": string(script), "params": map[string]string{"step": "apply"}})
	if err != nil {
		panic(err)
	}
	host.RunAfterFrames(6, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if _, err := h(ctx, "execute", req); err != nil {
				panic(err)
			}
			// Apply frames the full terrain. Set the close view once the
			// viewport has processed that request on the editor thread.
			onFrame := func(fn func()) {
				done := make(chan struct{})
				host.RunAfterFrames(3, func() {
					fn()
					close(done)
				})
				select {
				case <-done:
				case <-ctx.Done():
					panic(ctx.Err())
				}
			}
			onFrame(func() {
				camera := w.PreviewRenderView().Camera().(*cameras.TurntableCamera)
				camera.SetYawPitchZoom(7, -7, 14)
				camera.SetLookAt(matrix.Vec3{0, 3, 0})
			})
			shaded := captureTerrainPreview(ctx, h, "Shaded", "integration_test_mesh_terrain_cave.png")
			onFrame(func() {
				button, ok := w.Doc.GetElementById("display")
				if !ok {
					panic("missing terrain display picker")
				}
				for range 3 {
					button.UI.ExecuteEvent(ui.EventTypeClick)
				}
			})
			wire := captureTerrainPreview(ctx, h, "Wireframe", "integration_test_mesh_terrain_cave_wire.png")
			if bytes.Equal(shaded, wire) {
				panic("wireframe capture still shows the shaded cave")
			}
			host.RunOnMainThread(func() {
				cleanup()
				os.RemoveAll(root)
				fmt.Println("mesh-terrain-cave passed")
				os.Exit(0)
			})
		}()
	})
}
