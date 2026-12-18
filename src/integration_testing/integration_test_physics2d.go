//go:build editor && debug

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
)

func init() {
	tests["physics2d"] = func(h *engine.Host) { integrationInspector2D(h, false) }
	tests["light2d-inspector"] = func(h *engine.Host) { integrationInspector2D(h, true) }
	tests["rig-inspector"] = func(h *engine.Host) { integrationInspector2D(h, false) }
	tests["example-inspector"] = func(h *engine.Host) { integrationInspector2D(h, false) }
}

func integrationInspector2D(host *engine.Host, lighting bool) {
	root, op := os.Getenv("KAIJU_SCENE2D_PROJECT"), os.Getenv("KAIJU_SCENE2D_EDIT")
	scene := filepath.Base(root)
	change, ok := map[string]struct {
		target, field string
		before, after int
	}{
		"Hotspots":   {"Hero", "Shift", 4, 5},
		"Platformer": {"Hero", "Jump", 6, 9},
		"LitHarbor":  {"Lantern", "Intensity", 2, 0},
		"Puppet":     {"Hero", "RigTime", 0, 1},
		"RPG":        {"Hero", "Lift", 1, 2},
		"Cards":      {"Table", "Memory", 1, 2},
		"Dialogue":   {"Director", "Letters", 1, 0},
	}[scene]
	if !filepath.IsAbs(root) || !ok || lighting != (scene == "LitHarbor") {
		panic("use TestScene2D for the inspector fixtures")
	}
	ed, _, handler, cleanup, err := editor.IntegrationTileEditor(host, root)
	if err != nil {
		panic(err)
	}
	field, before, after := change.field, change.before, change.after
	target, prefix := change.target, ""
	if lighting {
		prefix = "light-"
	}
	switch op {
	case "restore":
		before, after = after, before
	case "check":
		after = before
	case "edit":
	default:
		panic(op)
	}
	host.RunAfterFrames(12, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			run := func(code string) {
				raw, _ := json.Marshal(session.Args{"script": code})
				if _, err := handler(ctx, "execute", raw); err != nil {
					panic(fmt.Sprintf("%s: %v", code, err))
				}
			}
			step := func(f func()) {
				done := make(chan struct{})
				host.RunOnMainThread(func() { f(); host.RunAfterFrames(6, func() { close(done) }) })
				select {
				case <-done:
				case <-ctx.Done():
					panic(ctx.Err())
				}
			}
			check := `assert(kaiju.project.validate().valid)
 assert(kaiju.stage.query2d{min={-8,-4},max={8,4}}.count>=1)`
			if scene == "Dialogue" {
				check = `assert(kaiju.project.validate().valid and kaiju.dialogue.preview{locale='fr',flags={letter=true}}.id=='intro')`
			}
			if lighting {
				check += `
 local q=kaiju.stage.lighting2d{point={1.6,1.45},layer=0}
 assert(q.count==2)`
			}
			if scene == "Puppet" {
				check = `assert(kaiju.project.validate().valid)
 assert(kaiju.stage.bounds{id="Hero"}.size[1]>=8)
 local p=kaiju.sprite.rig{id="Content/Puppet.sprite",options={clip="wave",time=1}}
 assert(p.attachments.hand[2]<150 and p.meshes.face[111][2]==129)`
			}
			run(check)
			selectEntity := func(target string) {
				m := ed.StageView().Manager()
				m.ClearSelection()
				for _, e := range m.List() {
					if e.Name() == target {
						m.SelectEntity(e)
						return
					}
				}
				panic("missing " + target)
			}
			if scene == "Puppet" {
				step(func() { selectEntity("Harbor") })
				step(func() {
					list := ed.StageWorkspace().TilePaintElement("boundEntityDataList")
					var variation bool
					for _, group := range list.Children[1:] {
						for _, row := range group.Children[1].Children {
							label := strings.ReplaceAll(row.Children[0].InnerLabel().Text(), " ", "")
							if !row.UI.IsActive() {
								continue
							}
							if strings.HasPrefix(label, "Rig") {
								panic("rig field on ordinary sprite: " + label)
							}
							if label == "Variation" {
								variation = true
							}
						}
					}
					if !variation {
						panic("missing ordinary variation control")
					}
				})
			}
			step(func() { selectEntity(target) })
			step(func() {
				list := ed.StageWorkspace().TilePaintElement("boundEntityDataList")
				var labels []string
				for _, group := range list.Children[1:] {
					for _, row := range group.Children[1].Children {
						label := strings.ReplaceAll(row.Children[0].InnerLabel().Text(), " ", "")
						labels = append(labels, label)
						if !strings.EqualFold(label, field) || !row.UI.IsActive() {
							continue
						}
						input := row.Children[1].Children[0].UI.ToInput()
						if x, err := strconv.ParseFloat(input.Text(), 32); err != nil || x != float64(before) {
							panic("unexpected " + field + ": " + input.Text())
						}
						if before != after {
							input.SetText(strconv.Itoa(after))
						}
						return
					}
				}
				panic(fmt.Sprintf("inspector missing %s in %v", field, labels))
			})
			if before != after {
				run("kaiju.stage.current():save()")
			}
			run(check)
			run("kaiju.viewport.camera{width=640,height=360}")
			result, err := handler(ctx, "capture", []byte(`{"target":"camera_preview","settle":6}`))
			if err != nil {
				panic(err)
			}
			if err = os.WriteFile(filepath.Join(root, prefix+op+"-preview.png"), result.PNG, 0600); err != nil {
				panic(err)
			}
			host.RunOnMainThread(func() { cleanup(); os.Exit(0) })
		}()
	})
}
