//go:build debug && editor

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
)

func init() { tests["ui-studio"] = integrationUIStudio }

func integrationUIStudio(host *engine.Host) {
	root := automationEditorFixture()
	studio, handler, cleanup, err := editor.IntegrationUIStudio(host, root)
	if err != nil {
		panic(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	host.RunAfterFrames(6, func() {
		go func() {
			run := func(script string) error {
				raw, _ := json.Marshal(map[string]string{"script": script})
				_, err := handler(ctx, "execute", raw)
				return err
			}
			if err := run(`local u=kaiju.ui
                local a=u.current()
                assert(a.dirty)
                local b=u.patch{revision=a.revision,edits={
                    {op="text",key="caption",value="DEPARTURE"},
                    {op="css",selector=".caption",name="color",value="#ffdf8a"}}}
                u.preview{revision=b.revision}`); err != nil {
				panic(err)
			}
			if err := run(`local u=kaiju.ui
                assert(u.current().source:find("ARRIVAL"))
                local b=u.resume()
                u.apply{revision=b.revision}`); err != nil {
				panic(err)
			}
			if err := run(`local u=kaiju.ui
                local b=u.resume()
                u.apply{revision=b.revision}`); err == nil {
				panic("stale apply succeeded")
			}
			host.RunOnMainThread(func() {
				status, _ := studio.Doc.GetElementById("status")
				var wait func()
				wait = func() {
					message := status.InnerLabel().Text()
					if ctx.Err() != nil {
						panic("UI Studio timed out: " + message)
					}
					if !strings.HasPrefix(message, "Vulkan") {
						if !strings.Contains(message, "Rendering") {
							panic(message)
						}
						host.RunAfterFrames(2, wait)
						return
					}
					host.RunAfterFrames(6, func() {
						shot, err := captureScreenshotImage(host)
						if err != nil {
							panic(err)
						}
						view, _ := studio.Doc.GetElementById("frame")
						rect := elementBoundsRectangle(host, shot.Bounds(), view.UI)
						if rect.Dx() < 160 || rect.Dy() < 90 {
							panic(fmt.Sprintf("empty UI canvas %v", rect))
						}
						if err := writeScreenshotImage(shot, "integration_test.png"); err != nil {
							panic(err)
						}
						undo, ok := studio.Doc.GetElementById("undo")
						if !ok {
							panic("missing undo button")
						}
						undo.UI.ExecuteEvent(ui.EventTypeClick)
						snap, err := studio.StudioSnapshot()
						if err != nil || !strings.Contains(snap.Document.Source(), "ARRIVAL") || !strings.Contains(snap.Document.Source(), "#79e0cf") {
							panic("live undo failed")
						}
						save, ok := studio.Doc.GetElementById("save")
						if !ok {
							panic("missing save button")
						}
						save.UI.ExecuteEvent(ui.EventTypeClick)
						saved, err := studio.StudioSnapshot()
						if err != nil || saved.Document.Dirty() || saved.Document.ID() == "" {
							panic("Studio save did not create an indexed document")
						}
						cancel()
						cleanup()
						os.RemoveAll(root)
						fmt.Println("ui-studio passed")
						os.Exit(0)
					})
				}
				wait()
			})
		}()
	})
}
