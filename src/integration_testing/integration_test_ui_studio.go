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
	"kaijuengine.com/editor/editor_workspace/ui_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/hid"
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
						integrationStudioReview(ctx, host, studio, run, func() {
							cancel()
							cleanup()
							os.RemoveAll(root)
							fmt.Println("ui-studio passed")
							os.Exit(0)
						})
					})
				}
				wait()
			})
		}()
	})
}

// Pin through the artist's dock, read the same fixture through attached Lua,
// then review and undo a proposal without touching the saved source.
func integrationStudioReview(ctx context.Context, host *engine.Host, studio *ui_workspace.UIWorkspace, run func(string) error, finish func()) {
	click := func(id string) {
		e, ok := studio.Doc.GetElementById(id)
		if !ok || !e.UI.IsActive() {
			panic("missing or inactive Studio control " + id)
		}
		e.UI.ExecuteEvent(ui.EventTypeClick)
	}
	status, _ := studio.Doc.GetElementById("status")
	var wait func(string, func())
	wait = func(prefix string, next func()) {
		message := status.InnerLabel().Text()
		if ctx.Err() != nil || strings.HasPrefix(message, "Failed") || strings.HasPrefix(message, "Unverified") {
			panic("expected " + prefix + ", got " + message)
		}
		if strings.HasPrefix(message, prefix) {
			host.RunAfterFrames(5, next)
			return
		}
		host.RunAfterFrames(2, func() { wait(prefix, next) })
	}
	pin := func() {
		click("scPin")
		click("scVisible")
		click("scSafe")
		click("scAction")
		click("scRun")
		wait("Passed    Normal", func() {
			shot, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if err = writeScreenshotImage(shot, "integration_test.png"); err != nil {
				panic(err)
			}
			go func() {
				if err := run(`local u=kaiju.ui
						local d=u.current()
						local c=u.scenarios().scenarios[1]
						assert(c.name=="Normal" and c.frames>0 and c.requirements==3)
						local proposed=u.patch{revision=d.revision,edits={{op="text",key="caption",value="EN ROUTE"}}}
						u.variation{name="Journey",revision=proposed.revision}`); err != nil {
					panic(err)
				}
				if err := run(`local u=kaiju.ui
						local v=u.variations()[1]
						assert(u.current().source:find("ARRIVAL"))
						u.share{name=v.name,version=v.version}`); err != nil {
					panic(err)
				}
				host.RunOnMainThread(func() {
					click("scReview")
					host.RunAfterFrames(5, func() {
						shot, err := captureScreenshotImage(host)
						if err != nil {
							panic(err)
						}
						if err = writeScreenshotImage(shot, "integration_test_ui_review.png"); err != nil {
							panic(err)
						}
						click("scAccept")
						accepted, err := studio.StudioSnapshot()
						if err != nil || !strings.Contains(accepted.Document.Source(), "EN ROUTE") {
							panic("accept failed: " + status.InnerLabel().Text())
						}
						click("undo")
						restored, err := studio.StudioSnapshot()
						if err != nil || restored.Document.Dirty() {
							panic("proposal undo did not restore the saved screen")
						}
						wait("Vulkan", finish)
					})
				})
			}()
		})
	}
	press := func(button hid.GamepadButton) {
		pad := &host.Window.Gamepad
		pad.Connected(0)
		pad.SetButtonDown(0, button)
		host.RunNextFrame(func() { pad.SetButtonUp(0, button) })
	}
	click("render")
	wait("Vulkan", func() {
		click("scToggle")
		click("playMode")
		host.RunAfterFrames(4, func() {
			press(hid.GamepadButtonRight)
			wait("Play    Focus", func() {
				press(hid.GamepadButtonActionBottom)
				wait("Action    viewRoute", func() {
					click("playMode")
					wait("Paused", pin)
				})
			})
		})
	})
}
