//go:build editor && debug

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

func init() { tests["sequence"] = integrationSequence }

func integrationSequence(host *engine.Host) {
	root, op := os.Getenv("KAIJU_SCENE2D_PROJECT"), os.Getenv("KAIJU_SCENE2D_EDIT")
	if !filepath.IsAbs(root) || filepath.Base(root) != "Sequence" {
		panic("use TestScene2D/Sequence")
	}
	ed, w, handler, cleanup, err := editor.IntegrationAnimationEditor(host, root)
	if err != nil {
		panic(err)
	}
	before, after := 1, 1
	switch op {
	case "edit":
		after = 2
	case "restore":
		before = 2
	}
	run := func(code string) {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		raw, _ := json.Marshal(session.Args{"script": code})
		if _, err := handler(ctx, "execute", raw); err != nil {
			panic(err)
		}
	}
	check := func(x int) {
		run(fmt.Sprintf(`assert(kaiju.project.validate().valid)
    local a=kaiju.animation.sequence{id="Director"}
    assert(a.clips[1].tracks[1].keys[2].value[1]==%d)
    assert(math.abs(kaiju.animation.sample_sequence{id="Director",time=1}[1].value[1]-%d/2)<.0001)`, x, x))
	}
	get := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			panic(id)
		}
		return e
	}
	click := func(id string) { get(id).UI.ExecuteEvent(ui.EventTypeClick) }
	host.RunAfterFrames(12, func() {
		go func() {
			check(before)
			host.RunOnMainThread(func() {
				m := ed.StageView().Manager()
				for _, e := range m.List() {
					if e.Name() == "Director" {
						m.SelectEntity(e)
					}
				}
				if err := ed.SelectWorkspace("animation"); err != nil {
					panic(err)
				}
				host.RunAfterFrames(6, func() {
					if get("name").UI.ToInput().Text() != "Last light" {
						panic("missing clip")
					}
					if op != "check" {
						get("time").UI.ToInput().SetTextWithoutEvent("2")
						get("value").UI.ToInput().SetTextWithoutEvent(fmt.Sprintf("[%d,0,12]", after))
						click("key")
						if get("time").UI.ToInput().Text() != "2" {
							panic(get("status").InnerLabel().Text())
						}
						click("undo")
						click("redo")
					}
					verifyPose := func(x float32) {
						for _, e := range m.List() {
							if e.Name() == "Frame" && matrix.Abs(e.Transform.Position()[0]-x) > .0001 {
								panic(fmt.Sprintf("expected camera x=%v, got %v (%s)", x, e.Transform.Position(), get("status").InnerLabel().Text()))
							}
						}
					}
					get("scrub").UI.ToSlider().SetValue(.5)
					verifyPose(float32(after) / 2)
					click("save")
					if get("status").InnerLabel().Text() != "Stage saved." {
						panic("Animation save failed")
					}
					verifyPose(0)
					get("scrub").UI.ToSlider().SetValue(.75)
					verifyPose(float32(after) * .75)
					host.RunAfterFrames(8, func() {
						takeScreenshotToFile(host, filepath.Join(root, "workspace-"+op+".png"))
						click("play")
						if err := ed.SelectWorkspace("stage"); err != nil {
							panic(err)
						}
						verifyPose(0)
						host.RunAfterFrames(6, func() {
							go func() {
								check(after)
								run("kaiju.viewport.camera{width=640,height=360}")
								ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
								defer cancel()
								result, err := handler(ctx, "capture", []byte(`{"target":"camera_preview","settle":5}`))
								if err != nil {
									panic(err)
								}
								if err := os.WriteFile(filepath.Join(root, "preview.png"), result.PNG, 0600); err != nil {
									panic(err)
								}
								host.RunOnMainThread(func() { cleanup(); os.Exit(0) })
							}()
						})
					})
				})
			})
		}()
	})
}
